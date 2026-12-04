package db_memory

import (
	"fmt"
	"testing"
	"time"

	wsfeddomain "github.com/ambi/idmagic/backend/wsfederation/domain"
	"github.com/ambi/idmagic/backend/wsfederation/internal/testing_contract"
)

func TestPersistenceContract(t *testing.T) {
	testing_contract.Run(t, func(*testing.T) testing_contract.Fixture {
		return testing_contract.Fixture{
			Repository: NewWsFedRelyingPartyRepository(), TenantA: "tenant-a", TenantB: "tenant-b",
			Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
	})
}

//spec:covers REQ-WSFEDERATION-001: 観測記録がテナントとドメインごとに一件で、古い取得時刻で上書きされず、別テナントから読めないこと。
func TestEntraObservationPersistenceContract(t *testing.T) {
	testing_contract.RunEntraObservations(t, func(*testing.T) testing_contract.ObservationFixture {
		return testing_contract.ObservationFixture{
			Repository: NewEntraFederationObservationRepository(), TenantA: "tenant-a", TenantB: "tenant-b",
			Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		}
	})
}

//spec:covers REQ-WSFEDERATION-001: Entra の連携が Microsoft 365 のアプリごとに保存され、Entra のテナントごとに一つに限られ、構成がほかのアプリの連携を変えず、ドメインが残る連携を消さないこと。
func TestEntraPersistenceContract(t *testing.T) {
	testing_contract.RunEntra(t, func(*testing.T) testing_contract.EntraFixture {
		repo := NewWsFedRelyingPartyRepository()
		next := 0
		return testing_contract.EntraFixture{
			Repository: repo, TenantA: "tenant-a", TenantB: "tenant-b", Now: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
			NewApplication: func(*testing.T, string) string {
				next++
				return fmt.Sprintf("00000000-0000-4000-8000-%012d", next)
			},
			Insert: func(_ *testing.T, rp *wsfeddomain.WsFedRelyingParty) error { return repo.InsertEntra(rp) },
		}
	})
}
