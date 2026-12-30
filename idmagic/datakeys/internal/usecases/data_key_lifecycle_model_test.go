package usecases

// データ鍵のライフサイクルを状態遷移表から予測し、バージョン 1 の鍵に起こした操作の結果と比べる。

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"

	datakeysdomain "github.com/ambi/idmagic/idmagic/datakeys/internal/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
)

//spec:covers REQ-DATAKEYS-002: DataEncryptionKeyLifecycle の表のすべてのセルと乱数の操作列で、ローテーション、無効化、破棄、復号の結果、状態、イベントが表の予測と一致すること。
func TestDataEncryptionKeyLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../testdata/DataEncryptionKeyLifecycle.statemachine.json", Seed: 11202,
		New: func(t *testing.T) testing_statematrix.Subject { t.Helper(); return newDataKeySubject(t) },
	}.Check(t)
}

// dataKeySubject はテナントのバージョン 1 の鍵を対象にする。
type dataKeySubject struct {
	deps     Deps
	cache    *DataKeyCache
	pending  pendingRows
	tenantID string
	now      time.Time
	events   []string
}

// pendingRows は、まだ新しい鍵へ移していない行の数だけを答える移行役である。
type pendingRows struct{ count int }

func (p *pendingRows) ReencryptBatch(context.Context, string, int, int, []int32) (int, error) {
	return 0, nil
}

func (p *pendingRows) PendingCount(context.Context, string, int) (int, error) { return p.count, nil }

func newDataKeySubject(t *testing.T) *dataKeySubject {
	t.Helper()
	s := &dataKeySubject{deps: newTestDeps(t), tenantID: rows.ID("tenant-a"), now: clock.Now()}
	s.cache = NewDataKeyCache(s.deps.Repository, s.deps.Crypto)
	s.deps.Cache = s.cache
	s.deps.Migrators = NewMigratorRegistry()
	s.deps.Migrators.Register("rows", &s.pending)
	// ほかのバージョンのイベントは、対象の鍵の遷移ではない。
	s.deps.Emit = func(event spec.DomainEvent) {
		version := 0
		switch e := event.(type) {
		case *datakeysdomain.DataEncryptionKeyRotated:
			version = e.PreviousVersion
		case *datakeysdomain.DataEncryptionKeyDisabled:
			version = e.Version
		case *datakeysdomain.DataEncryptionKeyDestroyed:
			version = e.Version
		}
		if version == 1 {
			s.events = append(s.events, event.EventType())
		}
	}
	return s
}

func (s *dataKeySubject) Seed(t *testing.T, state string) {
	t.Helper()
	ctx := t.Context()
	_, err := BootstrapTenantDataKey(ctx, s.deps, s.tenantID, s.now)
	if err == nil && state != string(datakeysdomain.DataKeyStatusActive) {
		_, err = RotateTenantDataKey(ctx, s.deps, s.tenantID, s.now)
	}
	if err != nil {
		t.Fatal(err)
	}
	switch datakeysdomain.DataKeyStatus(state) {
	case datakeysdomain.DataKeyStatusActive, datakeysdomain.DataKeyStatusRetiring:
	case datakeysdomain.DataKeyStatusDisabled:
		err = DisableTenantDataKey(ctx, s.deps, s.tenantID, 1, s.now)
	case datakeysdomain.DataKeyStatusDestroyed:
		err = DestroyTenantDataKey(ctx, s.deps, s.tenantID, 1, s.now)
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func (s *dataKeySubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	switch cell.Outcome.Condition {
	case "", "参照の移行が完了":
		s.pending.count = 0
	case "未移行の参照が残る":
		s.pending.count = 1
	default:
		t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
	}
	s.events = nil
	ctx := t.Context()
	var err error
	switch cell.Operation {
	case "ローテーション":
		_, err = RotateTenantDataKey(ctx, s.deps, s.tenantID, s.now)
	case "無効化":
		err = DisableTenantDataKey(ctx, s.deps, s.tenantID, 1, s.now)
	case "破棄":
		err = DestroyTenantDataKey(ctx, s.deps, s.tenantID, 1, s.now)
	case "暗号文の復号":
		_, err = s.cache.GetByVersion(ctx, s.tenantID, 1)
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	key, findErr := s.deps.Repository.FindByVersion(ctx, s.tenantID, 1)
	if findErr != nil {
		t.Fatal(findErr)
	}
	return testing_statematrix.Observation{State: string(key.Status), Refusal: dataKeyRefusal(t, err), Events: s.events}
}

func dataKeyRefusal(t *testing.T, err error) string {
	t.Helper()
	switch {
	case err == nil:
		return ""
	case errors.Is(err, datakeysdomain.ErrDataKeyIsActive), errors.Is(err, datakeysdomain.ErrDataKeyNotDisableable), errors.Is(err, datakeysdomain.ErrDataKeyNotDestroyable):
		return "InvalidRequestError"
	case errors.Is(err, datakeysdomain.ErrDataKeyStillReferenced):
		return "DataKeyStillReferencedError"
	case errors.Is(err, envelope_crypto.ErrDataKeyUnavailable):
		return "DataKeyUnavailableError"
	}
	t.Fatal(err)
	return ""
}
