package usecases

// 署名鍵の状態遷移表から予測し、ローテーション、無効化、重複期間の経過、アーカイブ、確認付きの有効化の結果と比べる。

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/ambi/idmagic/idmagic/signingkeys/internal/db_postgres"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

//spec:covers REQ-SIGNINGKEYS-006: SigningKeyLifecycle の表のすべてのセルと乱数の操作列で、結果、状態、イベントが表の予測と一致すること。
func TestSigningKeyLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../domain/testdata/SigningKeyLifecycle.statemachine.json", Seed: 11219,
		// 退役は時刻で判定するので、イベントを発行しない。
		Silent: []string{"SigningKeyRetired", "管理者による無効化"},
		Event: func(cell testing_statematrix.Cell) string {
			switch cell.Operation {
			case "アーカイブの実行":
				return "SigningKeyArchived"
			case "検証用の鍵の無効化":
				return "管理者による無効化"
			}
			return ""
		},
		New: func(t *testing.T) testing_statematrix.Subject {
			t.Helper()
			store, err := newKeyStore(t)
			if err != nil {
				t.Fatal(err)
			}
			xml := signingports.WithKeyUsage(testing_tenant.Default(t.Context()), signingdomain.KeyUsageXMLFederationSigning)
			return &signingKeySubject{store: store, shared: xml, ctx: signingports.WithKeyScope(xml, "model"), now: time.Now().UTC().Truncate(time.Microsecond)}
		},
	}.Check(t)
}

const modelGrace = 7 * 24 * time.Hour

// signingKeySubject は、すべての状態を取れる、専用のスコープの XML 鍵の集合の中の一つの鍵である。
type signingKeySubject struct {
	store *db_postgres.KeyStore
	// ctx は対象の鍵の集合、shared は即時の交代を断る共有の XML 鍵の集合を選ぶ。
	ctx, shared context.Context
	now         time.Time
	kid         string
	events      []string
}

// emit は、対象の鍵についてのイベントだけを記録する。同じ集合の別の鍵の交代は数えない。
func (s *signingKeySubject) emit(event spec.DomainEvent) {
	switch e := event.(type) {
	case *signingdomain.SigningKeyRotated:
		if e.NewKID != s.kid && e.PreviousKID != s.kid {
			return
		}
	case *signingdomain.SigningKeyArchived:
		if e.Kid != s.kid {
			return
		}
	}
	s.events = append(s.events, event.EventType())
}

func (s *signingKeySubject) rotate(ctx context.Context) error {
	_, err := RotateSigningKey(ctx, RotateSigningKeyDeps{KeyStore: s.store, Emit: s.emit, Grace: modelGrace}, s.now)
	return err
}

func (s *signingKeySubject) archive() error {
	_, err := ArchiveExpiredSigningKeys(s.ctx, ArchiveExpiredSigningKeysDeps{KeyStore: s.store, Emit: s.emit}, s.now)
	return err
}

func (s *signingKeySubject) Seed(t *testing.T, state string) {
	t.Helper()
	key, err := s.store.Provision(s.ctx, s.now)
	if err != nil {
		t.Fatal(err)
	}
	s.kid = key.Kid
	switch state {
	case "Active":
	case "Prepared":
		result, prepareErr := s.store.Prepare(s.ctx, s.now)
		if err = prepareErr; err == nil {
			s.kid = result.Next.Kid
		}
	case "Verifying":
		err = s.rotate(s.ctx)
	case "Retired", "Archived":
		err = s.rotate(s.ctx)
		s.now = s.now.Add(modelGrace)
		if err == nil && state == "Archived" {
			err = s.archive()
		}
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func (s *signingKeySubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	s.events = nil
	var err error
	switch cell.Operation {
	case "ローテーション":
		switch cell.Outcome.Condition {
		case "", "共有 XML 以外で、準備済みの鍵がない":
			err = s.rotate(s.ctx)
		case "共有 XML":
			if _, provisionErr := s.store.Provision(s.shared, s.now); provisionErr != nil {
				t.Fatal(provisionErr)
			}
			err = s.rotate(s.shared)
		case "準備済みの鍵がある":
			prepared, prepareErr := s.store.Prepare(s.ctx, s.now)
			if prepareErr != nil {
				t.Fatal(prepareErr)
			}
			err = s.rotate(s.ctx)
			// 続く操作の列が準備済みの鍵のない集合から始まるよう、準備を取り消す。
			if _, _, disableErr := s.store.Disable(s.ctx, prepared.Next.Kid); disableErr != nil {
				t.Fatal(disableErr)
			}
		default:
			t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
		}
	case "検証用の鍵の無効化":
		_, err = DisableSigningKey(s.ctx, DisableSigningKeyDeps{KeyStore: s.store, Emit: s.emit}, s.kid)
	case "重複期間の経過":
		s.now = s.now.Add(modelGrace)
	case "アーカイブの実行":
		err = s.archive()
	case "確認付きの有効化":
		var result signingdomain.RotationResult
		result, err = s.store.Activate(s.ctx, s.kid, s.now, modelGrace)
		// イベントは管理の HTTP ハンドラーが Changed を見て発行する。発行そのものはハンドラーのテストが確かめる。
		if err == nil && result.Changed {
			s.events = append(s.events, "SigningKeyRotated")
		}
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	refusal := ""
	if errors.Is(err, signingdomain.ErrPrepublicationRequired) || errors.Is(err, signingdomain.ErrKeyNotPrepared) || errors.Is(err, signingdomain.ErrActiveSigningKeyCannotBeDisabled) {
		refusal = "400 invalid_request"
	} else if err != nil {
		t.Fatal(err)
	}
	key, err := s.store.FindByKID(s.ctx, s.kid)
	if err != nil || key == nil {
		t.Fatalf("FindByKID = (%v, %v)", key, err)
	}
	state := "Verifying"
	switch {
	case key.ArchivedAt != nil:
		state = "Archived"
	case key.Active:
		state = "Active"
	case key.Prepared:
		state = "Prepared"
	case key.ExpiresAt != nil && !s.now.Before(*key.ExpiresAt):
		state = "Retired"
	}
	return testing_statematrix.Observation{State: state, Refusal: refusal, Events: s.events}
}
