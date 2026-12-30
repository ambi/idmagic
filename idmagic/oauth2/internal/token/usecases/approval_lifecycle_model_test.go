package usecases

// 承認リクエストの状態遷移表から予測し、判断、交換、評価による使用、期限切れの結果と比べる。

import (
	"strings"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	approvaldomain "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/domain"
	approvalusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/usecases"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"

	"github.com/ambi/idmagic/idmagic/idmanagement"
)

//spec:covers REQ-OAUTH2-042: ApprovalRequestLifecycle の表のすべてのセルと乱数の操作列で、判断、交換、評価による使用の結果と状態が表の予測と一致すること。
func TestApprovalRequestLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../../testdata/ApprovalRequestLifecycle.statemachine.json", Seed: 11213, Labels: true,
		New: func(t *testing.T) testing_statematrix.Subject {
			t.Helper()
			return &approvalSubject{startFixture: newStartFixture(t)}
		},
	}.Check(t)
}

const (
	modelAuthReqID    = "model-auth-req-id"
	modelOperationKey = "model-operation"
)

type approvalSubject struct{ *startFixture }

// put は、承認リクエストをテストの準備として rec の内容で置き直す。
func (s *approvalSubject) put(t *testing.T, rec *approvaldomain.ApprovalRequest) {
	t.Helper()
	if err := s.store.DeleteAllForSub(evalTenantContext(), evalAlice); err != nil {
		t.Fatal(err)
	}
	if err := s.store.Create(evalTenantContext(), rec); err != nil {
		t.Fatal(err)
	}
}

func (s *approvalSubject) Seed(t *testing.T, state string) {
	t.Helper()
	rec := &approvaldomain.ApprovalRequest{
		ID: evalApproval, TenantID: evalTenant, ClientID: "agent-client", UserID: evalAlice, Scopes: []string{"openid"},
		State: spec.ApprovalRequestState(strings.ToLower(state)), AuthorizationDetails: []spec.AuthorizationDetail{approvedDetail()},
		RequestedAt: s.now.Add(-time.Minute), ExpiresAt: s.now.Add(time.Minute),
		AuthReqIDHash: approvaldomain.HashAuthReqID(modelAuthReqID), IntervalSeconds: 5,
	}
	if !rec.State.Valid() {
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
	s.put(t, rec)
}

// arrange は、起票した側、期限、ポーリングの時刻、使用権を、表の条件に合わせて置き直す。
func (s *approvalSubject) arrange(t *testing.T, cell testing_statematrix.Cell) {
	t.Helper()
	rec := s.stored(evalApproval)
	rec.LastPolledAt = nil
	rec.ExpiresAt = s.now.Add(time.Minute)
	server := cell.Operation == "評価による使用"
	switch cell.Outcome.Condition {
	case "", "期限内", "間隔を守った", "評価の起票で期限内。使用権を記録する":
	case "間隔より短い":
		rec.LastPolledAt = &s.now
	case "期限切れ", "期限切れ。400 expired_token を返す", "CIBA の起票か期限切れ":
		rec.ExpiresAt = s.now
	case "期限内で使用権が未使用か同じ鍵。許可する":
		rec.Use = nil
	case "別の鍵が使用権を持つ":
		rec.Use = &approvaldomain.ApprovalUse{KeyHash: approvaldomain.HashOperationKey(evalClient, "other-operation"), ClaimedAt: s.now}
	default:
		t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
	}
	if cell.Operation == "有効期間の経過" {
		rec.ExpiresAt = s.now
	}
	id, digest := evalServerID, approvaldomain.OperationStartDigest(modelBinding(), s.parametersDigest(t))
	if server {
		rec.Initiator, rec.ResourceServerID, rec.OperationDigest = approvaldomain.InitiatedByResourceServer, &id, &digest
		rec.AuthReqIDHash, rec.IntervalSeconds, rec.ClientID = "", 0, "generic-client"
	} else {
		rec.Initiator, rec.ResourceServerID, rec.OperationDigest = "", nil, nil
		rec.AuthReqIDHash, rec.IntervalSeconds, rec.ClientID = approvaldomain.HashAuthReqID(modelAuthReqID), 5, "agent-client"
	}
	s.put(t, rec)
}

const modelParameters = `{"amount":100}`

func modelBinding() approvaldomain.OperationBinding {
	in := evalRequest()
	return approvaldomain.OperationBinding{
		DetailType: oauthdomain.ApprovedOperationDetailType, Location: evalResource, Action: in.Relation, Identifier: in.ResourceID,
	}
}

func (*approvalSubject) parametersDigest(t *testing.T) string {
	t.Helper()
	digest, err := approvaldomain.CanonicalizeOperationParameters(modelParameters)
	if err != nil {
		t.Fatal(err)
	}
	return digest
}

func (s *approvalSubject) exchange(t *testing.T) error {
	t.Helper()
	idm := idmanagement.NewPostgresModule(pgstore.DB(t))
	_, err := approvalusecases.ExchangeApproval(evalTenantContext(), approvalusecases.ExchangeApprovalDeps{
		ClientRepo: pgstore.NewClientRepository(t), UserRepo: idm.UserRepo, AgentRepo: idm.AgentRepo,
		Store: s.store, TokenIssuer: &fakeTokenIssuer{},
	}, approvalusecases.ExchangeApprovalInput{ClientID: "agent-client", AuthReqID: modelAuthReqID}, s.now)
	return err
}

// use は、評価が起票した承認を識別子で参照する評価を一度行い、不許可の理由を返す。
func (s *approvalSubject) use(t *testing.T) string {
	t.Helper()
	in := approvedRequest(modelOperationKey, modelParameters)
	in.ApprovalRequestID = evalApproval
	decision := s.evaluate(startUserToken(), in)
	if decision.Permitted {
		return ""
	}
	if len(decision.Reasons) != 1 {
		t.Fatalf("不許可の理由 = %v", decision.Reasons)
	}
	return "200 decision=false " + decision.Reasons[0]
}

func (s *approvalSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	s.arrange(t, cell)
	refusal := ""
	switch cell.Operation {
	case "承認", "拒否":
		refusal = tokenRefusal(t, approvalusecases.DecideApproval(evalTenantContext(), s.store, nil, evalAlice, evalApproval, cell.Operation == "承認", s.now))
	case "トークンの交換":
		refusal = tokenRefusal(t, s.exchange(t))
		if cell.Outcome.Condition == "期限切れ。400 expired_token を返す" {
			// 遷移のセルが条件の中で述べる応答は、ここで確かめる。
			if refusal != "400 expired_token" {
				t.Fatalf("期限切れの交換の応答 = %q", refusal)
			}
			refusal = ""
		}
	case "有効期間の経過":
		if _, err := s.store.Expire(evalTenantContext(), approvaldomain.HashAuthReqID(modelAuthReqID), s.now); err != nil {
			t.Fatal(err)
		}
	case "評価による使用":
		refusal = s.use(t)
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	return testing_statematrix.Observation{State: testing_statematrix.StateName(s.stored(evalApproval).State), Refusal: refusal}
}
