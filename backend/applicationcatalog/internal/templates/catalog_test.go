package templates_test

import (
	"errors"
	"maps"
	"net/url"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ambi/idmagic/backend/applicationcatalog/internal/templates"
	claimdomain "github.com/ambi/idmagic/backend/claimmapping/domain"
	samldomain "github.com/ambi/idmagic/backend/saml/domain"
)

// knownIDs は同梱の項目の ID である。管理コンソールが ID で専用の登録の画面を選ぶので、
// 項目の消失と改名をここで検出する。項目を足したときだけ追記する。
var knownIDs = []string{
	"atlassian-cloud",
	"aws-iam-identity-center",
	"github-enterprise-cloud-organization",
	"microsoft-entra-id",
}

//spec:covers REQ-APPLICATION-020: 同梱のカタログは既知の ID の項目を名前の順に持ち、Microsoft Entra ID だけが専用の登録を持つこと。
func TestBundledCatalogKeepsKnownItemsInNameOrder(t *testing.T) {
	items := templates.Bundled().Items()
	var ids, names []string
	for _, item := range items {
		ids = append(ids, item.ID)
		names = append(names, strings.ToLower(item.Name))
		if (item.Kind == templates.KindDedicatedRegistration) != (item.ID == "microsoft-entra-id") {
			t.Errorf("%s: kind = %s", item.ID, item.Kind)
		}
	}
	sortedIDs := slices.Sorted(slices.Values(ids))
	if !slices.Equal(sortedIDs, knownIDs) {
		t.Fatalf("ids = %v, want %v", sortedIDs, knownIDs)
	}
	if !slices.IsSorted(names) {
		t.Fatalf("items are not in name order: %v", names)
	}
}

// 同梱のすべてのテンプレートについて、入力の例から組み立てた SP の設定が Saml とクレームの開示の下限の
// 検査を通ることを確かめる。項目を足すとこのテストが自動で対象にする。
//
//spec:covers REQ-APPLICATION-021: 同梱のテンプレートが例の入力から Saml とクレームの開示の下限を通る設定を作ること。
func TestEveryBundledTemplateExpandsItsExamplesIntoAValidServiceProvider(t *testing.T) {
	for _, item := range templates.Bundled().Items() {
		if item.Kind != templates.KindTemplate {
			continue
		}
		t.Run(item.ID, func(t *testing.T) {
			inputs := map[string]string{}
			for _, input := range item.Inputs {
				inputs[input.Key] = input.Example
			}
			settings, err := item.Expand(inputs)
			if err != nil {
				t.Fatalf("expand examples: %v", err)
			}
			sp := samldomain.SamlServiceProvider{EntityID: settings.EntityID, ACSURLs: []string{settings.ACSURL}}
			if err := sp.Validate(); err != nil {
				t.Errorf("saml validate: %v", err)
			}
			if !samldomain.ValidSamlNameIDFormat(settings.NameIDFormat) {
				t.Errorf("name_id_format %q is not supported", settings.NameIDFormat)
			}
			if !claimdomain.IsAttributeReleasable(settings.NameIDSource, nil) {
				t.Errorf("name_id_source %q is not releasable without tenant attributes", settings.NameIDSource)
			}
			if err := claimdomain.ValidateClaimReleaseRules(settings.Rules, nil); err != nil {
				t.Errorf("rules: %v", err)
			}
		})
	}
}

//spec:covers REQ-APPLICATION-021: 組織の名前を雛形に埋め込み、前後の空白を除き、テンプレートの NameID と規則を返すこと。
func TestExpandFillsTheGitHubOrganizationIntoTheTemplate(t *testing.T) {
	item := bundledItem(t, "github-enterprise-cloud-organization")
	settings, err := item.Expand(map[string]string{"organization": "  Octo-Org "})
	if err != nil {
		t.Fatal(err)
	}
	if settings.EntityID != "https://github.com/orgs/Octo-Org" ||
		settings.ACSURL != "https://github.com/orgs/Octo-Org/saml/consume" ||
		settings.LaunchURL != "https://github.com/orgs/Octo-Org/sso" {
		t.Fatalf("urls = %+v", settings)
	}
	if settings.NameIDFormat != samldomain.SamlNameIDFormatPersistent || settings.NameIDSource != "user_id" {
		t.Fatalf("name id = %s %s", settings.NameIDFormat, settings.NameIDSource)
	}
	if len(settings.Rules) != 2 || settings.Rules[0].ClaimType != "full_name" || settings.Rules[1].ClaimType != "emails" {
		t.Fatalf("rules = %+v", settings.Rules)
	}
	settings.Rules[0].ClaimType = "changed"
	if item.SAML.Rules[0].ClaimType != "full_name" {
		t.Fatal("Expand must not share the template rules")
	}
}

//spec:covers REQ-APPLICATION-021: 欠落、宣言しない入力、形式に合わない入力と専用の登録を持つ項目を拒否すること。
func TestExpandRejectsInvalidInputs(t *testing.T) {
	github := bundledItem(t, "github-enterprise-cloud-organization")
	atlassian := bundledItem(t, "atlassian-cloud")
	validAtlassian := map[string]string{"entity_id": "https://sp.example.com/e", "acs_url": "https://sp.example.com/acs"}
	with := func(key, value string) map[string]string {
		inputs := maps.Clone(validAtlassian)
		inputs[key] = value
		return inputs
	}
	cases := []struct {
		name   string
		item   templates.Item
		inputs map[string]string
		want   error
	}{
		{"missing", github, map[string]string{}, templates.ErrInvalidInput},
		{"blank", github, map[string]string{"organization": "   "}, templates.ErrInvalidInput},
		{"undeclared", github, map[string]string{"organization": "octo", "extra": "x"}, templates.ErrInvalidInput},
		{"slash", github, map[string]string{"organization": "octo/evil"}, templates.ErrInvalidInput},
		{"dot", github, map[string]string{"organization": "evil.example"}, templates.ErrInvalidInput},
		{"leading hyphen", github, map[string]string{"organization": "-octo"}, templates.ErrInvalidInput},
		{"trailing hyphen", github, map[string]string{"organization": "octo-"}, templates.ErrInvalidInput},
		{"64 characters", github, map[string]string{"organization": strings.Repeat("a", 64)}, templates.ErrInvalidInput},
		{"http", atlassian, with("acs_url", "http://sp.example.com/acs"), templates.ErrInvalidInput},
		{"relative", atlassian, with("acs_url", "/acs"), templates.ErrInvalidInput},
		{"user info", atlassian, with("acs_url", "https://user@sp.example.com/acs"), templates.ErrInvalidInput},
		{"fragment", atlassian, with("acs_url", "https://sp.example.com/acs#x"), templates.ErrInvalidInput},
		{"too long", atlassian, with("entity_id", "https://sp.example.com/"+strings.Repeat("a", 2048)), templates.ErrInvalidInput},
		{"dedicated", bundledItem(t, "microsoft-entra-id"), map[string]string{}, templates.ErrNotTemplate},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := tc.item.Expand(tc.inputs); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
		})
	}
	if _, err := github.Expand(map[string]string{"organization": strings.Repeat("a", 63)}); err != nil {
		t.Fatalf("63 characters must be accepted: %v", err)
	}
	if _, err := atlassian.Expand(with("entity_id", "https://sp.example.com/"+strings.Repeat("a", 2048-len("https://sp.example.com/")))); err != nil {
		t.Fatalf("2,048 bytes must be accepted: %v", err)
	}
}

// FuzzExpandKeepsTheTemplateHostAndPath は、受け付けた名前が雛形のホストとパスの区切りを変えないことを確かめる。
func FuzzExpandKeepsTheTemplateHostAndPath(f *testing.F) {
	for _, seed := range []string{"octo", "a", "x-y-z", "../evil", "evil.example", "a/b", "a?b", "a#b", "a@b", "%2F", " a "} {
		f.Add(seed)
	}
	item := templates.Bundled()
	github, _ := item.Find("github-enterprise-cloud-organization")
	f.Fuzz(func(t *testing.T, organization string) {
		settings, err := github.Expand(map[string]string{"organization": organization})
		if err != nil {
			return
		}
		name := strings.TrimSpace(organization)
		for _, built := range []string{settings.EntityID, settings.ACSURL, settings.LaunchURL} {
			u, err := url.Parse(built)
			if err != nil || u.Host != "github.com" || u.RawQuery != "" || u.Fragment != "" {
				t.Fatalf("%q built %q", organization, built)
			}
			if !strings.HasPrefix(u.Path, "/orgs/"+name) || strings.Count(u.Path, "/") > 4 {
				t.Fatalf("%q built path %q", organization, u.Path)
			}
		}
	})
}

func TestLoadRejectsMalformedItems(t *testing.T) {
	valid := `{"id":"demo","kind":"template","name":"Demo","publisher":"Demo Inc.",
"description":{"ja":"説明","en":"Description"},"protocol":"saml",
"inputs":[{"key":"tenant","label":{"ja":"テナント","en":"Tenant"},"help":{"ja":"案内","en":"Help"},"format":"dns_label","example":"acme"}],
"saml":{"entity_id":"https://{tenant}.example.com","acs_url":"https://{tenant}.example.com/acs","name_id_format":"urn:oasis:names:tc:SAML:2.0:nameid-format:persistent","name_id_source":"user_id","sign_response":false,"rules":[]},
"verified_at":"2026-12-05","verification":"documentation","sources":["https://docs.example.com"]}`
	if _, err := templates.Load(fstest.MapFS{"demo.json": {Data: []byte(valid)}}); err != nil {
		t.Fatalf("valid item: %v", err)
	}
	cases := map[string]fstest.MapFS{
		"file name":           {"other.json": {Data: []byte(valid)}},
		"unknown field":       {"demo.json": {Data: []byte(strings.Replace(valid, `"kind"`, `"extra":1,"kind"`, 1))}},
		"id":                  {"Demo.json": {Data: []byte(strings.Replace(valid, `"id":"demo"`, `"id":"Demo"`, 1))}},
		"undeclared":          {"demo.json": {Data: []byte(strings.Replace(valid, `/acs"`, `/{other}"`, 1))}},
		"unused input":        {"demo.json": {Data: []byte(strings.ReplaceAll(valid, `{tenant}`, `acme`))}},
		"bad example":         {"demo.json": {Data: []byte(strings.Replace(valid, `"acme"`, `"a/b"`, 1))}},
		"missing description": {"demo.json": {Data: []byte(strings.Replace(valid, `"en":"Description"`, `"en":""`, 1))}},
		"verified_at":         {"demo.json": {Data: []byte(strings.Replace(valid, `2026-12-05`, `2026/12/05`, 1))}},
		"verification":        {"demo.json": {Data: []byte(strings.Replace(valid, `"documentation"`, `"guess"`, 1))}},
		"sources":             {"demo.json": {Data: []byte(strings.Replace(valid, `["https://docs.example.com"]`, `["http://docs.example.com"]`, 1))}},
		"kind":                {"demo.json": {Data: []byte(strings.Replace(valid, `"kind":"template"`, `"kind":"other"`, 1))}},
		"dedicated with saml": {"demo.json": {Data: []byte(strings.Replace(valid, `"kind":"template"`, `"kind":"dedicated_registration"`, 1))}},
	}
	for name, fsys := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := templates.Load(fsys); err == nil {
				t.Fatal("Load accepted a malformed item")
			}
		})
	}
}

func bundledItem(t *testing.T, id string) templates.Item {
	t.Helper()
	item, ok := templates.Bundled().Find(id)
	if !ok {
		t.Fatalf("template %s is not bundled", id)
	}
	return item
}
