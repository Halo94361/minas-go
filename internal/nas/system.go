package nas

import (
	"context"
	"fmt"
	"strings"
)

// nas_power 的 power 取值：开机状态 get_power_status 实测返回 "on"；关机与重启取值按 "off"/"reboot" 约定，
// 官方前端只有 operateDevice 封装而无调用点，字符串取值待用户手动实机验证。
const (
	PowerValueOff    = "off"
	PowerValueReboot = "reboot"
)

// OnStatusCode 注册 LuCI 响应包络 code 观察者。非零 code 全部推送；code==0 时排除官方定义的状态/轮询类接口，
// 避免状态轮询本身掩盖关机或忙状态。返回注销函数。
func (c *Client) OnStatusCode(fn func(code int, path string)) func() {
	if fn == nil {
		return func() {}
	}
	c.statusMu.Lock()
	if c.statusSubs == nil {
		c.statusSubs = make(map[int]func(int, string))
	}
	c.statusSeq++
	id := c.statusSeq
	c.statusSubs[id] = fn
	c.statusMu.Unlock()
	return func() {
		c.statusMu.Lock()
		delete(c.statusSubs, id)
		c.statusMu.Unlock()
	}
}

func (c *Client) emitStatusCode(code int, path string) {
	if code == 0 && isStatusCodeExcludedPath(path) {
		return
	}
	c.statusMu.Lock()
	listeners := make([]func(int, string), 0, len(c.statusSubs))
	for _, fn := range c.statusSubs {
		listeners = append(listeners, fn)
	}
	c.statusMu.Unlock()
	for _, fn := range listeners {
		fn(code, path)
	}
}

func isStatusCodeExcludedPath(path string) bool {
	for _, part := range []string{
		"/system/get_device_status", "/system/get_power_status", "/plugincenter/get_app_list",
		"/usermanager/user_list", "/system/get_system_version", "/system/get_upgrade_history",
		"/system/get_upgrade_check", "/system/nas_power", "/usermanager/deactive_user",
		"/usermanager/active_user", "/usermanager/set_nickname", "/helpercenter/upload_log",
	} {
		if strings.Contains(path, part) {
			return true
		}
	}
	return false
}

// GetPowerStatus 查询电源状态，返回 data.power（开机实测为 "on"）。
func (c *Client) GetPowerStatus(ctx context.Context) (string, error) {
	var resp struct {
		Power string `json:"power"`
	}
	if err := c.doRead(ctx, "/cgi-bin/luci/system/get_power_status", struct{}{}, &resp); err != nil {
		return "", fmt.Errorf("读取电源状态: %w", err)
	}
	return strings.ToLower(strings.TrimSpace(resp.Power)), nil
}

// NASPower 发送电源控制指令；power 仅接受 PowerValueOff 或 PowerValueReboot，不做自动重试。
func (c *Client) NASPower(ctx context.Context, power string) error {
	power = strings.ToLower(strings.TrimSpace(power))
	if power != PowerValueOff && power != PowerValueReboot {
		return fmt.Errorf("不支持的电源控制参数: %q", power)
	}
	if err := c.Do(ctx, "/cgi-bin/luci/system/nas_power", map[string]any{"power": power}, nil); err != nil {
		return fmt.Errorf("发送电源指令失败: %w", err)
	}
	return nil
}
