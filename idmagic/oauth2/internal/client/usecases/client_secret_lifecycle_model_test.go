package usecases

// クライアントシークレットの状態遷移表から予測し、個別の失効と期限切れの結果と比べる。

import (
	"errors"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
)

//spec:covers REQ-OAUTH2-036: ClientSecretCredentialLifecycle の表のすべてのセルと乱数の操作列で、個別の失効と期限切れの結果、状態、イベントが表の予測と一致すること。
func TestClientSecretCredentialLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../../testdata/ClientSecretCredentialLifecycle.statemachine.json", Seed: 11215,
		Silent: []string{"Expire"},
		New:    func(t *testing.T) testing_statematrix.Subject { t.Helper(); return newClientSecretSubject(t) },
	}.Check(t)
}

type clientSecretSubject struct {
	deps   AdminOAuth2ClientDeps
	now    time.Time
	id     string
	events []string
}

func newClientSecretSubject(t *testing.T) *clientSecretSubject {
	t.Helper()
	ctx := tenantContext(pgstore.DefaultTenant)
	s := &clientSecretSubject{now: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)}
	repo := pgstore.NewClientRepository(t)
	s.deps = AdminOAuth2ClientDeps{ClientRepo: repo, Emit: func(event spec.DomainEvent) { s.events = append(s.events, event.EventType()) }}
	secretClient(ctx, t, repo, s.now)
	issued, err := IssueClientSecret(ctx, s.deps, IssueClientSecretInput{ActorUserID: "admin", ClientID: "client", ExpiresInDays: 90, Now: s.now})
	if err != nil {
		t.Fatal(err)
	}
	s.id = issued.Credential.ID
	return s
}

func (s *clientSecretSubject) revoke() error {
	_, err := RevokeClientSecret(tenantContext(pgstore.DefaultTenant), s.deps, RevokeClientSecretInput{ActorUserID: "admin", ClientID: "client", CredentialID: s.id, Now: s.now})
	return err
}

func (s *clientSecretSubject) Seed(t *testing.T, state string) {
	t.Helper()
	switch state {
	case "Active":
	case "Expired":
		s.now = s.now.AddDate(0, 0, 90)
	case "Revoked":
		if err := s.revoke(); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
}

func (s *clientSecretSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	if cell.Outcome.Condition != "" {
		t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
	}
	s.events = nil
	refusal := ""
	switch cell.Operation {
	case "資格情報の個別の失効":
		if err := s.revoke(); errors.Is(err, ErrClientSecretCredentialNotActive) {
			refusal = "400 invalid_request"
		} else if err != nil {
			t.Fatal(err)
		}
	case "有効期間の経過":
		s.now = s.now.AddDate(0, 0, 90)
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	credentials, err := s.deps.ClientRepo.ListClientSecretCredentials(tenantContext(pgstore.DefaultTenant), "client")
	if err != nil {
		t.Fatal(err)
	}
	for _, credential := range credentials {
		if credential.ID != s.id {
			continue
		}
		state := "Expired"
		if credential.RevokedAt != nil {
			state = "Revoked"
		} else if credential.IsActiveAt(s.now) {
			state = "Active"
		}
		return testing_statematrix.Observation{State: state, Refusal: refusal, Events: s.events}
	}
	t.Fatal("発行したシークレットが残っていない")
	return testing_statematrix.Observation{}
}
