package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"minas-go/internal/nas"
)

// 设备全局状态码（与官方 device-status 事件编码一致）。
const (
	DeviceCodeOff          = 0
	DeviceCodeOn           = 1
	DeviceCodeExpand       = 2
	DeviceCodeUpgrade      = 3
	DeviceCodeDeleteData   = 4
	DeviceCodeRestricted   = 5
	DeviceCodeShuttingDown = 10
)

// PowerAction 表示电源操作类型。
type PowerAction string

const (
	PowerActionOff    PowerAction = nas.PowerValueOff
	PowerActionReboot PowerAction = nas.PowerValueReboot
)

// DeviceSystemStatus 是客户端合并后的设备可用性与辅助运行状态快照。
type DeviceSystemStatus struct {
	Code      int
	Label     string
	Available bool
	Busy      bool
	CanWrite  bool
	CanPower  bool
	Power     string
	FanMode   string
	FanRPM    string
	UPSStatus string
	UPSHealth string
	UpdatedAt time.Time
}

// DefaultDeviceSystemStatus 返回未收到忙状态前的默认在线快照。
func DefaultDeviceSystemStatus() DeviceSystemStatus {
	return makeDeviceSystemStatus(DeviceCodeOn, time.Time{})
}

func makeDeviceSystemStatus(code int, updatedAt time.Time) DeviceSystemStatus {
	label, writable := deviceStatusCodeInfo(code)
	return DeviceSystemStatus{
		Code:      code,
		Label:     label,
		Available: code == DeviceCodeOn,
		Busy:      code != DeviceCodeOn,
		CanWrite:  writable,
		CanPower:  code == DeviceCodeOn,
		UpdatedAt: updatedAt,
	}
}

func deviceStatusCodeInfo(code int) (label string, canWrite bool) {
	switch code {
	case DeviceCodeOff:
		return "设备已关机", false
	case DeviceCodeOn:
		return "正常", true
	case DeviceCodeExpand:
		return "空间扩容中", false
	case DeviceCodeUpgrade:
		return "设备升级中", false
	case DeviceCodeDeleteData:
		return "删除数据中", false
	case DeviceCodeRestricted:
		return "用户受限", false
	case DeviceCodeShuttingDown:
		return "关机中", false
	default:
		return "状态未知", false
	}
}

func statusFromLuCICode(apiCode int) (int, bool) {
	switch apiCode {
	case 0:
		return DeviceCodeOn, true
	case 1011:
		return DeviceCodeOff, true
	case 1019:
		return DeviceCodeShuttingDown, true
	case 1014:
		return DeviceCodeExpand, true
	case 1013:
		return DeviceCodeUpgrade, true
	case 1015, 1016, 1017:
		return DeviceCodeDeleteData, true
	case 1012:
		return DeviceCodeRestricted, true
	default:
		return 0, false
	}
}

type runtimeMergeInput struct {
	power   string
	powerOK bool
	dev     nas.DeviceStatus
	devOK   bool
	poolMod bool
	poolOK  bool
	now     time.Time
}

// mergeRuntimeSnapshot 合并电源、运行状态与存储池状态，不覆盖未成功读取的字段。
func mergeRuntimeSnapshot(cur DeviceSystemStatus, in runtimeMergeInput) DeviceSystemStatus {
	next := cur
	if in.powerOK {
		next.Power = strings.ToLower(strings.TrimSpace(in.power))
	}
	if in.devOK {
		next.FanMode = in.dev.Fan.Mode
		next.FanRPM = in.dev.Fan.RPM
		next.UPSStatus = in.dev.UPS.Status
		next.UPSHealth = in.dev.UPS.Health
	}
	code := next.Code
	switch {
	case in.powerOK && next.Power != "" && next.Power != "on":
		code = DeviceCodeOff
	case in.poolOK && in.poolMod && next.Power == "on":
		code = DeviceCodeExpand
	case in.powerOK && next.Power == "on":
		switch code {
		case DeviceCodeOff, DeviceCodeShuttingDown:
			code = DeviceCodeOn
		case DeviceCodeExpand:
			if !in.poolOK || !in.poolMod {
				code = DeviceCodeOn
			}
		}
	}
	merged := makeDeviceSystemStatus(code, in.now)
	merged.Power = next.Power
	merged.FanMode = next.FanMode
	merged.FanRPM = next.FanRPM
	merged.UPSStatus = next.UPSStatus
	merged.UPSHealth = next.UPSHealth
	return merged
}

// SystemService 提供设备状态快照、轮询刷新、订阅与电源控制用例。
type SystemService interface {
	SystemStatus(ctx context.Context) (DeviceSystemStatus, error)
	RefreshSystemStatus(ctx context.Context) (DeviceSystemStatus, error)
	PowerControl(ctx context.Context, action PowerAction) error
	SubscribeSystemStatus(fn func(DeviceSystemStatus)) func()
}

type deviceSystemState struct {
	mu         sync.Mutex
	snap       DeviceSystemStatus
	subs       map[int]func(DeviceSystemStatus)
	nextSub    int
	interval   time.Duration
	pollCancel context.CancelFunc
	pollDone   chan struct{}
	pollFunc   func(context.Context)
	now        func() time.Time
}

func newDeviceSystemState() *deviceSystemState {
	return &deviceSystemState{
		snap:     DefaultDeviceSystemStatus(),
		subs:     make(map[int]func(DeviceSystemStatus)),
		interval: 5 * time.Second,
		now:      time.Now,
	}
}

func (s *Services) systemState() *deviceSystemState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sys == nil {
		s.sys = newDeviceSystemState()
		s.sys.pollFunc = func(pctx context.Context) {
			_, _ = s.RefreshSystemStatus(pctx)
		}
	}
	return s.sys
}

func (st *deviceSystemState) snapshot() DeviceSystemStatus {
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.snap
}

func (st *deviceSystemState) broadcastLocked() (DeviceSystemStatus, []func(DeviceSystemStatus)) {
	listeners := make([]func(DeviceSystemStatus), 0, len(st.subs))
	for _, fn := range st.subs {
		listeners = append(listeners, fn)
	}
	return st.snap, listeners
}

func emitSystemListeners(snap DeviceSystemStatus, listeners []func(DeviceSystemStatus)) {
	for _, fn := range listeners {
		fn(snap)
	}
}

func (st *deviceSystemState) applyLuCICode(apiCode int) {
	sc, ok := statusFromLuCICode(apiCode)
	if !ok {
		return
	}
	st.mu.Lock()
	next := makeDeviceSystemStatus(sc, st.now())
	next.Power = st.snap.Power
	next.FanMode = st.snap.FanMode
	next.FanRPM = st.snap.FanRPM
	next.UPSStatus = st.snap.UPSStatus
	next.UPSHealth = st.snap.UPSHealth
	st.snap = next
	snap, listeners := st.broadcastLocked()
	st.mu.Unlock()
	emitSystemListeners(snap, listeners)
}

func (st *deviceSystemState) mergeRuntime(in runtimeMergeInput) DeviceSystemStatus {
	st.mu.Lock()
	st.snap = mergeRuntimeSnapshot(st.snap, in)
	snap, listeners := st.broadcastLocked()
	st.mu.Unlock()
	emitSystemListeners(snap, listeners)
	return snap
}

func (st *deviceSystemState) subscribe(fn func(DeviceSystemStatus)) func() {
	st.mu.Lock()
	st.nextSub++
	id := st.nextSub
	st.subs[id] = fn
	snap := st.snap
	if len(st.subs) == 1 && st.pollCancel == nil {
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		st.pollCancel = cancel
		st.pollDone = done
		interval := st.interval
		go st.runPoller(ctx, interval, done)
	}
	st.mu.Unlock()
	fn(snap)

	return func() {
		st.mu.Lock()
		delete(st.subs, id)
		if len(st.subs) == 0 && st.pollCancel != nil {
			st.pollCancel()
			st.pollCancel = nil
			st.pollDone = nil
		}
		st.mu.Unlock()
	}
}

// runPoller 在关机/关机中时每 interval 轮询一次（配合电源探测），正常时每 2*interval（默认 10s）轮询一次。
// 具体网络请求通过 pollFunc 注入，便于测试验证触发节奏而无需真实设备。
func (st *deviceSystemState) runPoller(ctx context.Context, interval time.Duration, done chan struct{}) {
	defer close(done)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	ticks := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ticks++
			code := st.snapshot().Code
			if code != DeviceCodeOff && code != DeviceCodeShuttingDown && ticks%2 != 0 {
				continue
			}
			fn := st.pollFunc
			if fn != nil {
				fn(ctx)
			}
		}
	}
}

// SubscribeSystemStatus 订阅设备状态快照推送；首个订阅者启动后台轮询，全部取消后停止轮询。
func (s *Services) SubscribeSystemStatus(fn func(DeviceSystemStatus)) func() {
	return s.systemState().subscribe(fn)
}

// SystemStatus 返回当前缓存的设备状态快照（不发起网络请求）。
func (s *Services) SystemStatus(ctx context.Context) (DeviceSystemStatus, error) {
	return s.systemState().snapshot(), nil
}

// RefreshSystemStatus 主动读取电源状态、运行状态与存储池状态合并后广播。
func (s *Services) RefreshSystemStatus(ctx context.Context) (DeviceSystemStatus, error) {
	st := s.systemState()
	client, _, err := s.clientForDevice()
	if err != nil {
		return st.snapshot(), wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	callCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	power, powerErr := client.GetPowerStatus(callCtx)
	dev, devErr := client.GetDeviceStatus(callCtx)
	storage, poolErr := client.GetStorageInfo(callCtx)

	poolMod := false
	for _, pool := range storage.InternalPool {
		if strings.EqualFold(strings.TrimSpace(pool.Status), "modify") {
			poolMod = true
			break
		}
	}
	snap := st.mergeRuntime(runtimeMergeInput{
		power: power, powerOK: powerErr == nil,
		dev: dev, devOK: devErr == nil,
		poolMod: poolMod, poolOK: poolErr == nil,
		now: st.now(),
	})
	if powerErr != nil && devErr != nil && poolErr != nil {
		return snap, wrapAppError(powerErr, "SYSTEM_STATUS", "读取设备状态失败")
	}
	return snap, nil
}

// PowerControl 发送关机或重启指令；仅在设备正常开机（CanPower）时允许执行。
func (s *Services) PowerControl(ctx context.Context, action PowerAction) error {
	if action != PowerActionOff && action != PowerActionReboot {
		return wrapAppError(errors.New("非法电源指令"), "POWER_ACTION", "只支持关机或重启操作")
	}
	st := s.systemState()
	snap := st.snapshot()
	if !snap.CanPower {
		return wrapAppError(errors.New("当前设备状态不允许电源操作"), "DEVICE_BUSY", "设备当前处于「"+snap.Label+"」，不能执行关机或重启")
	}
	client, _, err := s.clientForDevice()
	if err != nil {
		return wrapAppError(err, "CONFIG", "读取设备连接配置失败")
	}
	if err := client.NASPower(ctx, string(action)); err != nil {
		return wrapAppError(err, "POWER_ACTION", "发送电源控制指令失败")
	}
	if action == PowerActionOff {
		// 关机指令发出后立即按「关机中」禁用写入，后续由轮询探测 power 变为非 on 转为已关机。
		st.applyLuCICode(1019)
	}
	return nil
}

// UPSUnhealthy 报告 UPS 已启用但健康度异常（与官方客户端判定规则一致）。
func UPSUnhealthy(status DeviceSystemStatus) bool {
	return strings.EqualFold(strings.TrimSpace(status.UPSStatus), "enable") &&
		status.UPSHealth != "" && !strings.EqualFold(strings.TrimSpace(status.UPSHealth), "health")
}

func (s *Services) ensureDeviceWritable() error {
	snap := s.systemState().snapshot()
	if snap.CanWrite {
		return nil
	}
	return wrapAppError(errors.New("设备忙状态"), "DEVICE_BUSY", "设备当前处于「"+snap.Label+"」，请待恢复正常后再修改文件")
}
