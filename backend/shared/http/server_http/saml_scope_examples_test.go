package server_http

// docs/modules/saml/features/service-provider.md の REQ-SAML-005 が宣言する具体例のうち、
// トークンのテナントへの束縛を、実際に発行した API アクセストークンで管理 API を叩いて観測する。
//
// 別のテナントのトークンを拒否するのは、ApiTokens がリクエスト先のテナントで記録を照合する
// からである。SAML の経路とその照合を結線した組み立てでしか観測できないので、組み立て地点に
// 置く。粒度スコープの割り当て（EX-SAML-005-01、005-02）は SAML のハンドラーテストが確かめる。
// スタックは api_token_standards_test.go の `apiTokenStack` を使う。トークンの発行と検証の
// 組み立ては製品と同じでなければ、入口を通したという事実そのものが根拠にならない。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apitokendomain "github.com/ambi/idmagic/backend/apitoken/domain"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

const (
	samlScopeSPPath     = "/api/admin/v1/saml/service-providers"
	samlScopeSPEntityID = "https://scoped-sp.example.com"
)

func samlScopeSPBody() string {
	return `{"entity_id":"` + samlScopeSPEntityID + `","acs_urls":["` + samlScopeSPEntityID + `/acs"],` +
		`"claim_policy":{"name_id":{"format":"urn:oasis:names:tc:SAML:2.0:nameid-format:persistent",` +
		`"source_attribute":"user_id"}}}`
}

// samlRequest は 1 本のトークンで SAML 管理 API を 1 回叩く。
func (s *apiTokenStack) samlRequest(method, token, body, query string) *httptest.ResponseRecorder {
	var reader *strings.Reader
	if body == "" {
		reader = strings.NewReader("")
	} else {
		reader = strings.NewReader(body)
	}
	request := httptest.NewRequest(method, apiTokenIssuer+"/realms/"+tenancydomain.DefaultRealm+samlScopeSPPath+query, reader)
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	return s.do(request)
}

// storedServiceProviders は保存先を読み直して entityID の一覧を返す。応答だけを見るテストは、
// 拒否を書いてから保存する実装を見分けられない。
func (s *apiTokenStack) storedServiceProviders(t *testing.T) []string {
	t.Helper()
	sps, err := s.samlSPs.ListAll(s.realmContext(t, tenancydomain.DefaultRealm), s.tenantID(t, tenancydomain.DefaultRealm))
	if err != nil {
		t.Fatalf("list service providers: %v", err)
	}
	out := make([]string, 0, len(sps))
	for _, sp := range sps {
		out = append(out, sp.EntityID)
	}
	return out
}

// samlScopeDeleteQuery は削除に要る entity_id クエリを返す。entityID は URI なので、
// path param ではなくクエリで渡す契約になっている。
func samlScopeDeleteQuery() string {
	return "?entity_id=" + samlScopeSPEntityID
}

// テナントの一致しない API アクセストークンは、参照・登録・削除のどれも 401 invalid_token で
// 拒否する。管理発行トークンの照合はリクエスト先テナントで jti を探し、見つからなければ
// RFC 7662 の非開示に従って active: false を返す。403 AccessDeniedError にすると、
// 「このトークン自体は有効だが、このテナントでは使えない」という事実を別テナントの提示者へ
// 伝えてしまう。参照と登録と削除の 3 通りで確かめないと、片方だけ配線された実装を見分けられない。
//
//spec:covers EX-SAML-005-03: トークンのテナントとリクエスト先のテナントが一致しないとき、操作を 401 の InvalidAccessTokenError で拒否する。
func TestForeignTenantApiTokenCannotOperateSamlServiceProviders(t *testing.T) {
	t.Parallel()
	stack := newApiTokenStack(t)
	read, _ := stack.issue(t, apiTokenOtherRealm, "", apitokendomain.ScopeSamlRead)
	write, _ := stack.issue(t, apiTokenOtherRealm, "", apitokendomain.ScopeSamlWrite)

	// 参照は届かない。
	assertInvalidToken(t, stack.samlRequest(http.MethodGet, read, "", ""))

	// 登録は届かず、何も保存されない。
	assertInvalidToken(t, stack.samlRequest(http.MethodPost, write, samlScopeSPBody(), ""))
	if stored := stack.storedServiceProviders(t); len(stored) != 0 {
		t.Fatalf("拒否されたのに登録されている: %v", stored)
	}

	// 削除も届かない。前提は default レルム発行のトークンで用意する。
	sameRealmWrite, _ := stack.issue(t, tenancydomain.DefaultRealm, "", apitokendomain.ScopeSamlWrite)
	if recorder := stack.samlRequest(http.MethodPost, sameRealmWrite, samlScopeSPBody(), ""); recorder.Code != http.StatusCreated {
		t.Fatalf("前提の登録 status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	assertInvalidToken(t, stack.samlRequest(http.MethodDelete, write, "", samlScopeDeleteQuery()))
	if stored := stack.storedServiceProviders(t); len(stored) != 1 || stored[0] != samlScopeSPEntityID {
		t.Fatalf("拒否されたのに削除されている: %v", stored)
	}
}

func assertInvalidToken(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("status=%d body=%s, want 401", recorder.Code, recorder.Body.String())
	}
	var problem struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("problem body %s: %v", recorder.Body.String(), err)
	}
	if problem.Type != "urn:idmagic:error:invalid_token" {
		t.Fatalf("problem type=%q, want invalid_token", problem.Type)
	}
	if got := recorder.Header().Get("WWW-Authenticate"); !strings.Contains(got, `Bearer error="invalid_token"`) {
		t.Fatalf("WWW-Authenticate=%q, want invalid_token challenge", got)
	}
}
