package nas

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"
)

func TestIsLANIP(t *testing.T) {
	cases := []struct {
		ip   string
		want bool
	}{
		{"192.168.56.100", true},
		{"10.10.10.188", true},
		{"172.16.0.1", true},
		{"127.0.0.1", true},
		{"169.254.1.1", true},
		{"::1", true},
		{"fc00::1", true},
		{"fe80::1", true},
		{"8.8.8.8", false},
		{"1.1.1.1", false},
		{"2001:4860:4860::8888", false},
	}
	for _, tc := range cases {
		ip := net.ParseIP(tc.ip)
		if ip == nil {
			t.Fatalf("invalid test IP: %s", tc.ip)
		}
		if got := IsLANIP(ip); got != tc.want {
			t.Errorf("IsLANIP(%s) = %v, want %v", tc.ip, got, tc.want)
		}
	}
	if IsLANIP(nil) {
		t.Error("IsLANIP(nil) = true, want false")
	}
}

func TestResolveLAN(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	addresses, err := ResolveLAN(ctx, "192.168.56.100")
	if err != nil {
		t.Fatalf("ResolveLAN(private IP) error = %v", err)
	}
	if len(addresses) != 1 || addresses[0].IP.String() != "192.168.56.100" {
		t.Fatalf("ResolveLAN(private IP) = %+v", addresses)
	}
	if _, err := ResolveLAN(ctx, "8.8.8.8"); !errors.Is(err, ErrNonLANAddress) {
		t.Fatalf("ResolveLAN(public IP) error = %v, want ErrNonLANAddress", err)
	}
	if _, err := ResolveLAN(ctx, "192.168.56.100:443"); err == nil {
		t.Fatal("ResolveLAN(host with port) error = nil, want error")
	}
	if _, err := ResolveLAN(ctx, "https://192.168.56.100"); err == nil {
		t.Fatal("ResolveLAN(URL) error = nil, want error")
	}
	if _, err := ResolveLAN(ctx, " "); err == nil {
		t.Fatal("ResolveLAN(empty) error = nil, want error")
	}
}
