package testing_contract

import (
	"sync"
	"testing"
	"time"

	authorizationdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/authorization/domain"
	authorizationports "github.com/ambi/idmagic/idmagic/oauth2/internal/authorization/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

type RequestFixture struct {
	Store   authorizationports.AuthorizationRequestStore
	Tenants Tenants
	Now     time.Time
}

// RunAuthorizationRequests は、認可リクエストのストアが認可エンドポイントとログインの完了に示す約束を検査する。
func RunAuthorizationRequests(t *testing.T, newFixture func(*testing.T) RequestFixture) {
	t.Helper()
	run(t, newFixture,
		promise[RequestFixture]{"往復", requestRoundTrip},
		promise[RequestFixture]{"発行したテナント", requestTenant},
		promise[RequestFixture]{"状態の遷移", requestTransitions},
		promise[RequestFixture]{"認証の結び付け", requestAttachAuthentication},
		promise[RequestFixture]{"応答の一度だけの取り出し", requestPendingResponse},
	)
}

func newRequest(t *testing.T, f RequestFixture) *authorizationdomain.AuthorizationRequest {
	t.Helper()
	return &authorizationdomain.AuthorizationRequest{
		ID: newUUID(t), TenantID: f.Tenants.Owner.ID, State: spec.AuthFlowReceived, ClientID: newUUID(t),
		RedirectURI: "https://client.example.test/cb", ResponseType: spec.ResponseTypeCode, Scope: "openid",
		CreatedAt: f.Now, ExpiresAt: f.Now.Add(10 * time.Minute),
	}
}

func saveRequest(t *testing.T, f RequestFixture, req *authorizationdomain.AuthorizationRequest) {
	t.Helper()
	if err := f.Store.Create(f.Tenants.In(f.Tenants.Owner), req); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

func findRequest(t *testing.T, f RequestFixture, id string) *authorizationdomain.AuthorizationRequest {
	t.Helper()
	got, err := f.Store.Find(f.Tenants.In(f.Tenants.Owner), id)
	if err != nil {
		t.Fatalf("Find: %v", err)
	}
	return got
}

// requestRoundTrip は、保存した要求のすべての項目を読み戻すことを確かめる。ログインの完了と同意は、読み出した要求の
// クライアント、リダイレクト URI、PKCE、nonce、prompt、max_age、acr_values、認可詳細、リソース、応答方式から
// 認可コードと応答を作る。
//
//spec:covers REQ-OAUTH2-005, REQ-OAUTH2-103: 認可リクエストがコードの発行と応答に使う項目をすべて保存して読み戻すこと。
func requestRoundTrip(t *testing.T, f RequestFixture) {
	t.Helper()
	if got := findRequest(t, f, newUUID(t)); got != nil {
		t.Fatalf("存在しない要求を返した: %+v", got)
	}
	state, nonce, prompt, maxAge, par := "state-contract", "nonce-contract", "login", 300, "urn:ietf:params:oauth:request_uri:contract"
	user, authTime, acr, acrValues, sid, resource := newUUID(t), f.Now.Unix(), "urn:idmagic:acr:mfa", "urn:idmagic:acr:mfa", newUUID(t), "https://mcp.example.test/"
	full := newRequest(t, f)
	full.State, full.RedirectURIOmitted = spec.AuthFlowAuthenticated, true
	full.StateParam, full.Nonce, full.Prompt, full.MaxAge, full.ParRequestURI = &state, &nonce, &prompt, &maxAge, &par
	full.CodeChallenge, full.CodeChallengeMethod = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM", spec.CodeChallengeMethodS256
	full.UserID, full.AuthTime, full.AMR, full.ACR, full.ACRValues, full.Sid = &user, &authTime, []string{"pwd", "otp"}, &acr, &acrValues, &sid
	full.AuthorizationDetails = []spec.AuthorizationDetail{{
		Type: "payment_initiation", Locations: []string{"https://rs.example.test"}, Actions: []string{"initiate"},
		Datatypes: []string{"account"}, Identifier: "payment-1", Privileges: []string{"admin"}, Fields: map[string]any{"currency": "JPY"},
	}}
	full.Resource, full.ResponseMode, full.PendingResponse = &resource, spec.ResponseModeFormPost, map[string]string{"code": "code-1"}
	testing_roundtrip.RequireFullyPopulated(t, *full)
	want := *full
	saveRequest(t, f, full)
	got := findRequest(t, f, full.ID)
	if got == nil {
		t.Fatal("保存した要求を読めない")
	}
	testing_roundtrip.AssertEqual(t, want, *got)
	testing_invariants.RequireRejected(t, want, func(r *authorizationdomain.AuthorizationRequest) error {
		return f.Store.Create(f.Tenants.In(f.Tenants.Owner), r)
	}, func() (*authorizationdomain.AuthorizationRequest, error) { return findRequest(t, f, want.ID), nil })
	recreated := want
	recreated.ExpiresAt = recreated.ExpiresAt.Add(time.Minute)
	testing_invariants.RequireCreateKeepsExisting(t, &recreated, func(r *authorizationdomain.AuthorizationRequest) error {
		return f.Store.Create(f.Tenants.In(f.Tenants.Owner), r)
	}, func() (*authorizationdomain.AuthorizationRequest, error) { return findRequest(t, f, want.ID), nil })
}

// requestTenant は、別のテナントから引いた要求を、呼び出し側が拒否できることを確かめる。認可エンドポイントは読み出した
// 要求のテナントが要求のテナントと異なれば使わないので、ストアは他テナントの要求を返さないか、発行したテナントを付けて返す。
//
//spec:covers REQ-OAUTH2-005: 別のテナントから引いた認可リクエストは、見つからないか、発行したテナントを持つこと。
func requestTenant(t *testing.T, f RequestFixture) {
	t.Helper()
	req := newRequest(t, f)
	saveRequest(t, f, req)
	got, err := f.Store.Find(f.Tenants.In(f.Tenants.Other), req.ID)
	if err != nil {
		t.Fatalf("別のテナントの Find: %v", err)
	}
	if got != nil && got.TenantID != f.Tenants.Owner.ID {
		t.Fatalf("別のテナントから引いた要求が要求のテナントを持つ: %+v", got)
	}
}

// requestTransitions は、状態機械が許す遷移だけを記録し、許さない遷移と存在しない要求をエラーにすることを確かめる。
//
//spec:covers REQ-OAUTH2-005: 認可リクエストの状態は状態機械が許す遷移だけで進み、許さない遷移は状態を変えずにエラーになること。
func requestTransitions(t *testing.T, f RequestFixture) {
	t.Helper()
	ctx := f.Tenants.In(f.Tenants.Owner)
	req := newRequest(t, f)
	saveRequest(t, f, req)
	if err := f.Store.UpdateState(ctx, req.ID, spec.AuthFlowAuthenticationPending); err != nil {
		t.Fatalf("UpdateState: %v", err)
	}
	if got := findRequest(t, f, req.ID); got == nil || got.State != spec.AuthFlowAuthenticationPending {
		t.Fatalf("遷移した要求 = %+v", got)
	}
	if err := f.Store.UpdateState(ctx, req.ID, spec.AuthFlowExchanged); err == nil {
		t.Fatal("許さない遷移が成功した")
	}
	if got := findRequest(t, f, req.ID); got == nil || got.State != spec.AuthFlowAuthenticationPending {
		t.Fatalf("許さない遷移の後の要求 = %+v、状態を変えないはず", got)
	}
	if err := f.Store.UpdateState(ctx, newUUID(t), spec.AuthFlowAuthenticationPending); err == nil {
		t.Fatal("存在しない要求の遷移が成功した")
	}
}

// requestAttachAuthentication は、ログインの完了が結び付けた利用者と認証を、ほかの項目を保ったまま読み戻すことを確かめる。
// 認可コードは、この認証の時刻、方式、sid を ID トークンとリフレッシュトークンへ引き継ぐ。
//
//spec:covers REQ-OAUTH2-005: 認可リクエストに結び付けた利用者、認証の時刻、方式、acr、sid を、ほかの項目を保ったまま読み戻すこと。
func requestAttachAuthentication(t *testing.T, f RequestFixture) {
	t.Helper()
	ctx := f.Tenants.In(f.Tenants.Owner)
	req := newRequest(t, f)
	saveRequest(t, f, req)
	want := *req
	user, sid := newUUID(t), newUUID(t)
	if err := f.Store.AttachAuthentication(ctx, req.ID, user, f.Now.Unix(), []string{"pwd"}, "urn:idmagic:acr:pwd", sid); err != nil {
		t.Fatalf("AttachAuthentication: %v", err)
	}
	authTime, acr := f.Now.Unix(), "urn:idmagic:acr:pwd"
	want.UserID, want.AuthTime, want.AMR, want.ACR, want.Sid = &user, &authTime, []string{"pwd"}, &acr, &sid
	got := findRequest(t, f, req.ID)
	if got == nil {
		t.Fatal("認証を結び付けた要求を読めない")
	}
	testing_roundtrip.AssertEqual(t, want, *got)
	if err := f.Store.AttachAuthentication(ctx, newUUID(t), user, f.Now.Unix(), nil, "", ""); err == nil {
		t.Fatal("存在しない要求への AttachAuthentication が成功した")
	}
}

// requestPendingResponse は、form_post の応答が並行の取り出しでも一度だけ渡ることを確かめる。応答は認可コードを含むので、
// 二度渡すとコードを二つの文書へ書き出す。
//
//spec:covers REQ-OAUTH2-103: 保存した form_post の応答は並行の取り出しでも一度だけ渡り、ほかの項目は変わらないこと。
func requestPendingResponse(t *testing.T, f RequestFixture) {
	t.Helper()
	ctx := f.Tenants.In(f.Tenants.Owner)
	if err := f.Store.SetPendingResponse(ctx, newUUID(t), map[string]string{"code": "c"}); err == nil {
		t.Fatal("存在しない要求への SetPendingResponse が成功した")
	}
	if taken, err := f.Store.TakePendingResponse(ctx, newUUID(t)); err != nil || taken != nil {
		t.Fatalf("存在しない要求の TakePendingResponse = (%v, %v)", taken, err)
	}
	req := newRequest(t, f)
	req.State = spec.AuthFlowAuthenticationPending
	saveRequest(t, f, req)
	if err := f.Store.SetPendingResponse(ctx, req.ID, map[string]string{"code": "c-1", "state": "s"}); err != nil {
		t.Fatalf("SetPendingResponse: %v", err)
	}
	if got := findRequest(t, f, req.ID); got == nil || got.State != spec.AuthFlowAuthenticationPending || got.PendingResponse["code"] != "c-1" {
		t.Fatalf("応答を保存した要求 = %+v", got)
	}
	var wg sync.WaitGroup
	results := make([]map[string]string, 4)
	errs := make([]error, len(results))
	for i := range results {
		wg.Go(func() { results[i], errs[i] = f.Store.TakePendingResponse(ctx, req.ID) })
	}
	wg.Wait()
	delivered := 0
	for i, taken := range results {
		if errs[i] != nil {
			t.Fatalf("TakePendingResponse: %v", errs[i])
		}
		if taken != nil {
			delivered++
			if taken["code"] != "c-1" || taken["state"] != "s" {
				t.Fatalf("取り出した応答 = %v", taken)
			}
		}
	}
	if delivered != 1 {
		t.Fatalf("応答を %d 回渡した、一度のはず", delivered)
	}
	if got := findRequest(t, f, req.ID); got == nil || got.PendingResponse != nil {
		t.Fatalf("取り出した後の要求 = %+v、応答を持たないはず", got)
	}
}
