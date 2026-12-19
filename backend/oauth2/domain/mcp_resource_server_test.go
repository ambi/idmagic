package domain

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/shared/spec"
)

func validMcpResourceServer() McpResourceServer {
	now := time.Now().UTC()
	return McpResourceServer{
		TenantID:  "tenant-1",
		ID:        "11111111-1111-1111-1111-111111111111",
		Resource:  "https://mcp.example.com/tools/github",
		Name:      "GitHub MCP Tools",
		Scopes:    []string{"docs.read", "docs.write"},
		State:     McpResourceServerActive,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

func TestMcpResourceServerValidate_valid(t *testing.T) {
	m := validMcpResourceServer()
	if err := m.Validate(); err != nil {
		t.Fatalf("expected valid McpResourceServer, got error: %v", err)
	}
}

func TestMcpResourceServerValidate_rejectsEmptyID(t *testing.T) {
	m := validMcpResourceServer()
	m.ID = ""
	if err := m.Validate(); err == nil {
		t.Fatal("expected error for empty resource_server_id")
	}
}

func TestMcpResourceServerValidate_rejectsNonURLResource(t *testing.T) {
	m := validMcpResourceServer()
	m.Resource = "not a url"
	if err := m.Validate(); err == nil {
		t.Fatal("expected error for invalid resource URI")
	}
}

func TestMcpResourceServerValidate_rejectsResourceWithFragment(t *testing.T) {
	m := validMcpResourceServer()
	m.Resource = "https://mcp.example.com/tools/github#section"
	if err := m.Validate(); err == nil {
		t.Fatal("expected error for resource URI containing a fragment (RFC 8707 §2)")
	}
}

//spec:covers REQ-OAUTH2-064: 登録のスコープは空でもよく、段階のスコープの名前は登録のスコープにできない。
func TestMcpResourceServerValidate_scopesMayBeEmptyButNotTiers(t *testing.T) {
	m := validMcpResourceServer()
	m.Scopes = nil
	m.AccessRules = nil
	m.ScopeHints = nil
	if err := m.Validate(); err != nil {
		t.Fatalf("empty scopes rejected: %v", err)
	}
	for _, tier := range spec.McpTierScopes {
		m.Scopes = []string{"files.read", tier}
		if err := m.Validate(); err == nil {
			t.Fatalf("tier scope %q accepted as a registered scope", tier)
		}
	}
}

//spec:covers REQ-OAUTH2-054, REQ-OAUTH2-124: 接続先は段階のスコープと登録のスコープと offline_access を許し、ほかを許さない。
func TestMcpResourceServerAllowsScope(t *testing.T) {
	m := validMcpResourceServer()
	m.Scopes = []string{"files.read"}
	for _, scope := range []string{"files.read", spec.ScopeMcpRead, spec.ScopeMcpWrite, spec.ScopeMcpDestructive, OfflineAccessScope} {
		if !m.AllowsScope(scope) {
			t.Errorf("AllowsScope(%q) = false", scope)
		}
	}
	if m.AllowsScope("files.write") || m.AllowsScope("openid") {
		t.Error("AllowsScope accepted an unregistered scope")
	}
}

//spec:covers REQ-OAUTH2-054, REQ-OAUTH2-124: scope を省いた要求のデフォルトは、三つの段階のスコープとクライアントが登録した資源のスコープである。
func TestMcpResourceServerDefaultScopesIncludeTiers(t *testing.T) {
	m := validMcpResourceServer()
	m.Scopes = []string{"files.read", "files.write"}
	client := OAuth2Client{Scope: "openid files.read offline_access", GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken}}
	got := m.DefaultScopesFor(client)
	want := []string{spec.ScopeMcpRead, spec.ScopeMcpWrite, spec.ScopeMcpDestructive, "files.read", OfflineAccessScope}
	if !slices.Equal(got, want) {
		t.Fatalf("DefaultScopesFor = %v, want %v", got, want)
	}
	unregistered := OAuth2Client{Scope: "openid"}
	if got := m.DefaultScopesFor(unregistered); !slices.Equal(got, spec.McpTierScopes) {
		t.Fatalf("DefaultScopesFor without registered scopes = %v, want the tiers", got)
	}
}

func TestMcpResourceServerValidate_rejectsUnknownState(t *testing.T) {
	m := validMcpResourceServer()
	m.State = "Bogus"
	if err := m.Validate(); err == nil {
		t.Fatal("expected error for unknown state")
	}
}

func TestMcpResourceServerState_Valid(t *testing.T) {
	if !McpResourceServerActive.Valid() {
		t.Error("Active should be valid")
	}
	if !McpResourceServerDisabled.Valid() {
		t.Error("Disabled should be valid")
	}
	if McpResourceServerState("Bogus").Valid() {
		t.Error("Bogus should not be valid")
	}
}

func TestMcpResourceServer_IsActive(t *testing.T) {
	m := validMcpResourceServer()
	if !m.IsActive() {
		t.Error("expected Active state to report IsActive() == true")
	}
	m.State = McpResourceServerDisabled
	if m.IsActive() {
		t.Error("expected Disabled state to report IsActive() == false")
	}
}

//spec:covers REQ-OAUTH2-117: 保存済みの規則の token_exchange_resources は読み込みで捨て、交換先にしない
func TestStoredRuleExchangeResourcesAreIgnored(t *testing.T) {
	var server McpResourceServer
	if err := json.Unmarshal([]byte(`{"access_rules":[{"resource_type":"document","relation":"viewer","scopes":["read"],"token_exchange_resources":["https://storage.example/mcp"]}]}`), &server); err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(server.AccessRules)
	if err != nil || strings.Contains(string(encoded), "token_exchange_resources") {
		t.Errorf("access rules kept the exchange target: %s %v", encoded, err)
	}
}

func TestMcpResourceServerValidateAccessRules(t *testing.T) {
	valid := ResourceAccessRule{ResourceType: "document", Relation: "viewer", Scopes: []string{"docs.read"}}
	many := make([]ResourceAccessRule, MaxResourceAccessRules+1)
	for i := range many {
		many[i] = ResourceAccessRule{ResourceType: "document", Relation: "r" + strconv.Itoa(i), Scopes: []string{"docs.read"}}
	}
	cases := []struct {
		name  string
		rules []ResourceAccessRule
		ok    bool
	}{
		{"正常", []ResourceAccessRule{valid}, true},
		{"64 文字の名前", []ResourceAccessRule{{ResourceType: strings.Repeat("a", 64), Relation: "viewer", Scopes: []string{"docs.read"}}}, true},
		{"65 文字の名前", []ResourceAccessRule{{ResourceType: strings.Repeat("a", 65), Relation: "viewer", Scopes: []string{"docs.read"}}}, false},
		{"大文字の型", []ResourceAccessRule{{ResourceType: "Document", Relation: "viewer", Scopes: []string{"docs.read"}}}, false},
		{"空の関係", []ResourceAccessRule{{ResourceType: "document", Scopes: []string{"docs.read"}}}, false},
		{"組の重複", []ResourceAccessRule{valid, valid}, false},
		{"空のスコープ", []ResourceAccessRule{{ResourceType: "document", Relation: "viewer"}}, false},
		{"登録にないスコープ", []ResourceAccessRule{{ResourceType: "document", Relation: "viewer", Scopes: []string{"other"}}}, false},
		{"上限の超過", many, false},
		{"上限ちょうど", many[:MaxResourceAccessRules], true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validMcpResourceServer()
			m.AccessRules = tc.rules
			if err := m.Validate(); (err == nil) != tc.ok {
				t.Fatalf("err=%v, want ok=%v", err, tc.ok)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-065: 承認の明細の省略を全許可と読まないこと
func TestHoldsApprovedOperationDetail(t *testing.T) {
	matching := spec.AuthorizationDetail{Type: ApprovedOperationDetailType, Locations: []string{"https://rs/"}, Actions: []string{"invoke"}, Identifier: "d1"}
	withoutIdentifier := matching
	withoutIdentifier.Identifier = ""
	withoutLocations := matching
	withoutLocations.Locations = nil
	withoutActions := matching
	withoutActions.Actions = nil
	otherType := matching
	otherType.Type = "other"
	cases := []struct {
		name    string
		detail  spec.AuthorizationDetail
		permits bool
	}{
		{"一致", matching, true},
		{"identifier の省略", withoutIdentifier, false},
		{"locations の省略", withoutLocations, false},
		{"actions の省略", withoutActions, false},
		{"別の種類", otherType, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := HoldsApprovedOperationDetail([]spec.AuthorizationDetail{tc.detail}, "https://rs/", "invoke", "d1"); got != tc.permits {
				t.Fatalf("got %v", got)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-054: scope を省いた要求のデフォルトは、段階のスコープの後にリソースとクライアントに共通するスコープをリソースの順に重複なく並べ、offline_access はクライアントの登録とリフレッシュのグラントだけで加える
func TestDefaultScopesForTakesTheSharedScopesAndOfflineAccessOfTheClient(t *testing.T) {
	refresh := []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken}
	codeOnly := []spec.GrantType{spec.GrantAuthorizationCode}
	for _, tc := range []struct {
		name           string
		resourceScopes []string
		clientScope    string
		grants         []spec.GrantType
		want           string
	}{
		{"共通部分とリフレッシュ", []string{"tools:call", "read", "admin"}, "openid read tools:call offline_access", refresh, "mcp.read mcp.write mcp.destructive tools:call read offline_access"},
		{"リフレッシュのグラントがない", []string{"read"}, "read offline_access", codeOnly, "mcp.read mcp.write mcp.destructive read"},
		{"offline_access を登録していない", []string{"read"}, "read", refresh, "mcp.read mcp.write mcp.destructive read"},
		{"リソースの offline_access はリフレッシュのグラントに従う", []string{"offline_access", "read"}, "read offline_access", codeOnly, "mcp.read mcp.write mcp.destructive read"},
		{"リソースのスコープの重複", []string{"read", "read"}, "read", codeOnly, "mcp.read mcp.write mcp.destructive read"},
		{"共通部分がなくても段階のスコープと offline_access を補う", []string{"admin"}, "read offline_access", refresh, "mcp.read mcp.write mcp.destructive offline_access"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := McpResourceServer{Scopes: tc.resourceScopes}
			got := strings.Join(server.DefaultScopesFor(OAuth2Client{Scope: tc.clientScope, GrantTypes: tc.grants}), " ")
			if got != tc.want {
				t.Fatalf("DefaultScopesFor = %q, want %q", got, tc.want)
			}
		})
	}
}
