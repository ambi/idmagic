package mcp

import (
	"slices"
	"testing"
)

//spec:covers REQ-UPSTREAMOAUTH-020: メタデータは resource の path を継いだ URL、次に origin 直下の URL の順に探す。path が空なら一件だけである。
func TestProtectedResourceMetadataURLsInsertThePathFirst(t *testing.T) {
	cases := map[string][]string{
		"https://mcp.example.com/tenant/mcp": {
			"https://mcp.example.com/.well-known/oauth-protected-resource/tenant/mcp",
			"https://mcp.example.com/.well-known/oauth-protected-resource",
		},
		"https://mcp.example.com:8443": {"https://mcp.example.com:8443/.well-known/oauth-protected-resource"},
		"https://mcp.example.com/":     {"https://mcp.example.com/.well-known/oauth-protected-resource"},
	}
	for resource, want := range cases {
		got, err := ProtectedResourceMetadataURLs(resource)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("%s: got %v %v; want %v", resource, got, err, want)
		}
	}
}
