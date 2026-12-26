package jobs

import (
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

func TestNewEnqueuerInTxRequiresATransaction(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("nil transaction did not panic")
		}
	}()
	NewEnqueuerInTx(nil, tenancy.NewMemoryModule().QuotaRepo, func(spec.DomainEvent) {})
}
