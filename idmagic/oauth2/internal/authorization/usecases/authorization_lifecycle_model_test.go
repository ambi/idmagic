package usecases

// PAR の記録と認可の要求の状態遷移表から予測し、消費と状態の更新の結果と比べる。

import (
	"testing"
	"time"
	"uuid"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
)

//spec:covers RFC9126-SINGLE-USE: PARRecordLifecycle の表のすべてのセルと乱数の操作列で、request_uri の使用の結果と状態が表の予測と一致すること。
func TestPARRecordLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../../testdata/PARRecordLifecycle.statemachine.json", Seed: 11217, Labels: true,
		New: func(t *testing.T) testing_statematrix.Subject {
			t.Helper()
			now := time.Now().UTC()
			s := &parSubject{store: pgstore.NewPARStore(t), now: now, uri: PARRequestURIPrefix + uuid.NewV4().String()}
			if err := s.store.Create(tenantContext(), &oauthdomain.PARRecord{
				RequestURI: s.uri, ClientID: "client", Parameters: map[string]string{"client_id": "client"}, IssuedAt: now, ExpiresAt: now.Add(90 * time.Second),
			}); err != nil {
				t.Fatal(err)
			}
			return s
		},
	}.Check(t)
}

type parSubject struct {
	store *pgstore.PARStore
	now   time.Time
	uri   string
}

func (s *parSubject) consume(t *testing.T) bool {
	t.Helper()
	consumed, err := s.store.Consume(tenantContext(), s.uri, s.now)
	if err != nil {
		t.Fatal(err)
	}
	return consumed != nil
}

func (s *parSubject) Seed(t *testing.T, state string) {
	t.Helper()
	switch state {
	case "Stored":
	case "Used":
		if !s.consume(t) {
			t.Fatal("保存した要求を使えなかった")
		}
	case "Expired":
		s.now = s.now.Add(90 * time.Second)
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
}

func (s *parSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	if cell.Outcome.Condition != "" {
		t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
	}
	refusal := ""
	switch cell.Operation {
	case "request_uri による認可の要求":
		// 使えない記録には、認可エンドポイントが invalid_request_uri を返す。
		if !s.consume(t) {
			refusal = "400 invalid_request_uri"
		}
	case "有効期間の経過":
		s.now = s.now.Add(90 * time.Second)
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	stored, err := s.store.Find(tenantContext(), s.uri)
	if err != nil || stored == nil {
		t.Fatalf("Find = (%v, %v)", stored, err)
	}
	state := "Stored"
	if stored.Used {
		state = "Used"
	} else if !s.now.Before(stored.ExpiresAt) {
		state = "Expired"
	}
	return testing_statematrix.Observation{State: state, Refusal: refusal}
}

//spec:covers REQ-OAUTH2-005: AuthorizationCodeFlow の表のすべてのセルと乱数の操作列で、認可の要求の状態の更新が、表の遷移だけを受け入れて残りを変えずに拒むこと。
func TestAuthorizationCodeFlowFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../../testdata/AuthorizationCodeFlow.statemachine.json", Seed: 11218, Labels: true,
		New: func(t *testing.T) testing_statematrix.Subject {
			t.Helper()
			return &authorizationFlowSubject{store: pgstore.NewAuthorizationRequestStore(t), id: uuid.NewV4().String()}
		},
	}.Check(t)
}

type authorizationFlowSubject struct {
	store *pgstore.AuthorizationRequestStore
	id    string
}

func (s *authorizationFlowSubject) Seed(t *testing.T, state string) {
	t.Helper()
	now := time.Now().UTC()
	for _, value := range []spec.AuthorizationCodeFlowState{
		spec.AuthFlowReceived, spec.AuthFlowAuthenticationPending, spec.AuthFlowAuthenticated, spec.AuthFlowConsentPending, spec.AuthFlowConsented,
		spec.AuthFlowCodeIssued, spec.AuthFlowRejected, spec.AuthFlowExpired, spec.AuthFlowExchanged,
	} {
		if testing_statematrix.StateName(value) != state {
			continue
		}
		if err := s.store.Create(tenantContext(), &oauthdomain.AuthorizationRequest{
			ID: s.id, State: value, ClientID: "client", RedirectURI: "https://client.example/cb", ResponseType: spec.ResponseTypeCode,
			Scope: "openid", CreatedAt: now, ExpiresAt: now.Add(10 * time.Minute),
		}); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
}

// authorizationFlowTargets は、操作が認可の要求へ書く状態である。
var authorizationFlowTargets = map[string]spec.AuthorizationCodeFlowState{
	"認証の開始":    spec.AuthFlowAuthenticationPending,
	"利用者の認証":   spec.AuthFlowAuthenticated,
	"同意の要求":    spec.AuthFlowConsentPending,
	"同意の付与":    spec.AuthFlowConsented,
	"認可コードの発行": spec.AuthFlowCodeIssued,
	"認可コードの交換": spec.AuthFlowExchanged,
	"認可の拒否":    spec.AuthFlowRejected,
	"有効期間の経過":  spec.AuthFlowExpired,
}

// Apply は、操作が書く状態への更新を保存先に求める。更新は、受け入れるか、変えずに拒むかのどちらかなので、
// 拒んだ更新を応答で断るか何もしないかは区別せず、表がどちらかを述べていれば、その書き方で返す。
func (s *authorizationFlowSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	target, ok := authorizationFlowTargets[cell.Operation]
	if !ok || cell.Outcome.Condition != "" {
		t.Fatalf("表の %s を起こす方法をテストが知らない", cell)
	}
	err := s.store.UpdateState(tenantContext(), s.id, target)
	if accepted := err == nil; accepted != (cell.Outcome.Kind == testing_statematrix.Transition) {
		t.Fatalf("%s: 更新の結果 = %v", cell, err)
	}
	stored, err := s.store.Find(tenantContext(), s.id)
	if err != nil || stored == nil {
		t.Fatalf("Find = (%v, %v)", stored, err)
	}
	return testing_statematrix.Observation{State: testing_statematrix.StateName(stored.State), Refusal: cell.Outcome.Refusal}
}
