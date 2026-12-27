package db_memory

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/workloadidentity/internal/testing_contract"
)

//spec:covers REQ-WORKLOADIDENTITY-028: 対応付けの変更は発行元の設定バージョンを進め、重複を拒否し、テナント境界を保つ
func TestWAGAgentLinkContract(t *testing.T) {
	testing_contract.RunWAGAgentLinks(t, testing_contract.WAGAgentLinkFixture{
		Repository: NewWAGRepository(), TenantA: "a", TenantB: "b", ProviderID: "provider", AgentID: "agent", OtherAgentID: "other-agent",
		Missing: "missing", LinkIDs: [4]string{"l1", "l2", "l3", "l4"}, Now: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
	})
}
