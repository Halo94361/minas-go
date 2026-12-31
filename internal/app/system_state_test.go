package app

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"minas-go/internal/nas"
)

func TestDeviceStatusLuCICodeMappingAndMerge(t *testing.T) {
	st := newDeviceSystemState()
	if !st.snapshot().CanWrite || st.snapshot().Code != DeviceCodeOn {
		t.Fatalf("initial status should be writable on: %+v", st.snapshot())
	}

	st.applyLuCICode(1013)
	snap := st.snapshot()
	if snap.Code != DeviceCodeUpgrade || snap.Label != "设备升级中" || snap.CanWrite || snap.CanPower || !snap.Busy {
		t.Fatalf("1013 should map to upgrade busy: %+v", snap)
	}
	// 未知业务错误码（如 1110/1003）不改变全局忙状态。
	st.applyLuCICode(1110)
	if st.snapshot().Code != DeviceCodeUpgrade {
		t.Fatal("1110 must not clear global busy state")
	}

	// 部分失败轮询：powerOK=false、devOK=false 时保留已有字段，且 power=on 不应把升级码清掉。
	merged := mergeRuntimeSnapshot(snap, runtimeMergeInput{powerOK: false, devOK: false, now: time.Now()})
	if merged.Code != DeviceCodeUpgrade {
		t.Fatalf("partial failed poll must keep upgrade code: %d", merged.Code)
	}

	st.applyLuCICode(0)
	if !st.snapshot().CanWrite || st.snapshot().Code != DeviceCodeOn {
		t.Fatal("code 0 on non-excluded API should restore writable on")
	}

	// 电源状态与存储池扩容映射。
	now := time.Now()
	base := DefaultDeviceSystemStatus()
	base.FanMode = "standard"
	s1 := mergeRuntimeSnapshot(base, runtimeMergeInput{power: "on", powerOK: true, dev: nas.DeviceStatus{Fan: nas.FanStatus{Mode: "standard", RPM: "1710"}, UPS: nas.UPSStatus{Status: "enable", Health: "health"}}, devOK: true, poolMod: true, poolOK: true, now: now})
	if s1.Code != DeviceCodeExpand || s1.CanWrite || s1.FanRPM != "1710" {
		t.Fatalf("pool modify with power on -> expand: %+v", s1)
	}
	s2 := mergeRuntimeSnapshot(s1, runtimeMergeInput{power: "on", powerOK: true, poolMod: false, poolOK: true, now: now})
	if s2.Code != DeviceCodeOn || !s2.CanWrite || s2.FanRPM != "1710" {
		t.Fatalf("pool modify finished should restore on and keep fan rpm: %+v", s2)
	}
	s3 := mergeRuntimeSnapshot(s2, runtimeMergeInput{power: "off", powerOK: true, now: now})
	if s3.Code != DeviceCodeOff || s3.CanWrite || s3.CanPower {
		t.Fatalf("power off -> DeviceCodeOff: %+v", s3)
	}
	s4 := mergeRuntimeSnapshot(s3, runtimeMergeInput{power: "on", powerOK: true, poolMod: false, poolOK: true, now: now})
	if s4.Code != DeviceCodeOn || !s4.CanWrite {
		t.Fatalf("power back on recovers from off: %+v", s4)
	}

	if !UPSUnhealthy(DeviceSystemStatus{UPSStatus: "enable", UPSHealth: "bad"}) {
		t.Fatal("UPS enable + bad health should report unhealthy")
	}
	if UPSUnhealthy(DeviceSystemStatus{UPSStatus: "disable", UPSHealth: "bad"}) || UPSUnhealthy(DeviceSystemStatus{UPSStatus: "enable", UPSHealth: "health"}) {
		t.Fatal("UPS healthy or disabled should not report unhealthy")
	}
}

func TestSystemStateGuardsWrapAppErrorAndPollerLifecycle(t *testing.T) {
	svc := &Services{}
	st := svc.systemState()
	if err := svc.ensureDeviceWritable(); err != nil {
		t.Fatalf("initial ensureDeviceWritable should pass: %v", err)
	}
	wrapped := wrapAppError(&nas.APIError{Code: 1014, Message: "busy"}, "X", "fallback")
	var appErr *AppError
	var apiErr *nas.APIError
	if !errors.As(wrapped, &appErr) || appErr.Code != "DEVICE_BUSY" || !errors.As(wrapped, &apiErr) {
		t.Fatalf("busy API error mapping = %v", wrapped)
	}

	st.applyLuCICode(1011)
	if err := svc.ensureDeviceWritable(); err == nil {
		t.Fatal("shutdown state must block write")
	}
	if err := svc.PowerControl(context.Background(), PowerActionOff); !errors.As(err, &appErr) || appErr.Code != "DEVICE_BUSY" {
		t.Fatalf("PowerControl while shutdown should return DEVICE_BUSY: %v", err)
	}
	if err := svc.PowerControl(context.Background(), PowerAction("sleep")); err == nil {
		t.Fatal("PowerControl accepted invalid action")
	}

	// 订阅引用计数与轮询节奏（注入短 interval 与假 pollFunc，不访问网络）。
	st2 := newDeviceSystemState()
	st2.interval = 15 * time.Millisecond
	var calls atomic.Int32
	st2.pollFunc = func(context.Context) { calls.Add(1) }
	var received atomic.Int32
	unsub := st2.subscribe(func(s DeviceSystemStatus) {
		received.Add(1)
	})
	st2.mu.Lock()
	done := st2.pollDone
	st2.mu.Unlock()
	if got := received.Load(); got != 1 {
		t.Fatalf("subscribe should deliver initial snapshot once, got %d", got)
	}
	// 正常状态每 2 个 tick 调用一次 pollFunc：等 4~5 个 tick 后至少调用 2 次。
	time.Sleep(80 * time.Millisecond)
	normalCalls := calls.Load()
	if normalCalls < 2 {
		t.Fatalf("normal poller should tick every 2 intervals, got %d calls", normalCalls)
	}

	// 关机状态下每个 tick 都调用。
	st2.applyLuCICode(1011)
	calls.Store(0)
	time.Sleep(60 * time.Millisecond)
	if got := calls.Load(); got < 2 {
		t.Fatalf("shutdown poller should poll every interval, got %d", got)
	}

	unsub()
	select {
	case <-done:
	case <-time.After(1 * time.Second):
		t.Fatal("poller did not stop after last unsubscribe")
	}
	if st2.pollCancel != nil {
		t.Fatal("pollCancel should be cleared after unsubscribe")
	}
}
