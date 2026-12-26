package domain

import (
	"net/netip"
	"net/url"
)

// ProtectedTransport は、トークンや cookie を運ぶ URL の通信が、途中で読まれない経路かを返す。
// HTTPS か、この端末の外へ出ないループバック宛ての HTTP だけを認める (REQ-MCPGATEWAY-001、REQ-MCPGATEWAY-027)。
func ProtectedTransport(u *url.URL) bool {
	switch u.Scheme {
	case "https":
		return u.Hostname() != ""
	case "http":
		if u.Hostname() == "localhost" {
			return true
		}
		address, err := netip.ParseAddr(u.Hostname())
		return err == nil && address.Unmap().IsLoopback()
	}
	return false
}
