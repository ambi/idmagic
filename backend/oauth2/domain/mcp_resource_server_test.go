package domain

import (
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

//spec:covers REQ-OAUTH2-064: 登録のスコープは空でもよい。
func TestMcpResourceServerValidate_scopesMayBeEmpty(t *testing.T) {
	m := validMcpResourceServer()
	m.Scopes = nil
	m.ScopeHints = nil
	if err := m.Validate(); err != nil {
		t.Fatalf("empty scopes rejected: %v", err)
	}
}

//spec:covers REQ-OAUTH2-054, REQ-OAUTH2-124: 接続先は登録のスコープと offline_access を許し、ほかを許さない。
func TestMcpResourceServerAllowsScope(t *testing.T) {
	m := validMcpResourceServer()
	m.Scopes = []string{"files.read"}
	for _, scope := range []string{"files.read", OfflineAccessScope} {
		if !m.AllowsScope(scope) {
			t.Errorf("AllowsScope(%q) = false", scope)
		}
	}
	if m.AllowsScope("files.write") || m.AllowsScope("openid") {
		t.Error("AllowsScope accepted an unregistered scope")
	}
}

//spec:covers REQ-OAUTH2-054, REQ-OAUTH2-124: scope を省いた要求のデフォルトは、クライアントの登録によらず接続先のすべてのスコープである。
func TestMcpResourceServerDefaultScopesAreTheRegisteredScopes(t *testing.T) {
	m := validMcpResourceServer()
	m.Scopes = []string{"files.read", "files.write"}
	client := OAuth2Client{Scope: "openid files.read offline_access", GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken}}
	got := m.DefaultScopesFor(client)
	want := []string{"files.read", "files.write", OfflineAccessScope}
	if !slices.Equal(got, want) {
		t.Fatalf("DefaultScopesFor = %v, want %v", got, want)
	}
	unregistered := OAuth2Client{Scope: "openid"}
	if got := m.DefaultScopesFor(unregistered); !slices.Equal(got, m.Scopes) {
		t.Fatalf("DefaultScopesFor without registered scopes = %v, want the server scopes", got)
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

//spec:covers REQ-OAUTH2-054: scope を省いた要求のデフォルトは、リソースのスコープをクライアントの登録によらずリソースの順に重複なく並べ、offline_access はクライアントの登録とリフレッシュのグラントだけで加える
func TestDefaultScopesForTakesTheResourceScopesAndOfflineAccessOfTheClient(t *testing.T) {
	refresh := []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken}
	codeOnly := []spec.GrantType{spec.GrantAuthorizationCode}
	for _, tc := range []struct {
		name           string
		resourceScopes []string
		clientScope    string
		grants         []spec.GrantType
		want           string
	}{
		{"リソースのスコープとリフレッシュ", []string{"tools:call", "read", "admin"}, "openid read tools:call offline_access", refresh, "tools:call read admin offline_access"},
		{"リフレッシュのグラントがない", []string{"read"}, "read offline_access", codeOnly, "read"},
		{"offline_access を登録していない", []string{"read"}, "read", refresh, "read"},
		{"リソースの offline_access はリフレッシュのグラントに従う", []string{"offline_access", "read"}, "read offline_access", codeOnly, "read"},
		{"リソースのスコープの重複", []string{"read", "read"}, "read", codeOnly, "read"},
		{"クライアントの登録と重ならない", []string{"admin"}, "read offline_access", refresh, "admin offline_access"},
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

//spec:covers REQ-OAUTH2-143: 交換先は、クライアントを持つ登録だけが、https の宛先と 1 個以上 32 個以下の重複のないスコープで持てる
func TestMcpResourceServerValidatesTheExchangeSettings(t *testing.T) {
	scopes := make([]string, 33)
	for i := range scopes {
		scopes[i] = "scope" + strconv.Itoa(i)
	}
	valid := McpDownstream{Resource: "https://downstream.example/api", Scopes: []string{"files.read"}}
	for name, tc := range map[string]struct {
		clientID   string
		downstream *McpDownstream
		valid      bool
	}{
		"どちらもない":          {valid: true},
		"クライアントだけ":        {clientID: "gateway", valid: true},
		"両方":              {clientID: "gateway", downstream: &valid, valid: true},
		"上限のスコープ":         {clientID: "gateway", downstream: &McpDownstream{Resource: valid.Resource, Scopes: scopes[:32]}, valid: true},
		"クライアントのない交換先":    {downstream: &valid},
		"自身の resource":    {clientID: "gateway", downstream: &McpDownstream{Resource: validMcpResourceServer().Resource, Scopes: valid.Scopes}},
		"http":            {clientID: "gateway", downstream: &McpDownstream{Resource: "http://downstream.example", Scopes: valid.Scopes}},
		"フラグメント":          {clientID: "gateway", downstream: &McpDownstream{Resource: "https://downstream.example/#a", Scopes: valid.Scopes}},
		"ホストがない":          {clientID: "gateway", downstream: &McpDownstream{Resource: "https:///api", Scopes: valid.Scopes}},
		"スコープがない":         {clientID: "gateway", downstream: &McpDownstream{Resource: valid.Resource}},
		"スコープが多すぎる":       {clientID: "gateway", downstream: &McpDownstream{Resource: valid.Resource, Scopes: scopes}},
		"スコープの重複":         {clientID: "gateway", downstream: &McpDownstream{Resource: valid.Resource, Scopes: []string{"a", "a"}}},
		"空白を含むスコープ":       {clientID: "gateway", downstream: &McpDownstream{Resource: valid.Resource, Scopes: []string{"a b"}}},
		"offline_access":  {clientID: "gateway", downstream: &McpDownstream{Resource: valid.Resource, Scopes: []string{"offline_access"}}},
		"アカウント API のスコープ": {clientID: "gateway", downstream: &McpDownstream{Resource: valid.Resource, Scopes: []string{"account:read"}}},
	} {
		t.Run(name, func(t *testing.T) {
			m := validMcpResourceServer()
			m.ClientID, m.Downstream = tc.clientID, tc.downstream
			if err := m.Validate(); (err == nil) != tc.valid {
				t.Fatalf("Validate() = %v, want valid = %v", err, tc.valid)
			}
		})
	}
}
