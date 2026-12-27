package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"minas-go/internal/nas"
)

const streamRegistryCap = 256

// BatchDownloadSummary 汇总批量下载的结果与保存目录。
type BatchDownloadSummary struct {
	Success  int
	Failed   int
	Dir      string
	LastPath string
}

type videoStreamState struct {
	proxy *nas.MediaProxy
	mu    sync.Mutex
	paths map[string]string
	order []string
}

var startDetachedProcess = func(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

// DownloadMany 串行下载多张照片到指定目录（空目录使用便携 download 目录），单张失败不中断整批。
func (s *Services) DownloadMany(ctx context.Context, photos []PhotoItem, destDir string) (BatchDownloadSummary, error) {
	dir := strings.TrimSpace(destDir)
	if dir == "" {
		root := s.dataRoot()
		dir = filepath.Join(root, "download")
	}
	out := downloadManyWith(ctx, photos, dir, s.DownloadPhoto)
	if err := ctx.Err(); err != nil {
		return out, wrapAppError(err, "ALB_DOWNLOAD", "批量下载已取消")
	}
	return out, nil
}

func downloadManyWith(ctx context.Context, photos []PhotoItem, dir string, downloadOne func(context.Context, PhotoItem, string) (string, error)) BatchDownloadSummary {
	out := BatchDownloadSummary{Dir: dir}
	for _, p := range photos {
		if ctx.Err() != nil {
			break
		}
		if strings.TrimSpace(p.Path) == "" {
			out.Failed++
			continue
		}
		saved, err := downloadOne(ctx, p, dir)
		if err != nil {
			out.Failed++
			continue
		}
		out.Success++
		out.LastPath = saved
	}
	return out
}

// VideoStreamURL 返回本地回环媒体流 URL，供原生播放器边下边播。
func (s *Services) VideoStreamURL(ctx context.Context, photo PhotoItem) (string, error) {
	if strings.TrimSpace(photo.Path) == "" {
		return "", wrapAppError(fmt.Errorf("视频路径为空"), "VIDEO_STREAM", "视频路径无效")
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	st := s.videoStreamState()
	id := thumbCacheKey(photo.Path, photo.ModifyRaw, photo.SizeBytes, "video-stream")
	st.register(id, photo.Path)
	url, err := st.proxy.StreamURL(id, strings.ToLower(filepath.Ext(photo.Path)))
	if err != nil {
		return "", wrapAppError(err, "VIDEO_STREAM", "启动本地视频流服务失败")
	}
	return url, nil
}

// OpenExternalVideo 优先使用本机 PotPlayer 播放局域网流，未安装时调系统默认关联程序。
func (s *Services) OpenExternalVideo(ctx context.Context, photo PhotoItem) error {
	streamURL, err := s.VideoStreamURL(ctx, photo)
	if err != nil {
		return err
	}
	if pot := findPotPlayer(); pot != "" {
		if err := startDetachedProcess(pot, streamURL); err == nil {
			return nil
		}
	}
	if err := startDetachedProcess("rundll32.exe", "url.dll,FileProtocolHandler", streamURL); err != nil {
		return wrapAppError(err, "VIDEO_EXTERNAL", "调用系统默认播放器失败，请改用下载到本地播放")
	}
	return nil
}

func (s *Services) videoStreamState() *videoStreamState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.video != nil {
		return s.video
	}
	st := &videoStreamState{paths: make(map[string]string)}
	proxy := nas.NewMediaProxy(
		s.openMediaStream,
		func(id string) (string, bool) {
			st.mu.Lock()
			defer st.mu.Unlock()
			p, ok := st.paths[id]
			return p, ok
		},
	)
	st.proxy = proxy
	s.video = st
	return st
}

func (st *videoStreamState) register(id, devicePath string) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if _, exists := st.paths[id]; !exists {
		st.order = append(st.order, id)
	}
	st.paths[id] = devicePath
	for len(st.order) > streamRegistryCap {
		oldest := st.order[0]
		st.order = st.order[1:]
		delete(st.paths, oldest)
	}
}

func (s *Services) openMediaStream(ctx context.Context, devicePath, rangeHeader string, headOnly bool) (io.ReadCloser, http.Header, int, error) {
	for attempt := 0; attempt < 2; attempt++ {
		client, _, err := s.clientForDevice()
		if err != nil {
			return nil, nil, 0, err
		}
		creds, credErr := s.webdavCredentials(ctx)
		if credErr != nil {
			return nil, nil, 0, credErr
		}
		rc, header, status, openErr := client.OpenWebDAVStream(ctx, creds, devicePath, rangeHeader, headOnly)
		if openErr == nil {
			return rc, header, status, nil
		}
		if nas.IsAuthError(openErr) && attempt == 0 {
			s.invalidateWebDAVCreds()
			continue
		}
		if code := httpStatusCode(openErr); code != 0 {
			return nil, nil, code, openErr
		}
		return nil, nil, 0, openErr
	}
	return nil, nil, 0, fmt.Errorf("媒体流读取重试后仍失败")
}

func httpStatusCode(err error) int {
	var httpErr *nas.HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.StatusCode
	}
	return 0
}

var findPotPlayer = defaultFindPotPlayer

func defaultFindPotPlayer() string {
	candidates := make([]string, 0, 5)
	if env := os.Getenv("ProgramFiles"); env != "" {
		candidates = append(candidates, filepath.Join(env, "DAUM", "PotPlayer", "PotPlayerMini64.exe"))
	}
	candidates = append(candidates,
		`C:\Program Files\DAUM\PotPlayer\PotPlayerMini64.exe`,
		`C:\Program Files (x86)\DAUM\PotPlayer\PotPlayerMini64.exe`,
	)
	if env := os.Getenv("ProgramFiles(x86)"); env != "" {
		candidates = append(candidates, filepath.Join(env, "DAUM", "PotPlayer", "PotPlayerMini64.exe"))
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			return p
		}
	}
	if p, err := exec.LookPath("PotPlayerMini64.exe"); err == nil {
		return p
	}
	return ""
}
