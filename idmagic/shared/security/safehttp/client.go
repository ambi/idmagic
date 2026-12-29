// Package safehttp は、利用者が指定できる URL へ接続する HTTP クライアントを組み立てる。公開アドレスと、
// 運用者が許した範囲だけに接続し、内部のネットワークへの到達 (SSRF) を防ぐ (REQ-SYSTEM-042)。
package safehttp

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/net/http/httpproxy"
)

// Config controls the hardened client built by NewClient.
type Config struct {
	DialTimeout    time.Duration
	TLSTimeout     time.Duration
	RequestTimeout time.Duration
	MaxRedirects   int
	// ValidateURL re-checks scheme/authority on the initial request and on
	// every redirect hop (e.g. https-only, no userinfo, no fragment).
	ValidateURL func(rawURL string) error
	// Destinations decides which addresses may be dialed; the zero value
	// allows public addresses only.
	Destinations Destinations
	// ProxyConfig selects the forwarding proxy per request; nil defaults to
	// httpproxy.FromEnvironment (HTTP_PROXY, HTTPS_PROXY, NO_PROXY, and the
	// lowercase spellings). A proxy is used only after the destination host
	// passes Destinations; NO_PROXY matches and absent configuration keep the
	// checked direct dial (REQ-SYSTEM-038).
	ProxyConfig *httpproxy.Config
}

// proxyDialPorts maps a proxy URL scheme to the port the transport dials
// when the URL carries no explicit port, mirroring net/http's canonicalAddr.
var proxyDialPorts = map[string]string{
	"http":    "80",
	"https":   "443",
	"socks5":  "1080",
	"socks5h": "1080",
}

func canonicalProxyAddr(u *url.URL) string {
	port := u.Port()
	if port == "" {
		port = proxyDialPorts[u.Scheme]
	}
	return net.JoinHostPort(u.Hostname(), port)
}

// proxyFunc builds the REQ-SYSTEM-038 proxy selection for a Transport: the
// returned proxy func applies cfg to each request and runs check on the
// destination hostname before the request is handed to the proxy, and the
// returned predicate reports whether a dial address is the proxy itself, so
// a caller's dialer can skip its destination check for those dials. The
// proxy func is nil when cfg selects no proxy for http or https targets.
func proxyFunc(cfg *httpproxy.Config, check func(ctx context.Context, host string) error) (func(*http.Request) (*url.URL, error), func(address string) bool) {
	envProxy := cfg.ProxyFunc()
	proxyAddrs := map[string]bool{}
	for _, scheme := range []string{"http", "https"} {
		if u, err := envProxy(&url.URL{Scheme: scheme, Host: "safehttp.invalid"}); err == nil && u != nil {
			proxyAddrs[canonicalProxyAddr(u)] = true
		}
	}
	isProxyDial := func(address string) bool { return proxyAddrs[address] }
	if len(proxyAddrs) == 0 {
		return nil, isProxyDial
	}
	return func(req *http.Request) (*url.URL, error) {
		u, err := envProxy(req.URL)
		if err != nil || u == nil {
			return u, err
		}
		if err := check(req.Context(), req.URL.Hostname()); err != nil {
			return nil, err
		}
		return u, nil
	}, isProxyDial
}

// NewTransport は、接続のたびに宛先を解決して検査し、検査したアドレスへだけ接続する Transport を返す。
// 名前解決の応答やリダイレクトが内部のアドレスを指しても、接続する前に拒否する。
//
// 転送プロキシを使う宛先は、プロキシへ渡す前に検査する。プロキシは検査の外で宛先を解決するためである。
// プロキシ自身への接続は検査しないので、内部にあるプロキシも使える (REQ-SYSTEM-038)。
func NewTransport(cfg Config) *http.Transport {
	proxyConfig := cfg.ProxyConfig
	if proxyConfig == nil {
		proxyConfig = httpproxy.FromEnvironment()
	}
	proxy, isProxyDial := proxyFunc(proxyConfig, func(ctx context.Context, host string) error {
		_, err := cfg.Destinations.Resolve(ctx, host)
		return err
	})
	dialer := &net.Dialer{Timeout: cfg.DialTimeout}
	return &http.Transport{
		Proxy: proxy,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if isProxyDial(address) {
				return dialer.DialContext(ctx, network, address)
			}
			host, port, err := net.SplitHostPort(address)
			if err != nil {
				return nil, err
			}
			addresses, err := cfg.Destinations.Resolve(ctx, host)
			if err != nil {
				return nil, err
			}
			var failures []error
			for _, resolved := range addresses {
				connection, err := dialer.DialContext(ctx, network, net.JoinHostPort(resolved.String(), port))
				if err == nil {
					return connection, nil
				}
				failures = append(failures, err)
			}
			return nil, errors.Join(failures...)
		},
		TLSHandshakeTimeout: cfg.TLSTimeout,
	}
}

// NewClient は NewTransport を使うクライアントを返す。リダイレクトは、cfg.ValidateURL を通る宛先へ
// cfg.MaxRedirects 回まで追う。
func NewClient(cfg Config) *http.Client {
	return &http.Client{
		Transport: NewTransport(cfg),
		Timeout:   cfg.RequestTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= cfg.MaxRedirects {
				return errors.New("too many redirects")
			}
			return cfg.ValidateURL(req.URL.String())
		},
	}
}

// RefuseRedirect は、転送を追わずに転送の応答をそのまま返す http.Client.CheckRedirect である。
// 運用者か製品が決めた宛先のクライアントに使う。net/http は、別のホストへの転送で Authorization を
// 落とすが、X-Vault-Token のような独自のヘッダーと 307 の本文はそのまま送るからである
// (REQ-SYSTEM-043)。
func RefuseRedirect(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
