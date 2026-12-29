package handlers_http_test

// 統合テンプレートのカタログ（REQ-APPLICATION-020）とテンプレートからの作成（REQ-APPLICATION-021）を、
// 管理 API の入口で観測する。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/labstack/echo/v5"
)

type templateListView struct {
	Templates []struct {
		ID     string `json:"id"`
		Kind   string `json:"kind"`
		Name   string `json:"name"`
		Inputs []struct {
			Key    string `json:"key"`
			Format string `json:"format"`
		} `json:"inputs"`
		Saml *struct {
			EntityID string `json:"entity_id"`
			ACSURL   string `json:"acs_url"`
		} `json:"saml"`
		VerifiedAt   string   `json:"verified_at"`
		Verification string   `json:"verification"`
		Sources      []string `json:"sources"`
	} `json:"templates"`
}

//spec:covers REQ-APPLICATION-020: 管理者がカタログを一覧すると、Microsoft Entra ID を専用の登録の項目として含む同梱の項目が名前の順に、雛形、確認日、確認の方法、出典とともに返ること。
//verify:operation ListApplicationTemplates: 200 JSON は同梱の全項目を名前の順に返す。
func TestAdminListsTheIntegrationTemplateCatalog(t *testing.T) {
	e := newApplicationHandler(t)
	csrf, cookie := appCSRF(t, e)

	listed := adminJSON(t, e, http.MethodGet, "/api/admin/v1/application-templates", csrf, cookie, nil)
	if listed.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", listed.Code, listed.Body.String())
	}
	var view templateListView
	if err := json.Unmarshal(listed.Body.Bytes(), &view); err != nil {
		t.Fatalf("decode: %v; body=%s", err, listed.Body.String())
	}
	var names []string
	byID := map[string]int{}
	for i, item := range view.Templates {
		names = append(names, item.Name)
		byID[item.ID] = i
		if item.VerifiedAt == "" || item.Verification == "" || len(item.Sources) == 0 || item.Inputs == nil {
			t.Errorf("%s lacks verification, sources or inputs: %+v", item.ID, item)
		}
	}
	want := []string{"Atlassian Cloud", "AWS IAM Identity Center", "GitHub Enterprise Cloud", "Microsoft Entra ID"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("names=%v, want %v", names, want)
	}
	entra := view.Templates[byID["microsoft-entra-id"]]
	if entra.Kind != "dedicated_registration" || entra.Saml != nil || len(entra.Inputs) != 0 {
		t.Fatalf("Microsoft Entra ID must be a dedicated registration without a template: %+v", entra)
	}
	github := view.Templates[byID["github-enterprise-cloud-organization"]]
	if github.Kind != "template" || github.Saml == nil || github.Saml.ACSURL != "https://github.com/orgs/{organization}/saml/consume" ||
		len(github.Inputs) != 1 || github.Inputs[0].Key != "organization" || github.Inputs[0].Format != "dns_label" {
		t.Fatalf("github template = %+v", github)
	}

	request := httptest.NewRequest(http.MethodGet, "/realms/default/api/admin/v1/application-templates", http.NoBody)
	request.Header.Set("X-Demo-Sub", rows.ID("regular"))
	request.AddCookie(cookie)
	refused := httptest.NewRecorder()
	e.ServeHTTP(refused, request)
	assertApplicationProblem(t, refused, http.StatusForbidden, "access_denied")
}

//spec:covers REQ-APPLICATION-021: テンプレートから作ったアプリケーションが、手で同じ値を入れて作り同じ規則を保存したアプリケーションと同じ SAML の設定とクレームの開示を持ち、名前を省くとテンプレートの名前になり、ApplicationCreated を発行すること。
//verify:operation CreateApplicationFromTemplate: 201 JSON は作成したアプリケーションを返し、詳細の再読が雛形どおりの SAML の設定を返す。
func TestAdminCreatesASamlApplicationFromATemplate(t *testing.T) {
	e, events, _ := newApplicationHandlerRecordingEvents(t)
	csrf, cookie := appCSRF(t, e)

	created := adminJSON(t, e, http.MethodPost, "/api/admin/v1/applications/from-template", csrf, cookie, map[string]any{
		"template_id": "github-enterprise-cloud-organization",
		"name":        "   ",
		"inputs":      map[string]string{"organization": " octo-org "},
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("status=%d body=%s", created.Code, created.Body.String())
	}
	var body struct {
		Application struct {
			ID        string `json:"id"`
			Name      string `json:"name"`
			Kind      string `json:"kind"`
			LaunchURL string `json:"launch_url"`
		} `json:"application"`
	}
	if err := json.Unmarshal(created.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v; body=%s", err, created.Body.String())
	}
	if body.Application.Name != "GitHub Enterprise Cloud" || body.Application.Kind != "federated" ||
		body.Application.LaunchURL != "https://github.com/orgs/octo-org/sso" {
		t.Fatalf("application = %+v", body.Application)
	}
	if !events.contains("ApplicationCreated") {
		t.Fatalf("events=%v, want ApplicationCreated", events.types())
	}
	fromTemplate := readSamlConfig(t, e, csrf, cookie, body.Application.ID)

	// 同じ entityID は一つしか作れないので、テンプレートのアプリケーションを消してから手で作る。
	if deleted := adminJSON(t, e, http.MethodDelete, "/api/admin/v1/applications/"+body.Application.ID, csrf, cookie, nil); deleted.Code != http.StatusNoContent {
		t.Fatalf("delete status=%d body=%s", deleted.Code, deleted.Body.String())
	}
	manual := createApplication(t, e, csrf, cookie, map[string]any{
		"name": "GitHub Enterprise Cloud", "type": "saml",
		"entity_id":      "https://github.com/orgs/octo-org",
		"acs_urls":       []string{"https://github.com/orgs/octo-org/saml/consume"},
		"launch_url":     "https://github.com/orgs/octo-org/sso",
		"name_id_format": "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent",
		"name_id_source": "user_id",
	})
	saved := adminJSON(t, e, http.MethodPatch, "/api/admin/v1/applications/"+manual+"/saml", csrf, cookie, map[string]any{
		"rules": []map[string]any{
			{"claim_type": "full_name", "source": "user_attribute", "source_key": "name"},
			{"claim_type": "emails", "source": "user_attribute", "source_key": "email"},
		},
	})
	if saved.Code != http.StatusNoContent {
		t.Fatalf("save rules status=%d body=%s", saved.Code, saved.Body.String())
	}
	byHand := readSamlConfig(t, e, csrf, cookie, manual)
	if !reflect.DeepEqual(fromTemplate, byHand) {
		t.Fatalf("template saml = %v\nmanual saml = %v", fromTemplate, byHand)
	}
}

//spec:covers REQ-APPLICATION-021: 不明なテンプレート、専用の登録を持つ項目、入力の欠落、宣言しない入力、形式に合わない入力を 400 invalid_request で拒否し、SP も Application も作らないこと。
//verify:operation CreateApplicationFromTemplate: 400 Problem Details は invalid_request を返し、一覧は空のままである。
func TestCreateApplicationFromTemplateRefusesInvalidRequestsWithoutCreatingAnything(t *testing.T) {
	e := newApplicationHandler(t)
	csrf, cookie := appCSRF(t, e)

	cases := map[string]map[string]any{
		"unknown template": {"template_id": "unknown", "inputs": map[string]string{}},
		"dedicated":        {"template_id": "microsoft-entra-id", "inputs": map[string]string{}},
		"missing input":    {"template_id": "github-enterprise-cloud-organization", "inputs": map[string]string{}},
		"undeclared input": {"template_id": "github-enterprise-cloud-organization", "inputs": map[string]string{"organization": "octo", "entity_id": "https://evil.example"}},
		"host injection":   {"template_id": "github-enterprise-cloud-organization", "inputs": map[string]string{"organization": "evil.example/x"}},
		"http url":         {"template_id": "atlassian-cloud", "inputs": map[string]string{"entity_id": "http://sp.example.com/e", "acs_url": "https://sp.example.com/acs"}},
	}
	for name, request := range cases {
		t.Run(name, func(t *testing.T) {
			refused := adminJSON(t, e, http.MethodPost, "/api/admin/v1/applications/from-template", csrf, cookie, request)
			assertApplicationProblem(t, refused, http.StatusBadRequest, "invalid_request")
		})
	}
	listed := adminJSON(t, e, http.MethodGet, "/api/admin/v1/applications", csrf, cookie, nil)
	var list struct {
		Applications []any `json:"applications"`
	}
	if err := json.Unmarshal(listed.Body.Bytes(), &list); err != nil || len(list.Applications) != 0 {
		t.Fatalf("applications after refusals = %s (err=%v), want none", listed.Body.String(), err)
	}
	// 拒否した要求の entityID で SP が残っていれば、同じ組織の作成が 409 になる。
	created := adminJSON(t, e, http.MethodPost, "/api/admin/v1/applications/from-template", csrf, cookie, map[string]any{
		"template_id": "github-enterprise-cloud-organization", "inputs": map[string]string{"organization": "octo"},
	})
	if created.Code != http.StatusCreated {
		t.Fatalf("create after refusals status=%d body=%s", created.Code, created.Body.String())
	}
}

//spec:covers REQ-APPLICATION-021: 同じ entityID の SP がある組織の作成は、汎用の作成と同じ 409 protocol_already_registered で拒否されること。
//verify:operation CreateApplicationFromTemplate: 409 Problem Details は protocol_already_registered を返す。
func TestCreateApplicationFromTemplateRefusesADuplicateEntityID(t *testing.T) {
	e := newApplicationHandler(t)
	csrf, cookie := appCSRF(t, e)
	request := map[string]any{
		"template_id": "github-enterprise-cloud-organization", "inputs": map[string]string{"organization": "octo"},
	}
	if first := adminJSON(t, e, http.MethodPost, "/api/admin/v1/applications/from-template", csrf, cookie, request); first.Code != http.StatusCreated {
		t.Fatalf("first status=%d body=%s", first.Code, first.Body.String())
	}
	second := adminJSON(t, e, http.MethodPost, "/api/admin/v1/applications/from-template", csrf, cookie, request)
	assertApplicationProblem(t, second, http.StatusConflict, "protocol_already_registered")
}

// readSamlConfig は詳細の saml の項目を、比較できる値として読む。
func readSamlConfig(t *testing.T, e *echo.Echo, csrf string, cookie *http.Cookie, applicationID string) map[string]any {
	t.Helper()
	detail := adminJSON(t, e, http.MethodGet, "/api/admin/v1/applications/"+applicationID, csrf, cookie, nil)
	if detail.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", detail.Code, detail.Body.String())
	}
	var view struct {
		Saml map[string]any `json:"saml"`
	}
	if err := json.Unmarshal(detail.Body.Bytes(), &view); err != nil || view.Saml == nil {
		t.Fatalf("decode saml: %v; body=%s", err, detail.Body.String())
	}
	return view.Saml
}
