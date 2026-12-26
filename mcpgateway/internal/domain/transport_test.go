package domain

import (
	"net/url"
	"testing"
)

//spec:covers REQ-MCPGATEWAY-001, REQ-MCPGATEWAY-027: 平文の HTTP はループバックの宛先だけで認め、ループバックに似た名前とほかのアドレスでは認めない
func TestProtectedTransport(t *testing.T) {
	t.Parallel()
	for raw, want := range map[string]bool{
		"https://gateway.example":        true,
		"http://localhost:8090":          true,
		"http://127.0.0.1:8090/realms/a": true,
		"http://127.8.9.1":               true,
		"http://[::1]:8090":              true,
		"http://gateway.example":         false,
		"http://localhost.example":       false,
		"http://127.0.0.1.example":       false,
		"http://localhost@evil.example":  false,
		"http://10.0.0.1":                false,
		"http://0.0.0.0":                 false,
		"http://192.168.0.1":             false,
		"ftp://localhost":                false,
		"https:///path":                  false,
	} {
		u, err := url.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		if got := ProtectedTransport(u); got != want {
			t.Errorf("%s: got %v, want %v", raw, got, want)
		}
	}
}
