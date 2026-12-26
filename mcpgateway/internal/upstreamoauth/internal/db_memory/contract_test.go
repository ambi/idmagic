package db_memory

import (
	"testing"
	"time"
	"uuid"

	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/testing_contract"
)

//spec:covers REQ-UPSTREAMOAUTH-012: バージョンとリースの条件付き更新、REQ-UPSTREAMOAUTH-004: 連携の束縛と一回性、REQ-UPSTREAMOAUTH-002: 削除が接続を消すこと
func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(*testing.T) testing_contract.Fixture {
		store := NewStore()
		return testing_contract.Fixture{
			Connectors: store.Connectors(), Connections: store.Connections(), Attempts: store.Attempts(),
			TenantA: "tenant-a", TenantB: "tenant-b", UserA: "user-a", NewID: func() string { return uuid.NewV4().String() },
			Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
	})
}
