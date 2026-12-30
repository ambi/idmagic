package server_http_test

// 別テナントで発行した API アクセストークンを WS-Federation の管理 API へ提示した結果を観測する。
// トークンのテナントへの束縛は ApiTokens が持ち、WS-Federation の管理 API がそれを使うので、
// 二つのモジュールの結線として組み立て地点に置く。スコープの判定は WS-Federation のテストが確かめる。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const (
	wsfedScopeRPPath  = "/api/admin/v1/wsfed/relying-parties"
	wsfedScopeWtrealm = "urn:idmagic:scoped-rp"
)

func wsfedScopeRPBody() string {
	return `{"wtrealm":"` + wsfedScopeWtrealm + `","reply_urls":["https://scoped-rp.example/wsfed"],` +
		`"claim_policy":{"name_id":{"format":"urn:oasis:names:tc:SAML:2.0:nameid-format:persistent",` +
		`"source_attribute":"user_id"}}}`
}

// newWsFedScopeStack は API アクセストークンと WS-Federation の管理 API を配線したスタックを建て、
// テストのアプリのドメインのない Entra の連携を置く。
//
// sourceAnchor を一意かつ本人が編集できない属性にして、構成が属性スキーマの不備による 422 で
// 止まらないようにする。
func newWsFedScopeStack(t *testing.T) (*stack.Stack, string) {
	t.Helper()
	s := stack.New(t, stack.WithApiTokens(), stack.WithWsFederation(), stack.WithAuthorizationCodeFlow())
	if err := testing_put.UserAttributeSchema(context.Background(), s.UserAttributeSchemas, &userdomain.TenantUserAttributeSchema{
		TenantID: tenancydomain.DefaultTenantID,
		Attributes: []userdomain.UserAttributeDef{{
			Key: "object_guid", Type: idmdomain.AttributeTypeString, Unique: true, Visibility: idmdomain.AttrVisibilityAdminReadable,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	for i, id := range []string{stack.AdminUserID, stack.UserID} {
		user, err := s.Users.FindBySub(s.RealmContext(t, tenancydomain.DefaultRealm), id)
		if err != nil || user == nil {
			t.Fatalf("user %s: %v %v", id, user, err)
		}
		guid := []string{"6f9619ff-8b86-d011-b42d-00c04fc964ff", "7a9619ff-8b86-d011-b42d-00c04fc964ff"}[i]
		user.Attributes = map[string]userdomain.AttributeValue{
			"object_guid": {Type: idmdomain.AttributeTypeString, String: &guid},
		}
		mustSave(t, testing_put.User(context.Background(), s.Users, user))
	}
	response := adminPost(t, s, "/api/admin/v1/applications/microsoft-365", map[string]any{
		"entra_tenant_id": wsfedEntraTenant,
		"assignments":     []any{map[string]any{"subject_type": "user", "subject_id": stack.UserID}},
	})
	var application struct {
		ID string `json:"application_id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &application); response.Code != http.StatusCreated || err != nil || application.ID == "" {
		t.Fatalf("register Microsoft 365: status=%d body=%s error=%v", response.Code, response.Body.String(), err)
	}
	return s, application.ID
}

// wsfedAdminRequest は 1 本のトークンで WS-Federation の管理 API を 1 回叩く。
func wsfedAdminRequest(s *stack.Stack, method, path, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, stack.Issuer+"/realms/"+tenancydomain.DefaultRealm+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	s.Echo.ServeHTTP(recorder, request)
	return recorder
}

// storedWtrealms は保存先を読み直して、default テナントの RP の wtrealm を返す。
// 応答だけを見るテストは、拒否を書いてから保存する実装を見分けられない。
func storedWtrealms(t *testing.T, s *stack.Stack) []string {
	t.Helper()
	rps, err := s.WsFedRPs.ListAll(s.RealmContext(t, tenancydomain.DefaultRealm), s.TenantID(t, tenancydomain.DefaultRealm))
	if err != nil {
		t.Fatalf("list relying parties: %v", err)
	}
	out := make([]string, 0, len(rps))
	for _, rp := range rps {
		out = append(out, rp.Wtrealm)
	}
	return out
}

func assertWsFedInvalidToken(t *testing.T, recorder *httptest.ResponseRecorder, attempt string) {
	t.Helper()
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("%s: status=%d body=%s, want 401", attempt, recorder.Code, recorder.Body.String())
	}
	var problem struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("%s: problem body %s: %v", attempt, recorder.Body.String(), err)
	}
	if problem.Type != "urn:idmagic:error:invalid_token" {
		t.Fatalf("%s: problem type=%q, want invalid_token", attempt, problem.Type)
	}
	if got := recorder.Header().Get("WWW-Authenticate"); !strings.Contains(got, `Bearer error="invalid_token"`) {
		t.Fatalf("%s: WWW-Authenticate=%q, want invalid_token challenge", attempt, got)
	}
}

// 管理発行トークンの照合はリクエスト先テナントで jti を探し、見つからなければ RFC 7662 の非開示に
// 従って active: false を返す。403 AccessDeniedError にすると、「このトークン自体は有効だが、この
// テナントでは使えない」という事実を別テナントの提示者へ伝えてしまうので、拒否は 401 invalid_token になる。
// read と write の双方を 4 つの操作すべてへ提示する。スコープの判定より先にテナントで落ちることを
// 確かめるには、スコープ上は通るはずの組み合わせ（read の一覧、write の変更）が要る。
//
//spec:covers EX-WSFEDERATION-001-03: acme で発行した wsfed:read と wsfed:write のトークンを default の RP の一覧、登録、削除と Entra フェデレーションの構成へ提示した 8 通りすべてが 401 の InvalidAccessTokenError で拒否され、保存先の RP が増えも減りもしないこと。同じ削除が default 発行の wsfed:write なら通ることを対照にする。
func TestForeignTenantApiTokenCannotOperateWsFedTrustSettings(t *testing.T) {
	s, appID := newWsFedScopeStack(t)
	entraDomains := "/api/admin/v1/wsfed/entra-federations/" + appID + "/domains"
	read, _ := s.IssueApiToken(t, stack.OtherRealm, apitokendomain.ScopeWsFedRead)
	write, _ := s.IssueApiToken(t, stack.OtherRealm, apitokendomain.ScopeWsFedWrite)
	operations := []struct {
		name, method, path, body string
	}{
		{"RP の一覧", http.MethodGet, wsfedScopeRPPath, ""},
		{"RP の登録", http.MethodPost, wsfedScopeRPPath, wsfedScopeRPBody()},
		{"RP の削除", http.MethodDelete, wsfedScopeRPPath + "?wtrealm=" + stack.WsFedRealm, ""},
		{"Entra フェデレーションの構成", http.MethodPost, entraDomains, wsfedEntraContoso},
	}
	before := storedWtrealms(t, s)

	for _, token := range []struct{ scope, value string }{{"wsfed:read", read}, {"wsfed:write", write}} {
		for _, op := range operations {
			recorder := wsfedAdminRequest(s, op.method, op.path, token.value, op.body)
			assertWsFedInvalidToken(t, recorder, token.scope+" の "+op.name)
		}
	}
	if after := storedWtrealms(t, s); !slices.Equal(after, before) {
		t.Fatalf("拒否されたのに保存先が変わった: before=%v after=%v", before, after)
	}

	// 対照: 同じ削除でも default 発行の wsfed:write なら通る。これが無いと、削除を配線していない
	// スタックでも上の拒否はそのまま緑になる。
	sameRealmWrite, _ := s.IssueApiToken(t, tenancydomain.DefaultRealm, apitokendomain.ScopeWsFedWrite)
	if recorder := wsfedAdminRequest(s, http.MethodDelete, wsfedScopeRPPath+"?wtrealm="+stack.WsFedRealm, sameRealmWrite, ""); recorder.Code != http.StatusNoContent {
		t.Fatalf("対照の削除 status=%d body=%s", recorder.Code, recorder.Body.String())
	}
}

// 別テナントの wsfed:write は、構成済みのドメインの観測の取り込みにも解除にも届かず、観測記録と RP を変えない。
// 対照として、同じテナントの wsfed:write の取り込みは観測記録を変える。
//
//spec:covers REQ-WSFEDERATION-001: 別テナントのトークンによる観測文書の取り込みとドメインの解除を 401 で拒否し、観測記録と RP を変えないこと。
func TestForeignTenantApiTokenCannotChangeEntraFederationDomains(t *testing.T) {
	s, appID := newWsFedScopeStack(t)
	entraDomains := "/api/admin/v1/wsfed/entra-federations/" + appID + "/domains"
	read, _ := s.IssueApiToken(t, tenancydomain.DefaultRealm, apitokendomain.ScopeWsFedRead)
	write, _ := s.IssueApiToken(t, tenancydomain.DefaultRealm, apitokendomain.ScopeWsFedWrite)
	foreign, _ := s.IssueApiToken(t, stack.OtherRealm, apitokendomain.ScopeWsFedWrite)
	if rec := wsfedAdminRequest(s, http.MethodPost, entraDomains, write, wsfedEntraContoso); rec.Code != http.StatusCreated {
		t.Fatalf("configure: status=%d body=%s", rec.Code, rec.Body.String())
	}
	domain := entraDomains + "/contoso.com"
	status := func() string {
		t.Helper()
		rec := wsfedAdminRequest(s, http.MethodGet, domain, read, "")
		var detail struct {
			Verification struct {
				Status string `json:"status"`
			} `json:"verification"`
		}
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &detail) != nil {
			t.Fatalf("detail: status=%d body=%s", rec.Code, rec.Body.String())
		}
		return detail.Verification.Status
	}
	domains := func() int {
		t.Helper()
		rp, err := s.WsFedRPs.FindEntra(s.RealmContext(t, tenancydomain.DefaultRealm), tenancydomain.DefaultTenantID, appID)
		if err != nil || rp == nil || rp.EntraProfile == nil {
			t.Fatalf("Entra federation: rp=%+v err=%v", rp, err)
		}
		return len(rp.EntraProfile.Domains)
	}
	document, err := json.Marshal(map[string]any{
		"format": "idmagic.entra-federation-observation.v1", "entra_tenant_id": wsfedEntraTenant, "domain": "contoso.com",
		"authentication_type": "Federated", "retrieved_at": time.Now().UTC().Format(time.RFC3339Nano),
		"federation_configurations": []any{},
	})
	if err != nil {
		t.Fatal(err)
	}

	assertWsFedInvalidToken(t, wsfedAdminRequest(s, http.MethodPost, domain+"/observations", foreign, string(document)), "foreign wsfed:write observation")
	assertWsFedInvalidToken(t, wsfedAdminRequest(s, http.MethodDelete, domain, foreign, ""), "foreign wsfed:write removal")
	if got := status(); got != "unverified" {
		t.Fatalf("refused observation recorded %q", got)
	}
	if got := domains(); got != 1 {
		t.Fatalf("refused removal changed the RP: %d domains, want 1", got)
	}

	if rec := wsfedAdminRequest(s, http.MethodPost, domain+"/observations", write, string(document)); rec.Code != http.StatusOK {
		t.Fatalf("control observation: status=%d body=%s", rec.Code, rec.Body.String())
	}
	if got := status(); got != "mismatched" {
		t.Fatalf("control observation recorded %q, want mismatched for an absent configuration", got)
	}
}
