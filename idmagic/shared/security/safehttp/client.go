// Package safehttp builds http.Client instances that only reach public IP
// addresses, protecting fetchers that dereference a client-supplied URL
// (JWKS jwks_uri, Client ID Metadata Documents) from SSRF into internal
// networks. Extracted from tokens_jose.JWKResolver so both fetchers share
// one hardened dialer.
package safehttp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/net/http/httpproxy"
)

var cgnatNetwork = &net.IPNet{
	IP:   net.IPv4(100, 64, 0, 0),
	Mask: net.CIDRMask(10, 32),
}

// IsPublicIP reports whether ip is routable on the public internet: not
// private, loopback, link-local, multicast, unspecified, or CGNAT
// (100.64.0.0/10).
func IsPublicIP(ip net.IP) bool {
	return ip != nil &&
		!ip.IsPrivate() &&
		!ip.IsLoopback() &&
		!ip.IsLinkLocalUnicast() &&
		!ip.IsLinkLocalMulticast() &&
		!ip.IsUnspecified() &&
		!ip.IsMulticast() &&
		!cgnatNetwork.Contains(ip)
}

// SafeIPs resolves host and returns its addresses, failing if host is
// itself a non-public IP literal or resolves to any non-public address.
// A nil resolver defaults to net.DefaultResolver.
func SafeIPs(ctx context.Context, resolver *net.Resolver, host string) ([]net.IP, error) {
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	if ip := net.ParseIP(host); ip != nil {
		if !IsPublicIP(ip) {
			return nil, errors.New("host resolves to a non-public address")
		}
		return []net.IP{ip}, nil
	}
	addresses, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, fmt.Errorf("resolve host: %w", err)
	}
	out := make([]net.IP, 0, len(addresses))
	for _, address := range addresses {
		if !IsPublicIP(address.IP) {
			return nil, errors.New("host resolves to a non-public address")
		}
		out = append(out, address.IP)
	}
	if len(out) == 0 {
		return nil, errors.New("host has no addresses")
	}
	return out, nil
}

// Config controls the hardened client built by NewClient.
type Config struct {
	DialTimeout    time.Duration
	TLSTimeout     time.Duration
	RequestTimeout time.Duration
	MaxRedirects   int
	// ValidateURL re-checks scheme/authority on the initial request and on
	// every redirect hop (e.g. https-only, no userinfo, no fragment).
	ValidateURL func(rawURL string) error
	// Resolver overrides name resolution for the SSRF checks; nil defaults
	// to net.DefaultResolver.
	Resolver *net.Resolver
	// ProxyConfig selects the forwarding proxy per request; nil defaults to
	// httpproxy.FromEnvironment (HTTP_PROXY, HTTPS_PROXY, NO_PROXY, and the
	// lowercase spellings). A proxy is used only after the destination host
	// passes SafeIPs; NO_PROXY matches and absent configuration keep the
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

// ProxyFunc builds the REQ-SYSTEM-038 proxy selection for a Transport: the
// returned proxy func applies cfg to each request and runs check on the
// destination hostname before the request is handed to the proxy, and the
// returned predicate reports whether a dial address is the proxy itself, so
// a caller's dialer can skip its destination check for those dials. The
// proxy func is nil when cfg selects no proxy for http or https targets.
func ProxyFunc(cfg *httpproxy.Config, check func(ctx context.Context, host string) error) (func(*http.Request) (*url.URL, error), func(address string) bool) {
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

// NewClient builds an *http.Client whose dialer resolves each host via
// SafeIPs before connecting — so a DNS answer or redirect pointing at a
// private/loopback/link-local address is rejected rather than followed —
// and whose CheckRedirect re-validates each hop with cfg.ValidateURL and
// caps the redirect count.
//
// When a forwarding proxy is configured, the destination host is checked
// with SafeIPs before the request is handed to the proxy, because the proxy
// would otherwise resolve and connect to the final target outside the
// checked dial path. Dials addressed to the proxy itself skip the check so
// an internal proxy stays reachable (REQ-SYSTEM-038).
func NewClient(cfg Config) *http.Client {
	resolver := cfg.Resolver
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	proxyConfig := cfg.ProxyConfig
	if proxyConfig == nil {
		proxyConfig = httpproxy.FromEnvironment()
	}
	// Dials to the proxy itself skip the destination check; the check
	// already ran in transport.Proxy.
	proxy, isProxyDial := ProxyFunc(proxyConfig, func(ctx context.Context, host string) error {
		_, err := SafeIPs(ctx, resolver, host)
		return err
	})
	transport := &http.Transport{
		Proxy: proxy,
		DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
			if !isProxyDial(address) {
				host, port, err := net.SplitHostPort(address)
				if err != nil {
					return nil, err
				}
				ips, err := SafeIPs(ctx, resolver, host)
				if err != nil {
					return nil, err
				}
				address = net.JoinHostPort(ips[0].String(), port)
			}
			return (&net.Dialer{Timeout: cfg.DialTimeout}).DialContext(ctx, network, address)
		},
		TLSHandshakeTimeout: cfg.TLSTimeout,
	}
	return &http.Client{
		Transport: transport,
		Timeout:   cfg.RequestTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= cfg.MaxRedirects {
				return errors.New("too many redirects")
			}
			return cfg.ValidateURL(req.URL.String())
		},
	}
}
