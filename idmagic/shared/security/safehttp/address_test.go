package safehttp

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"golang.org/x/net/http/httpproxy"
)

//spec:covers REQ-SYSTEM-042: 公開アドレスの判定の両側。
func TestIsPublicAddress(t *testing.T) {
	public := []string{"8.8.8.8", "1.1.1.1", "100.63.255.255", "100.128.0.0", "2606:4700::1111"}
	blocked := []string{
		"0.0.0.1", "10.0.0.1", "100.64.0.1", "100.100.1.1", "100.127.255.255", "127.0.0.1", "169.254.169.254",
		"172.16.0.1", "192.0.0.1", "192.0.2.1", "192.168.1.1", "198.18.0.1", "198.51.100.1",
		"203.0.113.1", "224.0.0.1", "240.0.0.1", "255.255.255.255",
		"::", "::1", "::ffff:10.0.0.1", "64:ff9b::a00:1", "64:ff9b::808:808", "64:ff9b:1::a00:1", "2001::1", "fec0::1", "fe80::1%eth0", "100::1", "2001:db8::1", "2002:a00:1::",
		"fc00::1", "fd00:ec2::254", "fe80::1", "ff02::1",
	}
	for _, s := range public {
		if !IsPublicAddress(netip.MustParseAddr(s)) {
			t.Errorf("%s should be public", s)
		}
	}
	for _, s := range blocked {
		if IsPublicAddress(netip.MustParseAddr(s)) {
			t.Errorf("%s should be blocked", s)
		}
	}
}

//spec:covers REQ-SYSTEM-042: 解決したアドレスに許さないものが一つでもあれば、どのアドレスへも接続しない。運用者が許した範囲だけは内部でも接続する。
func TestTransportDialsOnlyAllowedDestinations(t *testing.T) {
	t.Parallel()
	reached := 0
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached++ }))
	t.Cleanup(server.Close)
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	loopback := []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	for name, tc := range map[string]struct {
		addresses []string
		allowed   []netip.Prefix
		reaches   bool
	}{
		"許した範囲":        {[]string{"127.0.0.1"}, loopback, true},
		"許していない":       {[]string{"127.0.0.1"}, nil, false},
		"許さないアドレスとの混在": {[]string{"127.0.0.1", "10.0.0.1"}, loopback, false},
		"公開アドレスとの混在":   {[]string{"8.8.8.8", "127.0.0.1"}, nil, false},
		"アドレスなし":       {nil, loopback, false},
	} {
		reached = 0
		transport := NewTransport(Config{DialTimeout: time.Second, ProxyConfig: &httpproxy.Config{}, Destinations: Destinations{
			Allowed: tc.allowed,
			Lookup: func(context.Context, string) ([]netip.Addr, error) {
				var out []netip.Addr
				for _, address := range tc.addresses {
					out = append(out, netip.MustParseAddr(address))
				}
				return out, nil
			},
		}})
		response, err := (&http.Client{Transport: transport}).Get("http://service.example:" + port + "/")
		if err == nil {
			_ = response.Body.Close()
		}
		if (reached == 1) != tc.reaches || !tc.reaches && !errors.Is(err, ErrAddressNotAllowed) {
			t.Errorf("%s: reached=%d err=%v", name, reached, err)
		}
		transport.CloseIdleConnections()
	}
}
