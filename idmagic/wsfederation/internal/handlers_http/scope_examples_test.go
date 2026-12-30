package handlers_http_test

// docs/modules/ws-federation/features/relying-party.md の REQ-WSFEDERATION-001 が宣言する具体例を、
// 管理発行の API アクセストークンを提示して管理 API を叩いて観測する。
//
// スコープの判定関数だけを呼ぶテストは、判定が正しくても配線されていない実装を素通りさせる。
// ここでは WS-Federation の経路の登録を組み立て地点と同じ Echo の設定で載せ、スコープの判定を
// `support_http.Authenticator` の本物の実装に通し、拒否のたびに保存先を読み直して、拒否が防いだ
// 効果まで確かめる。トークンのテナントへの束縛は ApiTokens が持つので、別テナントのトークンの
// 拒否は組み立て地点のテストが確かめる。

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/http/testing_http"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"

	"github.com/labstack/echo/v5"
)

const (
	wsfedScopeRPPath    = "/api/admin/v1/wsfed/relying-parties"
	wsfedScopeEntraPath = entraDomainsAPI
	wsfedScopeWtrealm   = "urn:idmagic:scoped-rp"
	// wsfedScopeSeededRealm は、スコープのテストのサーバーが最初から持つ RP である。
	wsfedScopeSeededRealm = "urn:idmagic:scope-seeded-rp"
	wsfedScopeAdminID     = "7a1d6c52-3b0e-4f19-9a51-0d5e2b7c9a11"
)

func wsfedScopeRPBody() string {
	return `{"wtrealm":"` + wsfedScopeWtrealm + `","reply_urls":["https://scoped-rp.example/wsfed"],` +
		`"claim_policy":{"name_id":{"format":"urn:oasis:names:tc:SAML:2.0:nameid-format:persistent",` +
		`"source_attribute":"user_id"}}}`
}

func wsfedScopeEntraBody() string {
	return `{"domain":"contoso.com","source_anchor_attribute":"object_guid"}`
}

// wsfedScopeServer は、管理 API に API アクセストークンを提示するスコープのテストのサーバーである。
type wsfedScopeServer struct {
	e          *echo.Echo
	identities *testing_http.Identities
	rpRepo     wsfedports.WsFedRelyingPartyRepository
}

// newWsFedScopeServer は、管理者と利用者、RP を一つ、ドメインのない Entra の連携を持つサーバーを返す。
//
// sourceAnchor を一意かつ本人が編集できない属性にして、スコープの判定を通った構成が
// 属性スキーマの不備による 422 で止まらないようにする。
func newWsFedScopeServer(t *testing.T) *wsfedScopeServer {
	t.Helper()
	ctx := context.Background()
	identity := idmModule(t)
	if err := testing_put.UserAttributeSchema(ctx, identity.AttrSchemaRepo, &userdomain.TenantUserAttributeSchema{
		TenantID: tenancydomain.DefaultTenantID, Attributes: []userdomain.UserAttributeDef{protectedSourceAnchor()},
	}); err != nil {
		t.Fatal(err)
	}
	for i, user := range []struct{ id, username, role string }{{wsfedScopeAdminID, "admin", "admin"}, {rows.ID("user-1"), "user", "user"}} {
		guid := []string{"6f9619ff-8b86-d011-b42d-00c04fc964ff", "7a9619ff-8b86-d011-b42d-00c04fc964ff"}[i]
		seedUser(t, identity.UserRepo, &userdomain.User{
			ID: user.id, TenantID: tenancydomain.DefaultTenantID, PreferredUsername: user.username, Roles: []string{user.role},
			Lifecycle:  userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
			Attributes: map[string]userdomain.AttributeValue{"object_guid": {Type: idmdomain.AttributeTypeString, String: &guid}},
		})
	}
	module := wsfedStores(t)
	if err := module.RPRepo.Create(ctx, &wsfeddomain.WsFedRelyingParty{
		TenantID: tenancydomain.DefaultTenantID, CreatedAt: clock.Now(), UpdatedAt: clock.Now(),
		Wtrealm: wsfedScopeSeededRealm, ReplyURLs: []string{"https://rp.example/wsfed"},
		ClaimPolicy: claimdomain.ClaimMappingPolicy{NameID: claimdomain.NameIdConfiguration{
			Format: "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent", SourceAttribute: "user_id",
		}},
	}); err != nil {
		t.Fatal(err)
	}
	seedEntraRelyingParty(t)
	identities := testing_http.NewIdentities()
	return &wsfedScopeServer{
		e: newWsFedServer(t, wsfedServer{
			WsFederation: module, UserRepo: identity.UserRepo, AttrSchemaRepo: identity.AttrSchemaRepo,
			FederationSigner: devSigner(t), Identities: identities,
		}),
		identities: identities,
		rpRepo:     module.RPRepo,
	}
}

// issueApiToken は、管理者の API アクセストークンを scopes で発行する。
func (s *wsfedScopeServer) issueApiToken(scopes ...apitokendomain.Scope) string {
	return s.identities.IssueApiToken(wsfedScopeAdminID, apitokendomain.Scopes(scopes).Strings()...)
}

// entraDomains は保存先を読み直して、テストのアプリの Entra の連携のドメインの数を返す。
func (s *wsfedScopeServer) entraDomains(t *testing.T) int {
	t.Helper()
	rp, err := s.rpRepo.FindEntra(t.Context(), tenancydomain.DefaultTenantID, entraAppID)
	if err != nil {
		t.Fatal(err)
	}
	if rp == nil || rp.EntraProfile == nil {
		return 0
	}
	return len(rp.EntraProfile.Domains)
}

// wsfedAdminRequest は 1 本のトークンで WS-Federation の管理 API を 1 回叩く。
func wsfedAdminRequest(s *wsfedScopeServer, method, path, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, testIssuer+"/realms/"+tenancydomain.DefaultRealm+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	s.e.ServeHTTP(recorder, request)
	return recorder
}

// storedWtrealms は保存先を読み直して、default テナントの RP の wtrealm を返す。
// 応答だけを見るテストは、拒否を書いてから保存する実装を見分けられない。
func storedWtrealms(t *testing.T, s *wsfedScopeServer) []string {
	t.Helper()
	rps, err := s.rpRepo.ListAll(t.Context(), tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatalf("list relying parties: %v", err)
	}
	out := make([]string, 0, len(rps))
	for _, rp := range rps {
		out = append(out, rp.Wtrealm)
	}
	return out
}

// assertWsFedInsufficientScope は、変更の操作が wsfed:write を求める 403 で拒否されたことを確かめる。
func assertWsFedInsufficientScope(t *testing.T, recorder *httptest.ResponseRecorder) {
	t.Helper()
	const required = "wsfed:write"
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", recorder.Code, recorder.Body.String())
	}
	var problem struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("problem body %s: %v", recorder.Body.String(), err)
	}
	if problem.Type != "urn:idmagic:error:insufficient_scope" {
		t.Fatalf("problem type=%q, want insufficient_scope", problem.Type)
	}
	if got := recorder.Header().Get("WWW-Authenticate"); !strings.Contains(got, `scope="`+required+`"`) {
		t.Fatalf("WWW-Authenticate=%q, want the %q scope", got, required)
	}
}

// 「だけ」の観測には、通る側と通らない側の両方が要る。通る側だけを読むと、どのスコープでも
// 全部通す実装と区別できない。通らない側だけを読むと、何も通さない実装と区別できない。
// そこで read について参照が通り登録が通らないこと、write について RP の登録と削除、Entra の
// 構成が通り参照が通らないことを読む。通った変更はそのたびに保存先で読み直す。
//
//spec:covers EX-WSFEDERATION-001-01: wsfed:read は RP の一覧だけに届いて登録に届かず、wsfed:write は RP の登録と削除と Entra フェデレーションの構成に届いてそれぞれが保存先に反映され、一覧には届かないこと。
func TestWsFedAdminOperationsFollowTheGranularScopes(t *testing.T) {
	s := newWsFedScopeServer(t)
	read := s.issueApiToken(apitokendomain.ScopeWsFedRead)
	write := s.issueApiToken(apitokendomain.ScopeWsFedWrite)

	listed := wsfedAdminRequest(s, http.MethodGet, wsfedScopeRPPath, read, "")
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), wsfedScopeSeededRealm) {
		t.Fatalf("wsfed:read の一覧 status=%d body=%s, want 200 with the seeded RP", listed.Code, listed.Body.String())
	}
	if recorder := wsfedAdminRequest(s, http.MethodPost, wsfedScopeRPPath, read, wsfedScopeRPBody()); recorder.Code != http.StatusForbidden {
		t.Fatalf("wsfed:read の登録 status=%d body=%s, want 403", recorder.Code, recorder.Body.String())
	}

	if recorder := wsfedAdminRequest(s, http.MethodPost, wsfedScopeRPPath, write, wsfedScopeRPBody()); recorder.Code != http.StatusCreated {
		t.Fatalf("wsfed:write の登録 status=%d body=%s, want 201", recorder.Code, recorder.Body.String())
	}
	if stored := storedWtrealms(t, s); !slices.Contains(stored, wsfedScopeWtrealm) {
		t.Fatalf("登録が保存されていない: %v", stored)
	}
	if recorder := wsfedAdminRequest(s, http.MethodPost, wsfedScopeEntraPath, write, wsfedScopeEntraBody()); recorder.Code != http.StatusCreated {
		t.Fatalf("wsfed:write の Entra 構成 status=%d body=%s, want 201", recorder.Code, recorder.Body.String())
	}
	entra, err := s.rpRepo.FindEntra(t.Context(), tenancydomain.DefaultTenantID, entraAppID)
	if err != nil || entra == nil || entra.EntraProfile == nil || len(entra.EntraProfile.Domains) != 1 || entra.EntraProfile.Domains[0].Domain != "contoso.com" {
		t.Fatalf("Entra の構成が保存されていない: rp=%+v err=%v", entra, err)
	}
	// 参照を配らずに変更だけを配ることが、粒度の意味である。
	if recorder := wsfedAdminRequest(s, http.MethodGet, wsfedScopeRPPath, write, ""); recorder.Code != http.StatusForbidden {
		t.Fatalf("wsfed:write の一覧 status=%d body=%s, want 403", recorder.Code, recorder.Body.String())
	}
	deleted := wsfedAdminRequest(s, http.MethodDelete, wsfedScopeRPPath+"?wtrealm="+wsfedScopeWtrealm, write, "")
	if deleted.Code != http.StatusNoContent {
		t.Fatalf("wsfed:write の削除 status=%d body=%s, want 204", deleted.Code, deleted.Body.String())
	}
	if stored := storedWtrealms(t, s); slices.Contains(stored, wsfedScopeWtrealm) {
		t.Fatalf("削除したのに保存先へ残っている: %v", stored)
	}
}

// 具体例は拒否を AccessDeniedError と呼ぶ。契約の 403 は InsufficientScopeError と
// AccessDeniedError の双方を宣言していて、スコープ不足はそのうちの前者になるので、状態コードに
// 加えて型と WWW-Authenticate の要求スコープ名まで読む。変更操作の 3 つそれぞれについて、拒否が
// 保存先を変えていないことを読み直す。応答だけを見ると、403 を書いてから保存する実装を見分けられない。
//
//spec:covers EX-WSFEDERATION-001-02: wsfed:read だけのトークンによる RP の登録と削除と Entra フェデレーションの構成が、wsfed:write を求める 403 insufficient_scope で拒否され、保存先の RP が増えも減りもしないこと。同じ削除が wsfed:write なら通ることを対照にする。
func TestWsFedReadScopeCannotChangeTrustSettings(t *testing.T) {
	s := newWsFedScopeServer(t)
	read := s.issueApiToken(apitokendomain.ScopeWsFedRead)
	write := s.issueApiToken(apitokendomain.ScopeWsFedWrite)
	before := storedWtrealms(t, s)

	assertWsFedInsufficientScope(t, wsfedAdminRequest(s, http.MethodPost, wsfedScopeRPPath, read, wsfedScopeRPBody()))
	assertWsFedInsufficientScope(t, wsfedAdminRequest(s, http.MethodPost, wsfedScopeEntraPath, read, wsfedScopeEntraBody()))
	assertWsFedInsufficientScope(t, wsfedAdminRequest(s, http.MethodDelete, wsfedScopeRPPath+"?wtrealm="+wsfedScopeSeededRealm, read, ""))
	if after := storedWtrealms(t, s); !slices.Equal(after, before) {
		t.Fatalf("拒否されたのに保存先が変わった: before=%v after=%v", before, after)
	}

	// 対照: 同じ削除でも wsfed:write なら通る。これが無いと、削除を配線していないスタックでも
	// 上の拒否はそのまま緑になる。
	if recorder := wsfedAdminRequest(s, http.MethodDelete, wsfedScopeRPPath+"?wtrealm="+wsfedScopeSeededRealm, write, ""); recorder.Code != http.StatusNoContent {
		t.Fatalf("対照の削除 status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	if stored := storedWtrealms(t, s); slices.Contains(stored, wsfedScopeSeededRealm) {
		t.Fatalf("対照の削除が保存先に反映されていない: %v", stored)
	}
}
