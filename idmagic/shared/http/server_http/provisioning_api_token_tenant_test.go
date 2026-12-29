package server_http_test

// Provisioning の管理 API へ、別のテナントで発行した API アクセストークンを提示したときの拒否を
// 観測する。トークンのテナントへの束縛は ApiTokens の照合が持つので、両方を結んだ組み立て地点で
// 確かめる。スコープごとの通過と拒否は Provisioning のテストが確かめる。

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
)

func provisioningAPIRequest(t *testing.T, s *stack.Stack, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	return provisioningAPIRequestInRealm(t, s, "default", method, path, token, body)
}

func provisioningAPIRequestInRealm(t *testing.T, s *stack.Stack, realm, method, path, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, "https://idp.example/realms/"+realm+path, bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	s.Echo.ServeHTTP(recorder, req)
	return recorder
}

// テナントの一致しない API アクセストークンは、アプリケーションの接続、テナントの接続、
// プロビジョニングタスクの操作のどれでも 401 invalid_token で拒否する。管理発行トークンはリクエスト先テナントで
// 照合され、見つからなければ RFC 7662 の非開示に従って無効として扱う。403 にすると
// 「このトークン自体は有効だが、このテナントでは使えない」ことを提示者へ伝えてしまう。
// 参照と変更、接続とプロビジョニングタスクの組を並べ、一部の経路だけが配線された実装を見分ける。
//
//spec:covers EX-PROVISIONING-001-03: トークンのテナントとリクエスト先のテナントが一致しないとき、接続とプロビジョニングタスクの操作を 401 の InvalidAccessTokenError で拒否し、接続を作らない。
func TestForeignTenantProvisioningTokenIsRejectedAsInvalid(t *testing.T) {
	t.Parallel()
	s := stack.New(t, stack.WithApiTokens(), stack.WithProvisioning())
	const applicationID = "00000000-0000-4000-8000-000000000501"
	const applicationPath = "/api/admin/v1/applications/" + applicationID
	foreignRead, _ := s.IssueApiToken(t, stack.OtherRealm, apitokendomain.ScopeProvisioningRead)
	foreignWrite, _ := s.IssueApiToken(t, stack.OtherRealm, apitokendomain.ScopeProvisioningWrite)

	// テナントの接続一覧とプロビジョニングタスク一覧の参照は届かない。
	assertProvisioningInvalidToken(t, provisioningAPIRequest(t, s, http.MethodGet, "/api/admin/v1/provisioning/connections", foreignRead, ""))
	assertProvisioningInvalidToken(t, provisioningAPIRequest(t, s, http.MethodGet, applicationPath+"/provisioning/tasks", foreignRead, ""))

	// アプリケーションの接続の登録と全件再同期は届かず、接続は作られない。
	assertProvisioningInvalidToken(t, provisioningAPIRequest(t, s, http.MethodPost, applicationPath+"/provisioning", foreignWrite,
		`{"base_url":"https://downstream.example/scim/v2","credential":{"auth_method":"bearer_token","bearer_token":"secret"}}`))
	assertProvisioningInvalidToken(t, provisioningAPIRequest(t, s, http.MethodPost, applicationPath+"/provisioning/full-resync", foreignWrite, ""))
	connection, err := s.Provisioning.ConnectionRepo.Find(t.Context(), s.TenantID(t, "default"), applicationID)
	if err != nil || connection != nil {
		t.Fatalf("default tenant connection after foreign refusal = (%+v, %v), want none", connection, err)
	}

	// 対照: 同じテナントで発行したトークンなら接続一覧を参照できる。拒否したのがテナントの
	// 食い違いであって、スタックの配線そのものではないと示す。
	sameRealmRead, _ := s.IssueApiToken(t, "default", apitokendomain.ScopeProvisioningRead)
	if allowed := provisioningAPIRequest(t, s, http.MethodGet, "/api/admin/v1/provisioning/connections", sameRealmRead, ""); allowed.Code != http.StatusOK {
		t.Fatalf("前提が壊れている: 同一テナントの参照が status=%d body=%s", allowed.Code, allowed.Body.String())
	}
}

func assertProvisioningInvalidToken(t *testing.T, recorder *httptest.ResponseRecorder) {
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
