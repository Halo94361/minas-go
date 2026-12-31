package app

import (
	"context"
	"errors"
	"testing"

	"minas-go/internal/nas"
)

func TestWebHostBridgeDefaultInfoAndLazyProxy(t *testing.T) {
	svc := &Services{}
	st := svc.webHost()
	if st.proxy != nil {
		t.Fatal("proxy must not be created at construction time")
	}
	// 无效页面类型在本地校验阶段直接拒绝，不启动监听或读取设备。
	if _, err := svc.WebPageURL(context.Background(), "other"); err == nil {
		t.Fatal("WebPageURL accepted invalid kind")
	}

	st.deviceInfoFn = func(ctx context.Context) (map[string]any, error) {
		return map[string]any{"cgiPort": "443", "deviceIp": "192.168.1.50", "cgiToken": "tok1"}, nil
	}
	st.webdavFn = func(ctx context.Context) (map[string]any, error) {
		return map[string]any{"username": "u1", "password": "secret123", "alias_root": "/home/u1"}, nil
	}
	ctx := context.Background()

	res, err := svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{Method: "normal_getDeviceInfo", Params: map[string]any{}})
	if err != nil {
		t.Fatal(err)
	}
	di := res.(map[string]any)["deviceInfo"].(map[string]any)
	if di["deviceIp"] != "192.168.1.50" || di["cgiToken"] != "tok1" || res.(map[string]any)["cmd"] != "getDeviceInfo" {
		t.Fatalf("getDeviceInfo payload = %v", res)
	}

	res, err = svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{Method: "IPC_getWebDavInfo"})
	if err != nil {
		t.Fatal(err)
	}
	wd := res.(map[string]any)["webDav"].(map[string]any)
	if wd["username"] != "u1" || wd["password"] != "secret123" {
		t.Fatalf("webDav payload = %v", wd)
	}

	for _, m := range []string{"normal_getAppInfo", "normal_getAccountInfo", "normal_check_error", "videoWall_getUserList", "getCapabilities", "unknown_method_x"} {
		res, err = svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{Method: m, Params: map[string]any{}})
		if err != nil {
			t.Fatalf("%s err = %v", m, err)
		}
		if res.(map[string]any)["code"] != 0 {
			t.Fatalf("%s code != 0: %v", m, res)
		}
	}
}

func TestWebHostBridgeActionsAndSourceWhitelist(t *testing.T) {
	svc := &Services{}
	st := svc.webHost()
	var gotStreamItem webVideoItem
	st.streamURLFn = func(ctx context.Context, item webVideoItem) (string, error) {
		gotStreamItem = item
		return "http://127.0.0.1:19090/stream/test", nil
	}
	st.downloadFn = func(ctx context.Context, specs []FileDownloadSpec) (DownloadSubmitResult, error) {
		return DownloadSubmitResult{Tasks: make([]FileTransferTask, len(specs))}, nil
	}
	var events []WebHostEvent
	unsub := svc.SubscribeWebHostEvents(func(ev WebHostEvent) { events = append(events, ev) })
	defer unsub()
	ctx := context.Background()

	// 非影视墙来源调用 openvideo 被拒绝。
	_, err := svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{
		Source: nas.PluginKindXunlei, Method: "openvideo", Params: map[string]any{"index": 0, "list": []any{}},
	})
	var appErr *AppError
	if !errors.As(err, &appErr) || appErr.Code != "WEB_BRIDGE_SOURCE" || len(events) != 0 {
		t.Fatalf("expected source whitelist error, got %v events=%v", err, events)
	}

	// openvideo：cmd 字段触发（方法名为变量名的情形）+ index 越界收敛。
	res, err := svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{
		Source: nas.PluginKindWall, Method: "custom_open_video_method",
		Params: map[string]any{
			"cmd": "openvideo", "index": "5",
			"list": []any{
				map[string]any{"name": "第一集.mp4", "path": "/home/u1/pool0/data/第一集.mp4", "mtime": 111},
				map[string]any{"name": "第二集.mp4", "path": "/home/u1/pool0/data/第二集.mp4", "size": 2048},
			},
		},
	})
	if err != nil || res.(map[string]any)["code"] != 0 {
		t.Fatalf("openvideo bridge failed: %v %v", res, err)
	}
	if len(events) != 1 || events[0].Type != "openvideo" || events[0].Index != 1 || events[0].Total != 2 ||
		events[0].Name != "第二集.mp4" || events[0].StreamURL != "http://127.0.0.1:19090/stream/test" || gotStreamItem.Path != "/home/u1/pool0/data/第二集.mp4" {
		t.Fatalf("openvideo event/item = %+v %+v", events, gotStreamItem)
	}
	if len(events[0].Playlist) != 2 || events[0].Playlist[1].Path != "/home/u1/pool0/data/第二集.mp4" {
		t.Fatalf("openvideo playlist = %+v", events[0].Playlist)
	}

	// go_fileManager -> openMediaDir 事件。
	_, err = svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{
		Source: nas.PluginKindWall, Method: "go_fileManager", Params: map[string]any{"mediaPath": "/home/u1/pool0/data/movies/a.mkv"},
	})
	if err != nil || events[len(events)-1].Type != "openMediaDir" || events[len(events)-1].MediaPath != "/home/u1/pool0/data/movies/a.mkv" {
		t.Fatalf("openMediaDir event = %+v err=%v", events, err)
	}

	// normal_download 支持字符串与对象混合列表。
	_, err = svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{
		Source: nas.PluginKindWall, Method: "normal_download",
		Params: map[string]any{"pathList": []any{"/home/u1/pool0/data/a.bin", map[string]any{"path": "/home/u1/pool0/data/b.bin", "size": 99}, "  "}},
	})
	if err != nil || len(events) < 3 || events[len(events)-1].Type != "download" || len(events[len(events)-1].Summary.Tasks) != 2 {
		t.Fatalf("download bridge result = %+v err=%v", events, err)
	}

	// normal_goback 事件与未授权 download 来源拒绝。
	_, err = svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{Source: nas.PluginKindWall, Method: "normal_goback"})
	if err != nil || events[len(events)-1].Type != "goback" {
		t.Fatalf("goback event missing: %v %+v", err, events)
	}
	before := len(events)
	if _, err = svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{
		Source: "unknown", Method: "normal_download", Params: map[string]any{"pathList": []any{"/x/a"}},
	}); err == nil || len(events) != before {
		t.Fatalf("untrusted source download must be rejected: %v", err)
	}
}

func TestWebHostPluginSpecificCommandsAndWhitelist(t *testing.T) {
	svc := &Services{}
	var events []WebHostEvent
	unsub := svc.SubscribeWebHostEvents(func(ev WebHostEvent) { events = append(events, ev) })
	defer unsub()
	ctx := context.Background()

	res, err := svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{
		Source: nas.PluginKindXunlei, Method: "getPcInfo", Channel: "micro", Params: map[string]any{"cmd": "getPcInfo"},
	})
	if err != nil || res.(map[string]any)["cmd"] != "getPcInfo" || res.(map[string]any)["data"] == nil {
		t.Fatalf("getPcInfo response = %v err=%v", res, err)
	}

	// 非迅雷来源请求迅雷授权拒绝，正确来源触发事件且回 silent ACK。
	if _, err := svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{Source: nas.PluginKindWall, Method: "xunleiAuthorize"}); err == nil {
		t.Fatal("xunleiAuthorize from wall must be rejected")
	}
	res, err = svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{Source: nas.PluginKindXunlei, Method: "xunleiAuthorize", Channel: "micro", Params: map[string]any{"cmd": "xunleiAuthorize"}})
	if err != nil || res.(map[string]any)["silent"] != true || events[len(events)-1].Type != "xunleiAuthorize" {
		t.Fatalf("xunleiAuthorize bridge = %v err=%v", res, err)
	}

	if _, err := svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{Source: nas.PluginKindXunlei, Method: "unbind"}); err == nil {
		t.Fatal("unbind (baiduAuthorize) from xunlei must be rejected")
	}
	if _, err := svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{Source: nas.PluginKindBaiduPan, Method: "unbind"}); err != nil {
		t.Fatalf("unbind from baidupan should emit baiduAuthorize: %v", err)
	}
	if events[len(events)-1].Type != "baiduAuthorize" {
		t.Fatalf("expected baiduAuthorize event, got %+v", events[len(events)-1])
	}

	// spath 下载字段兼容。
	svc.webHost().downloadFn = func(ctx context.Context, specs []FileDownloadSpec) (DownloadSubmitResult, error) {
		return DownloadSubmitResult{Tasks: make([]FileTransferTask, len(specs))}, nil
	}
	if _, err := svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{
		Source: nas.PluginKindXunlei, Method: "download", Params: map[string]any{"cmd": "download", "spath": []any{"/home/u1/pool0/data/f1.iso"}},
	}); err != nil {
		t.Fatalf("download via spath failed: %v", err)
	}
	_, err = svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{Source: nas.PluginKindWall, Method: "openTaskList", Params: map[string]any{"cmd": "openTaskList"}})
	if err != nil || events[len(events)-1].Type != "openTaskList" || events[len(events)-1].Type == "" {
		t.Fatalf("openTaskList event missing: %v", err)
	}

	// getDeviceStatus 在正常状态下 data.code 为 0。
	res, err = svc.handlePluginBridge(ctx, nas.PluginBridgeRequest{Source: nas.PluginKindXunlei, Method: "getDeviceStatus"})
	if err != nil || res.(map[string]any)["data"].(map[string]any)["code"] != 0 {
		t.Fatalf("getDeviceStatus response = %v err=%v", res, err)
	}
}

func TestWebHostVideoWallPlayVideoRealMethodName(t *testing.T) {
	svc := &Services{}
	st := svc.webHost()
	st.streamURLFn = func(ctx context.Context, item webVideoItem) (string, error) {
		return "http://127.0.0.1:19999/stream/clip", nil
	}
	var events []WebHostEvent
	unsub := svc.SubscribeWebHostEvents(func(ev WebHostEvent) { events = append(events, ev) })
	defer unsub()

	// 设备影视页模块 54542 实测调用：methodName 为 "videoWall_playVideo"，params 只有 videoList/index/last_click_time，无 cmd。
	res, err := svc.handlePluginBridge(context.Background(), nas.PluginBridgeRequest{
		Source: nas.PluginKindWall,
		Method: "videoWall_playVideo",
		Params: map[string]any{
			"videoList": []any{
				map[string]any{"path": "/home/u1/pool0/data/ep1.mkv", "total_time": 2540},
				map[string]any{"path": "/home/u1/pool0/data/ep2.mkv", "total_time": 2580},
			},
			"index":           0,
			"last_click_time": 1700000000000,
		},
	})
	if err != nil {
		t.Fatalf("videoWall_playVideo bridge err = %v", err)
	}
	m := res.(map[string]any)
	if m["code"] != 0 || m["cmd"] != "openvideo" {
		t.Fatalf("videoWall_playVideo response = %v, want code 0 and cmd openvideo", m)
	}
	if len(events) != 1 || events[0].Type != "openvideo" || events[0].MediaPath != "/home/u1/pool0/data/ep1.mkv" || events[0].StreamURL == "" {
		t.Fatalf("expected openvideo event from videoWall_playVideo, got %+v", events)
	}

	capRes, err := svc.handlePluginBridge(context.Background(), nas.PluginBridgeRequest{
		Source: nas.PluginKindWall, Method: "getAbilityStatus", Params: map[string]any{"meta": 1},
	})
	if err != nil || capRes.(map[string]any)["capability"] == nil {
		t.Fatalf("getAbilityStatus capability missing: %v err=%v", capRes, err)
	}
}
