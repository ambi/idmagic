package handlers_http_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
)

type oidcSettingsDetail struct {
	Application struct {
		Name      string `json:"name"`
		Status    string `json:"status"`
		LaunchURL string `json:"launch_url"`
	} `json:"application"`
	OIDC struct {
		RedirectURIs []string `json:"redirect_uris"`
		Scope        string   `json:"scope"`
		SubSource    string   `json:"sub_source_attribute"`
	} `json:"oidc"`
}

func patchOIDCSettings(t *testing.T, f *secretExampleFixture, applicationID, tag string, body any) *httptest.ResponseRecorder {
	t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPatch, defaultRealmPath("/api/admin/v1/applications/"+applicationID+"/oidc-settings"), bytes.NewReader(payload))
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Origin", "http://idp.test")
	request.Header.Set("X-Csrf-Token", f.csrf)
	request.Header.Set("X-Demo-Sub", rows.ID("admin"))
	if tag != "" {
		request.Header.Set("If-Match", tag)
	}
	request.AddCookie(f.cookie)
	response := httptest.NewRecorder()
	f.e.ServeHTTP(response, request)
	return response
}

func readOIDCSettings(t *testing.T, f *secretExampleFixture, applicationID string) (oidcSettingsDetail, string) {
	t.Helper()
	response := adminJSON(t, f.e, http.MethodGet, "/api/admin/v1/applications/"+applicationID, f.csrf, f.cookie, nil)
	var detail oidcSettingsDetail
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &detail) != nil {
		t.Fatalf("detail status=%d body=%s", response.Code, response.Body.String())
	}
	return detail, response.Header().Get("ETag")
}

//spec:covers REQ-APPLICATION-024: 基本情報、クライアントの設定、クレームを一つの要求で保存し、更新後の詳細と次の編集に使えるタグを返し、変更ごとのイベントを発行する。
//verify:operation UpdateOidcApplicationSettings: 200 の詳細と ETag は再読した詳細と一致する。
func TestOIDCSettingsSaveBothOwners(t *testing.T) {
	f := newSecretExampleFixture(t)
	id, _ := f.createApplication(t)
	_, tag := readOIDCSettings(t, f, id)
	before := len(*f.events)

	response := patchOIDCSettings(t, f, id, tag, map[string]any{
		"application": map[string]any{"name": "Billing 2", "launch_url": "https://billing.example/start"},
		"oidc":        map[string]any{"redirect_uris": []string{"https://new.example/callback"}, "scope": "openid email", "sub_source_attribute": "user_id"},
	})
	if response.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
	}
	detail, current := readOIDCSettings(t, f, id)
	if detail.Application.Name != "Billing 2" || detail.Application.LaunchURL != "https://billing.example/start" ||
		!slices.Equal(detail.OIDC.RedirectURIs, []string{"https://new.example/callback"}) || detail.OIDC.Scope != "openid email" {
		t.Fatalf("saved detail=%+v", detail)
	}
	if current == tag || response.Header().Get("ETag") != current {
		t.Fatalf("response tag=%q, current=%q, previous=%q", response.Header().Get("ETag"), current, tag)
	}
	var types []string
	for _, event := range (*f.events)[before:] {
		types = append(types, event.EventType())
	}
	want := []string{"ApplicationUpdated", "AdminOAuth2ClientUpdated", "ApplicationClaimMappingUpdated", "ApplicationUpdated"}
	if !slices.Equal(types, want) {
		t.Fatalf("events=%v, want %v", types, want)
	}

	// 応答のタグで続けて片方だけを変えられる。
	if next := patchOIDCSettings(t, f, id, current, map[string]any{"application": map[string]any{"status": "disabled"}}); next.Code != http.StatusOK {
		t.Fatalf("second edit status=%d body=%s", next.Code, next.Body.String())
	}
	detail, _ = readOIDCSettings(t, f, id)
	if detail.Application.Status != "disabled" || detail.OIDC.Scope != "openid email" {
		t.Fatalf("partial edit=%+v", detail)
	}
}

//spec:covers REQ-APPLICATION-024: どちらかの検証が失敗した更新は、原因の項目を示し、両方の保存済みの値とイベントを変えない。
//verify:operation UpdateOidcApplicationSettings: 検証の拒否は fields を持つ 400 の Problem Details になり、詳細は変わらない。
func TestOIDCSettingsRefusalKeepsBothOwners(t *testing.T) {
	for _, tc := range []struct {
		name        string
		application map[string]any
		oidc        map[string]any
		fields      []string
	}{
		{"redirect URI with a fragment", map[string]any{"name": "Changed"}, map[string]any{"redirect_uris": []string{"https://a.example/#x"}}, []string{"oidc.redirect_uris"}},
		{"no redirect URI", map[string]any{"name": "Changed"}, map[string]any{"redirect_uris": []string{}}, []string{"oidc.redirect_uris"}},
		{"unknown grant type", map[string]any{"name": "Changed"}, map[string]any{"grant_types": []string{"nope"}}, []string{"oidc.grant_types"}},
		{"unregistered connection", map[string]any{"name": "Changed"}, map[string]any{"mcp_entitlement_resource_ids": []string{"missing"}}, []string{"oidc.mcp_entitlement_resource_ids"}},
		{"undefined claim source", map[string]any{"name": "Changed"}, map[string]any{"rules": []any{map[string]any{"claim_type": "x", "source": "user_attribute", "source_key": "missing"}}}, []string{"oidc.rules"}},
		{"blank name", map[string]any{"name": " "}, map[string]any{"scope": "openid email"}, []string{"application.name"}},
		{"unknown status", map[string]any{"status": "nope"}, map[string]any{"scope": "openid email"}, []string{"application.status"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSecretExampleFixture(t)
			id, _ := f.createApplication(t)
			_, tag := readOIDCSettings(t, f, id)
			events := len(*f.events)
			response := patchOIDCSettings(t, f, id, tag, map[string]any{"application": tc.application, "oidc": tc.oidc})
			assertApplicationProblem(t, response, http.StatusBadRequest, "invalid_request")
			var problem struct {
				Fields []string `json:"fields"`
			}
			if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil || !slices.Equal(problem.Fields, tc.fields) {
				t.Fatalf("fields=%v err=%v, want %v; body=%s", problem.Fields, err, tc.fields, response.Body.String())
			}
			if _, after := readOIDCSettings(t, f, id); after != tag {
				t.Fatal("a refused edit changed the stored settings")
			}
			if len(*f.events) != events {
				t.Fatalf("a refused edit emitted events: %v", f.eventTypes())
			}
		})
	}
}

//spec:covers REQ-APPLICATION-024: 基本情報と OIDC 設定のどちらがほかの編集で変わっていても 412 で拒否し、ほかの編集の結果だけを残す。
//verify:operation UpdateOidcApplicationSettings: 古い If-Match は 412 の Problem Details になり、詳細は変わらない。
func TestOIDCSettingsRefuseStaleEdit(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		other      map[string]any
	}{
		{"application changed", "", map[string]any{"name": "Other"}},
		{"client changed", "/oidc", map[string]any{"scope": "openid"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newSecretExampleFixture(t)
			id, _ := f.createApplication(t)
			_, stale := readOIDCSettings(t, f, id)
			if other := adminJSON(t, f.e, http.MethodPatch, "/api/admin/v1/applications/"+id+tc.path, f.csrf, f.cookie, tc.other); other.Code >= 300 {
				t.Fatalf("other edit status=%d body=%s", other.Code, other.Body.String())
			}
			_, current := readOIDCSettings(t, f, id)
			events := len(*f.events)
			response := patchOIDCSettings(t, f, id, stale, map[string]any{
				"application": map[string]any{"name": "Mine"}, "oidc": map[string]any{"redirect_uris": []string{"https://mine.example/callback"}},
			})
			assertApplicationProblem(t, response, http.StatusPreconditionFailed, "precondition_failed")
			if _, after := readOIDCSettings(t, f, id); after != current || len(*f.events) != events {
				t.Fatalf("a stale edit changed state or emitted events: %v", f.eventTypes())
			}
		})
	}
}

//spec:covers REQ-APPLICATION-024: 同じ表現から始めた並行の編集は一つだけが成立し、保存された基本情報と OIDC 設定は同じ編集のものになる。
func TestOIDCSettingsConcurrentEditsDoNotMix(t *testing.T) {
	f := newSecretExampleFixture(t)
	id, _ := f.createApplication(t)
	_, tag := readOIDCSettings(t, f, id)
	names := []string{"alpha", "beta", "gamma", "delta"}
	codes := make(chan int, len(names))
	for _, name := range names {
		go func() {
			codes <- patchOIDCSettings(t, f, id, tag, map[string]any{
				"application": map[string]any{"name": name},
				"oidc":        map[string]any{"redirect_uris": []string{"https://" + name + ".example/callback"}},
			}).Code
		}()
	}
	won := 0
	for range names {
		switch code := <-codes; code {
		case http.StatusOK:
			won++
		case http.StatusPreconditionFailed:
		default:
			t.Errorf("status=%d", code)
		}
	}
	detail, _ := readOIDCSettings(t, f, id)
	if won != 1 || !slices.Equal(detail.OIDC.RedirectURIs, []string{"https://" + detail.Application.Name + ".example/callback"}) {
		t.Fatalf("won=%d detail=%+v", won, detail)
	}
}

//spec:covers REQ-APPLICATION-024: OIDC のクライアントを持たないアプリケーションと、存在しないアプリケーションを拒否する。
//verify:operation UpdateOidcApplicationSettings: Web リンクは 400、存在しない ID は 404 の Problem Details になる。
func TestOIDCSettingsRequireAnOIDCApplication(t *testing.T) {
	f := newSecretExampleFixture(t)
	created := adminJSON(t, f.e, http.MethodPost, "/api/admin/v1/applications", f.csrf, f.cookie, map[string]any{
		"name": "Link", "type": "weblink", "launch_url": "https://link.example/",
	})
	var body struct {
		Application struct {
			ID string `json:"id"`
		} `json:"application"`
	}
	if created.Code != http.StatusCreated || json.Unmarshal(created.Body.Bytes(), &body) != nil {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	edit := map[string]any{"application": map[string]any{"name": "Changed"}}
	assertApplicationProblem(t, patchOIDCSettings(t, f, body.Application.ID, "", edit), http.StatusBadRequest, "invalid_request")
	if detail, _ := readOIDCSettings(t, f, body.Application.ID); detail.Application.Name != "Link" {
		t.Fatalf("name=%q", detail.Application.Name)
	}
	assertApplicationProblem(t, patchOIDCSettings(t, f, "00000000-0000-4000-8000-000000000000", "", edit), http.StatusNotFound, "application_not_found")
}
