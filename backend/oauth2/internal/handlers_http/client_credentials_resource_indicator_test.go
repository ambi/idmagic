package handlers_http_test

// RFC 8707 resource indicator を client_credentials グラントへ拡張する。
// M2M パターンでも 1 トークン = 1 McpResourceServer の audience 限定を fail-closed で
// 強制する。既存の他クライアント (resource 未指定) の挙動は無変更。

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
)

//spec:covers REQ-OAUTH2-134: 接続先ごとの期限が JWT と expires_in に反映される。
func TestClientCredentialsResourceTokenLifetime(t *testing.T) {
	f := newTokenServer(t)
	seedActiveAgent(t, f)
	credential := seedPrivateKeyJWTAgentClient(t, f)
	for _, tc := range []struct {
		resource   string
		configured int32
		want       int
	}{{"https://mcp.example.com/short", 60, 60}, {"https://mcp.example.com/default", 0, 600}, {"", 0, 600}} {
		if tc.resource != "" {
			f.mcpResourceServerRepo.Seed(&oauthdomain.McpResourceServer{DPoPRequired: new(false), ID: tc.resource, Resource: tc.resource, Name: tc.resource, State: oauthdomain.McpResourceServerActive, Scopes: []string{"openid"}, AccessTokenTTLSeconds: tc.configured})
		}
		form := agentClientCredentialsForm(t, credential)
		if tc.resource != "" {
			form.Set("resource", tc.resource)
		}
		req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		res := httptest.NewRecorder()
		f.e.ServeHTTP(res, req)
		if res.Code != http.StatusOK {
			t.Fatalf("resource=%s: status=%d body=%s", tc.resource, res.Code, res.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(res.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		payload, err := base64.RawURLEncoding.DecodeString(strings.Split(body["access_token"].(string), ".")[1])
		if err != nil {
			t.Fatal(err)
		}
		var claims struct {
			Iat int `json:"iat"`
			Exp int `json:"exp"`
		}
		if err := json.Unmarshal(payload, &claims); err != nil {
			t.Fatal(err)
		}
		if claims.Exp-claims.Iat != tc.want || body["expires_in"] != float64(tc.want) {
			t.Fatalf("resource=%s: exp-iat=%d expires_in=%v want=%d", tc.resource, claims.Exp-claims.Iat, body["expires_in"], tc.want)
		}
	}
}

//spec:covers RFC8707-ALL-PATHS: client_credentials の経路で、未登録の resource を invalid_target で拒否する。
func TestTokenClientCredentials_unregisteredResource_rejectedAsInvalidTarget(t *testing.T) {
	f := newTokenServer(t)
	form := url.Values{
		"client_id":     {"client-conf"},
		"client_secret": {"secret-conf"},
		"grant_type":    {"client_credentials"},
		"resource":      {"https://mcp.example.com/unknown"},
	}
	req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	f.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp["error"] != "invalid_target" {
		t.Fatalf("expected invalid_target, got %v", resp["error"])
	}
	assertNoAccessToken(t, rec)
}

func TestTokenClientCredentials_registeredResource_boundAudience(t *testing.T) {
	f := newTokenServer(t)
	seedActiveAgent(t, f)
	credential := seedPrivateKeyJWTAgentClient(t, f)
	f.mcpResourceServerRepo.Seed(&oauthdomain.McpResourceServer{
		DPoPRequired: new(false), ID: "rs-1",
		Resource: "https://mcp.example.com/tools",
		Name:     "Tools",
		Scopes:   []string{"openid", "profile"},
		State:    oauthdomain.McpResourceServerActive,
	})
	form := agentClientCredentialsForm(t, credential)
	form.Set("resource", "https://mcp.example.com/tools")
	req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	f.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	accessToken, _ := resp["access_token"].(string)
	if accessToken == "" {
		t.Fatal("expected access_token in response")
	}

	introForm := url.Values{
		"client_id":     {"client-conf"},
		"client_secret": {"secret-conf"},
		"token":         {accessToken},
	}
	introReq := httptest.NewRequest(http.MethodPost, "/realms/default/introspect", strings.NewReader(introForm.Encode()))
	introReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	introRec := httptest.NewRecorder()
	f.e.ServeHTTP(introRec, introReq)
	var introResp map[string]any
	_ = json.Unmarshal(introRec.Body.Bytes(), &introResp)
	if !audienceContains(introResp["aud"], "https://mcp.example.com/tools") {
		t.Fatalf("expected aud bound to resource, got %v", introResp["aud"])
	}
}

func audienceContains(aud any, want string) bool {
	switch v := aud.(type) {
	case string:
		return v == want
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == want {
				return true
			}
		}
	}
	return false
}

func TestTokenClientCredentials_noResource_unaffected(t *testing.T) {
	f := newTokenServer(t)
	form := url.Values{
		"client_id":     {"client-conf"},
		"client_secret": {"secret-conf"},
		"grant_type":    {"client_credentials"},
		"scope":         {"openid"},
	}
	req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	f.e.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	accessToken, _ := resp["access_token"].(string)
	if accessToken == "" {
		t.Fatal("expected access_token in response")
	}

	introForm := url.Values{
		"client_id":     {"client-conf"},
		"client_secret": {"secret-conf"},
		"token":         {accessToken},
	}
	introReq := httptest.NewRequest(http.MethodPost, "/realms/default/introspect", strings.NewReader(introForm.Encode()))
	introReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	introRec := httptest.NewRecorder()
	f.e.ServeHTTP(introRec, introReq)
	var introResp map[string]any
	_ = json.Unmarshal(introRec.Body.Bytes(), &introResp)
	if !audienceContains(introResp["aud"], "client-conf") {
		t.Fatalf("expected aud to remain client_id when resource unspecified, got %v", introResp["aud"])
	}
}

//spec:covers REQ-OAUTH2-124: Agent でも利用者でもないクライアントは割当を持てないので、接続先宛てのトークンを得られない。
func TestTokenClientCredentials_plainClientCannotTargetARegisteredResource(t *testing.T) {
	f := newTokenServer(t)
	for _, scopes := range [][]string{{"openid"}, {}} {
		f.mcpResourceServerRepo.Seed(&oauthdomain.McpResourceServer{
			DPoPRequired: new(false), ID: "rs-1", Resource: "https://mcp.example.com/tools", Name: "Tools",
			Scopes: scopes, State: oauthdomain.McpResourceServerActive,
		})
		form := url.Values{
			"client_id": {"client-conf"}, "client_secret": {"secret-conf"}, "grant_type": {"client_credentials"},
			"scope": scopes, "resource": {"https://mcp.example.com/tools"},
		}
		req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		rec := httptest.NewRecorder()
		f.e.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_scope") {
			t.Fatalf("scopes=%v status=%d body=%s", scopes, rec.Code, rec.Body.String())
		}
		assertNoAccessToken(t, rec)
	}
}
