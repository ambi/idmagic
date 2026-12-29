package cli

import (
	"net/http"
	"net/netip"
	"time"

	"golang.org/x/net/http/httpproxy"

	"github.com/ambi/idmagic/idmagic/shared/security/safehttp"
)

const upstreamDialTimeout = 10 * time.Second

// managedUpstreamTransport は、公開アドレスと運用者が許した範囲だけに接続する (REQ-MCPGATEWAY-033)。
// 転送プロキシの設定は読まず、空の設定を渡して確かめたアドレスへ直接接続する。
func managedUpstreamTransport(networks []netip.Prefix) http.RoundTripper {
	transport := safehttp.NewTransport(safehttp.Config{
		DialTimeout: upstreamDialTimeout, TLSTimeout: upstreamDialTimeout,
		Destinations: safehttp.Destinations{Allowed: networks}, ProxyConfig: &httpproxy.Config{},
	})
	transport.ForceAttemptHTTP2 = true
	transport.IdleConnTimeout = 90 * time.Second
	return transport
}
