package nas

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"
)

func TestByteSizeUnmarshalJSON(t *testing.T) {
	var value struct {
		A ByteSize `json:"a"`
		B ByteSize `json:"b"`
		C ByteSize `json:"c"`
		D ByteSize `json:"d"`
	}
	if err := json.Unmarshal([]byte(`{"a":"16003118784512","b":2048,"c":"","d":null}`), &value); err != nil {
		t.Fatalf("unmarshal ByteSize: %v", err)
	}
	if value.A != 16003118784512 || value.B != 2048 || value.C != 0 || value.D != 0 {
		t.Fatalf("values = %+v", value)
	}
}

func TestStorageAndSystemStatusAPIs(t *testing.T) {
	ca := newTestCA(t)
	handler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/cgi-bin/luci/storage/get_storage_info":
			_, _ = io.WriteString(w, `{"code":0,"data":{"extra_disks":[],"internal_pool":[{"disk_num":2,"disks":[{"dev":"sda","health":"normal","model":"WDC WD80EFPX","run_time":"4080","slot":1,"state":"inuse","temperature":"40","total_size":"8001563222016","type":"HDD","used_size":"1647561732096"}],"other_used":"63788605440","personal_used":"3146102398976","pool_id":1,"pool_name":"存储空间","pool_type":"cfs","status":"normal","total_size":"16003118784512","used_size":"3256611471360"}]}}`)
		case "/cgi-bin/luci/system/get_device_status":
			_, _ = io.WriteString(w, `{"code":0,"data":{"cpu":{"temp":"51℃","use":"3%"},"deviceinfo":{"model":"RP05"},"disk":{"totalsize":"16003118784512","usedsize":"3256611471360","unusedsize":"12746507313152","use":"20%"},"fan":{"mode":"standard","rpm":"1710"},"net":{"download":"207 B/s","upload":"137 B/s"},"ups":{"health":"health","status":"enable"}}}`)
		case "/cgi-bin/luci/system/get_system_version":
			_, _ = io.WriteString(w, `{"code":0,"data":{"autoupgrade":true,"channel":"release","version":"1.0.10.499.F24C26D24-REL"}}`)
		default:
			http.NotFound(w, r)
		}
	}
	_, client := startTestServer(t, ca, handler)
	ctx := context.Background()
	storage, err := client.GetStorageInfo(ctx)
	if err != nil {
		t.Fatalf("GetStorageInfo() error = %v", err)
	}
	if len(storage.InternalPool) != 1 {
		t.Fatalf("InternalPool length = %d, want 1", len(storage.InternalPool))
	}
	pool := storage.InternalPool[0]
	if pool.PoolName != "存储空间" || uint64(pool.TotalSize) != 16003118784512 || uint64(pool.UsedSize) != 3256611471360 {
		t.Fatalf("pool = %+v", pool)
	}
	if len(pool.Disks) != 1 || pool.Disks[0].Health != "normal" || pool.Disks[0].Temperature != "40" {
		t.Fatalf("disks = %+v", pool.Disks)
	}
	status, err := client.GetDeviceStatus(ctx)
	if err != nil {
		t.Fatalf("GetDeviceStatus() error = %v", err)
	}
	if status.CPU.Temp != "51℃" || status.CPU.Use != "3%" || status.Net.Download != "207 B/s" || status.Net.Upload != "137 B/s" {
		t.Fatalf("status = %+v", status)
	}
	if status.Fan.RPM != "1710" || status.UPS.Health != "health" || status.DeviceInfo.Model != "RP05" {
		t.Fatalf("status aux = %+v", status)
	}
	version, err := client.GetSystemVersion(ctx)
	if err != nil {
		t.Fatalf("GetSystemVersion() error = %v", err)
	}
	if version.Version != "1.0.10.499.F24C26D24-REL" || version.Channel != "release" || !version.AutoUpgrade {
		t.Fatalf("version = %+v", version)
	}
}
