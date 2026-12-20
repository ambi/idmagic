package managed

import (
	"testing"

	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/upstreamoauth"
)

//spec:covers REQ-UPSTREAMOAUTH-016: 必須の監査が未配線の構成は MCP の代理転送を提供しない。
func TestManagedMcpForwarderRequiresAudit(t *testing.T) {
	module := upstreamoauth.NewMemoryModule()
	if McpForwarder(module, nil) != nil {
		t.Fatal("provided forwarding without audit")
	}
	if McpForwarder(module, func(spec.DomainEvent) {}) == nil {
		t.Fatal("audited forwarding is unavailable")
	}
}
