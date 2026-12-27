package nas

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"syscall"
	"time"
)

// ErrNonLANAddress 表示目标地址不在局域网范围内。
var ErrNonLANAddress = errors.New("目标地址不属于局域网范围")

// LANAddress 表示经过局域网校验的解析地址。
type LANAddress struct {
	IP   net.IP
	Zone string
}

// String 返回地址文本。
func (a LANAddress) String() string {
	if a.Zone != "" {
		return a.IP.String() + "%" + a.Zone
	}
	return a.IP.String()
}

// IsLANIP 判断 IP 是否属于私有网段、回环地址或链路本地地址。
func IsLANIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
}

// ResolveLAN 解析设备地址并校验全部解析结果属于局域网范围。
func ResolveLAN(ctx context.Context, host string) ([]LANAddress, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return nil, errors.New("设备地址为空")
	}
	if strings.Contains(host, "://") || strings.ContainsAny(host, "/?#") {
		return nil, fmt.Errorf("设备地址格式错误: %s", host)
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = strings.TrimPrefix(strings.TrimSuffix(host, "]"), "[")
	}
	if ip := net.ParseIP(host); ip != nil {
		if !IsLANIP(ip) {
			return nil, fmt.Errorf("%w: %s", ErrNonLANAddress, ip)
		}
		return []LANAddress{{IP: ip}}, nil
	}
	if parsedHost, _, err := net.SplitHostPort(host); err == nil && parsedHost != "" {
		return nil, fmt.Errorf("设备地址只填写主机名或 IP，端口通过端口字段配置: %s", host)
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("解析设备地址 %s: %w", host, err)
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("设备地址 %s 没有解析结果", host)
	}
	addresses := make([]LANAddress, 0, len(ips))
	for _, addr := range ips {
		if !IsLANIP(addr.IP) {
			return nil, fmt.Errorf("%w: %s 解析到 %s", ErrNonLANAddress, host, addr.IP)
		}
		addresses = append(addresses, LANAddress{IP: addr.IP, Zone: addr.Zone})
	}
	return addresses, nil
}

func dialLAN(ctx context.Context, network, addr string, addresses []LANAddress, timeout time.Duration) (net.Conn, error) {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, fmt.Errorf("解析目标地址 %s: %w", addr, err)
	}
	dialer := &net.Dialer{
		Timeout: timeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip := parseIPHost(host)
			if !IsLANIP(ip) {
				return fmt.Errorf("%w: %s", ErrNonLANAddress, host)
			}
			return nil
		},
	}
	var lastErr error
	for _, address := range addresses {
		target := net.JoinHostPort(address.String(), port)
		conn, err := dialer.DialContext(ctx, network, target)
		if err == nil {
			return conn, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			break
		}
	}
	if lastErr == nil {
		lastErr = errors.New("没有可用的局域网地址")
	}
	return nil, lastErr
}

func parseIPHost(host string) net.IP {
	if index := strings.IndexByte(host, '%'); index >= 0 {
		host = host[:index]
	}
	return net.ParseIP(host)
}
