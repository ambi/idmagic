package main

import (
	"bytes"
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	pathpkg "path"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/apitoken"
	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	authentication "github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/cmd/internal/bootstrap"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	passwordsArgon2id "github.com/ambi/idmagic/idmagic/shared/security/passwords_argon2id"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	"github.com/ambi/idmagic/idmagic/shared/testing_invalidinput"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
)

// 外部入力だけが原因の 500 は不具合である。担保するルールは docs/development/trust-boundaries.md の「外部入力の扱い」。
//
// サーバーは Run と同じ newAPIServer で組み立てるので、経路や保存先の配線は本番と一致する。
// 対象は登録済みの全経路なので、経路を足せば自動で対象になる。本文、クエリの項目は、公開契約の
// OpenAPI の宣言から組み立てる。経路と OpenAPI の一致は TestAssembledRoutesMatchGeneratedOpenAPI が保つ。
// 本文は、宣言に沿った値を一つずつ壊して、手前の検証を通った先まで届かせる。

// productFrame は、記録に残ったスタックのうち製品のコードの位置である。
var productFrame = regexp.MustCompile(`idmagic/idmagic/[\w/]+\.go:\d+`)

// logCause は、失敗の原因をまとめる単位にする、記録のエラーである。
var logCause = regexp.MustCompile(`"(error|panic)":"(\\.|[^"\\])*"`)

// lockedBuffer は、サーバーの記録を失敗の報告に使うために溜める。
type lockedBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

// lines は、一つの要求の記録だけを返す。並行するほかの要求の記録を、原因と取り違えない。
func (b *lockedBuffer) lines(requestID string) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out strings.Builder
	for line := range strings.Lines(b.buffer.String()) {
		if strings.Contains(line, requestID) {
			out.WriteString(line)
		}
	}
	return out.String()
}

const (
	sweepIssuer       = "http://idp.test"
	sweepAdminID      = testing_invalidinput.SampleID
	sweepClientID     = "00000000-0000-4000-8000-000000000201"
	sweepClientSecret = "sweep-client-secret-0123456789"
	sweepVerifier     = "sweep-code-verifier-0123456789-0123456789-0123"
)

// sweepTarget は、本番の組み立てで建てたサーバーと、認証を通るための資格情報である。
type sweepTarget struct {
	echo *echo.Echo
	log  *lockedBuffer
	db   *pgxpool.Pool
	// session は、経路が求める認証を済ませた要求のヘッダーを返す。
	session func(t *testing.T, path string) http.Header
	// connector は、登録済みの Connector の ID と、要求ごとに作る JWT である。JWT は一度しか使えない。
	connectorID string
	connector   func() string
	restore     func(*testing.T)
	apiToken    string
	created     int
}

// request は、管理者のセッション、CSRF、Origin をそろえた要求を組み立てる。SCIM と観測の取り込みは API トークン、
// Connector の API は Connector の JWT で認証する。
func (s sweepTarget) request(method, path string, p testing_invalidinput.Probe, session http.Header, key int) *http.Request {
	req := httptest.NewRequest(method, "/", strings.NewReader(p.Body))
	// httptest.NewRequest は不正なパスで panic するので、URL は組み立て直す。
	req.URL = &url.URL{Path: path, RawQuery: p.Query}
	if p.ContentType != "" {
		req.Header.Set("Content-Type", p.ContentType)
	}
	// 同じキーで本文を変えると、冪等の受付がハンドラーの手前で拒否する。
	req.Header.Set("Idempotency-Key", fmt.Sprintf(`"sweep-%d"`, key))
	switch {
	case p.Header != nil:
		maps.Copy(req.Header, p.Header)
	case strings.Contains(path, "/scim/"), strings.HasSuffix(path, "/agent-observations/import"):
		req.Header.Set("Authorization", "Bearer "+s.apiToken)
	case strings.Contains(path, "/directory-connector/v1/"):
		req.Header.Set("Authorization", "Bearer "+s.connector())
	default:
		maps.Copy(req.Header, session)
	}
	return req
}

// fixture は、一件を作る要求である。create は、作成の経路がコレクションと違うときのパスで、
// ../ で始まれば、コレクションからの相対の位置である。then は、作った一件の配下で続けて送る要求である。
// id は、応答からは分からない識別子（種類や利用者など、経路が受け付けると決まっている値）である。
// key は、応答のうち識別子を読む項目である。省けば createdID が選ぶ。
type fixture struct {
	create, body, id string
	key              string
	then             map[string]string
}

// routeFixtures は、同じコレクションでも経路によって指し方や前提が違うときに、fixtures より先に使う。
// 鍵は、識別子の後に続く経路までを含む。
var routeFixtures = map[string]fixture{
	"/api/admin/v1/tenants/{}/data-key/rotate":                             {key: "id"},
	"/api/admin/v1/tenants/{}/data-key/versions":                           {key: "id"},
	"/api/admin/v1/directory-connectors/{}/ingestion-runs":                 {id: "<<connector>>"},
	"/api/admin/v1/directory-connectors/{}/delegated-authentication":       {id: "<<connector>>"},
	"/api/admin/v1/directory-connectors/{}/delegated-authentication/test":  {id: "<<connector>>"},
	"/api/admin/v1/directory-connectors/{}/delegated-authentication/users": {id: "<<connector>>"},
}

// fixtures は、項目どうしの制約があり、宣言から組み立てた値では作れないリソースを作る要求である。
// 経路の一覧ではなく、配下の経路へ深く届かせるための準備である。%d には、作るたびに違う番号が、
// <<コレクション>> には、先にそのコレクションへ作った一件の識別子が入る。
var fixtures = map[string]fixture{
	"/api/account/v1/agent-delegations":                                    {body: `{"agent_id":"<</api/admin/v1/agents>>","scopes":["openid"],"expires_at":"<<tomorrow>>"}`},
	"/api/admin/v1/users":                                                  {body: `{"preferred_username":"sweep-user-%d","password":"sweep-password-1234","email_verified":false,"roles":[]}`},
	"/api/admin/v1/users/exports":                                          {body: `{"columns":["id"],"format":"csv","filter":{}}`},
	"/api/admin/v1/users/imports":                                          {body: "preferred_username\nsweep-import-%d\n"},
	"/api/admin/v1/groups":                                                 {body: `{"name":"sweep-group-%d","membership_type":"manual","member_type":"user","roles":[]}`},
	"/api/admin/v1/groups/exports":                                         {body: `{"columns":["id"],"format":"csv","filter":{}}`},
	"/api/admin/v1/groups/imports":                                         {body: "name\nsweep-import-%d\n"},
	"/api/admin/v1/groups/{}/members":                                      {id: sweepAdminID},
	"/api/admin/v1/groups/{}/members/exports":                              {body: `{"columns":["user_id"],"format":"csv","filter":{}}`},
	"/api/admin/v1/groups/{}/members/imports":                              {body: "membership_state,user_id\npresent," + sweepAdminID + "\n"},
	"/api/admin/v1/groups/{}/agent-members":                                {id: "<</api/admin/v1/agents>>"},
	"/api/admin/v1/agents":                                                 {body: `{"name":"sweep-agent-%d","kind":"autonomous","owner_user_id":"` + sweepAdminID + `"}`},
	"/api/admin/v1/agents/{}/credentials":                                  {body: `{"client_id":"<</api/admin/v1/clients>>"}`},
	"/api/admin/v1/applications":                                           {body: `{"name":"sweep-app-%d","type":"oidc","redirect_uris":["https://sweep-%d.example.com/x"],"client_type":"confidential","token_endpoint_auth_method":"client_secret_post"}`, then: map[string]string{"/provisioning": `{"base_url":"https://8.8.8.8/scim/v2","credential":{"auth_method":"bearer_token","bearer_token":"sweep"}}`, "/assignments": `{"subject_type":"user","subject_id":"` + sweepAdminID + `"}`}},
	"/api/admin/v1/applications/{}/assignments":                            {id: "user"},
	"/api/admin/v1/applications/{}/assignments/{}":                         {id: sweepAdminID},
	"/api/admin/v1/clients":                                                {body: `{"client_name":"sweep-client-%d","client_type":"confidential","redirect_uris":["https://sweep-%d.example.com/x"],"token_endpoint_auth_method":"private_key_jwt","jwks_uri":"https://sweep-%d.example.com/jwks"}`},
	"/api/admin/v1/mcp-resource-servers":                                   {body: `{"name":"sweep-server-%d","resource":"https://sweep-%d.example.com/mcp","scopes":["read"]}`},
	"/api/admin/v1/cross-app-access/issue-policies":                        {body: `{"client_id":"` + sweepClientID + `","relying_party_client_id":"<</api/admin/v1/clients>>","target_client_id":"sweep-%d","audience":"https://sweep-%d.example.com","resources":["https://sweep-%d.example.com/x"],"scopes":["read"]}`},
	"/api/admin/v1/cross-app-access/redeem-policies":                       {body: `{"client_id":"` + sweepClientID + `","provider_id":"<</api/admin/v1/identity-providers>>","scopes":["read"]}`},
	"/api/admin/v1/directory-connectors":                                   {body: `{"display_name":"sweep-connector-%d"}`},
	"/api/admin/v1/directory-connectors/{}/delegated-authentication/users": {id: sweepAdminID},
	"/api/admin/v1/shared-signals/streams":                                 {create: "../streams/transmitter", body: `{"delivery_endpoint":"https://8.8.8.8/events/%d","audience":"https://sweep-%d.example.com","event_types":["session-revoked"]}`},
	"/api/admin/v1/applications/{}/provisioning/tasks":                     {create: "../on-demand", body: `{"subject_type":"user","subject_id":"` + sweepAdminID + `"}`},
	"/api/admin/v1/jobs":                                                   {create: "/api/admin/v1/users/exports", body: `{"columns":["id"],"format":"csv","filter":{}}`},
	"/api/admin/v1/system/jobs":                                            {create: "/api/admin/v1/users/exports", body: `{"columns":["id"],"format":"csv","filter":{}}`},
	"/api/admin/v1/consents":                                               {id: sweepAdminID},
	"/api/admin/v1/consents/{}":                                            {id: sweepClientID},
	"/api/account/v1/consents":                                             {id: sweepClientID},
	"/api/admin/v1/wsfed/entra-federations":                                {create: "/api/admin/v1/applications/microsoft-365", body: `{"entra_tenant_id":"<<uuid>>"}`},
	"/api/admin/v1/wsfed/entra-federations/{}/domains":                     {body: `{"domain":"sweep-%d.example.com","source_anchor_attribute":"object_guid"}`, id: "sweep-%d.example.com"},
	"/api/admin/v1/agent-observations":                                     {create: "/api/admin/v1/agent-observations/import", body: `{"observations":[{"issuer":"https://sweep-%d.example.com","subject":"sweep-%d","observed_at":"<<now>>"}]}`},
	"/api/admin/v1/directory-connectors/{}/ingestion-runs":                 {create: "/directory-connector/v1/ingestion-runs", body: `{"mode":"full"}`},
	"/directory-connector/v1/ingestion-runs":                               {body: `{"mode":"full"}`},
	"/api/admin/v1/workload-identity/bindings":                             {create: "/api/admin/v1/workload-identity/trust-bundles/<</api/admin/v1/workload-identity/trust-bundles>>/bindings", body: `{"subject_pattern":"sweep-%d","agent_id":"<</api/admin/v1/agents>>"}`},
	"/saml/idp":                            {id: "<</api/admin/v1/saml/idp-profiles>>"},
	"/ssf/streams":                         {id: "<</api/admin/v1/shared-signals/streams>>"},
	"/wsfed/entra":                         {id: "<</api/admin/v1/wsfed/entra-federations>>"},
	"/api/admin/v1/tenant/branding/assets": {id: "logo"},
	"/api/admin/v1/tenant/notification-templates":     {id: "password_reset"},
	"/api/admin/v1/tenant/notification-templates/{}":  {id: "ja"},
	"/api/admin/v1/tenants/{}/data-key/versions":      {id: "1"},
	"/api/admin/v1/workload-identity/trust-bundles":   {body: `{"name":"sweep-bundle-%d","trust_domain":"sweep-%d.example.com","issuer":"https://sweep-%d.example.com","accepted_audiences":["idmagic"],"jwks":{"keys":[{"kid":"k","kty":"RSA","n":"AQAB","e":"AQAB"}]}}`},
	"/api/admin/v1/workload-identity/wag-providers":   {body: `{"name":"sweep-provider-%d","issuer":"https://sweep-%d.example.com/issuers/x","profile":"claude_managed_agents","jwks_uri":"https://sweep-%d.example.com/jwks"}`},
	"/api/admin/v1/workload-identity/wag-agent-links": {body: `{"provider_id":"<</api/admin/v1/workload-identity/wag-providers>>","agent_id":"<</api/admin/v1/agents>>","subject":"sweep-%d"}`},
	"/scim/v2/Users":  {body: `{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],"userName":"sweep-scim-%d","active":true}`},
	"/scim/v2/Groups": {body: `{"schemas":["urn:ietf:params:scim:schemas:core:2.0:Group"],"displayName":"sweep-scim-%d"}`},
}

// unpreparable は、一件も準備しないコレクションと、その理由である。配下の経路は、存在しない識別子と
// 不正な識別子でだけ検査する。
var unpreparable = map[string]string{
	"/api/account/v1/approval-requests":           "クライアントが CIBA で始めた承認の要求でだけ作られる",
	"/api/account/v1/linked-identities":           "外部の IdP でのサインインでだけ作られる",
	"/api/account/v1/trusted-devices":             "第二要素を通したサインインでだけ作られる",
	"/api/admin/v1/risky-sign-ins":                "リスクを検知したサインインでだけ作られる",
	"/api/admin/v1/users/{}/sessions":             "作ったばかりの利用者には、サインインの記録がない",
	"/application-icons":                          "画像のアップロードでだけ作られ、経路は公開の画像を読むだけである",
	"/tenant-branding-assets":                     "画像のアップロードでだけ作られ、経路は公開の画像を読むだけである",
	"/directory-connector/v1/password-challenges": "委任認証を有効にした Connector と、サインイン中の利用者が要る",
}

// unreached は、どの要求も認証、認可、不在の拒否より先へ進まないと分かっている経路と、その理由である。
// unpreparable のコレクションの配下は書かない。
var unreached = map[string]string{
	"DELETE /api/admin/v1/directory-connectors/{}/delegated-authentication/users/{}": "委任認証を有効にした Connector が要る",
	"DELETE /ssf/stream":                              "stream_id に、このクライアントが作ったストリームの ID を渡していない",
	"GET /ssf/status":                                 "stream_id に、このクライアントが作ったストリームの ID を渡していない",
	"GET /authorize/response":                         "サインインを終えた直後の、配送待ちの認可応答が要る",
	"POST /api/account/v1/step-up/webauthn/challenge": "パスキーの登録には認証器が要る",
	"POST /api/auth/webauthn/challenge":               "パスキーの登録には認証器が要る",
}

var fixtureReference = regexp.MustCompile(`<<[^>]+>>`)

// expand は、準備の要求に書いた番号と参照を、実際の値に置き換える。
func (s *sweepTarget) expand(t *testing.T, api *sweepAPI, template string, number int) string {
	t.Helper()
	text := strings.ReplaceAll(template, "%d", strconv.Itoa(number))
	return fixtureReference.ReplaceAllStringFunc(text, func(reference string) string {
		pattern := strings.Trim(reference, "<>")
		switch pattern {
		case "now":
			return time.Now().UTC().Format(time.RFC3339)
		case "tomorrow":
			return time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
		case "uuid":
			return uuid.NewV4().String()
		case "number":
			return "%d"
		case "connector":
			return s.connectorID
		}
		id, _ := s.prepare(t, api, preparedCollection{pattern: pattern, path: "/realms/default" + pattern})
		return id
	})
}

// jsonText は、応答の最上位の文字列の項目を読む。
func jsonText(body []byte, key string) string {
	var fields map[string]any
	if key == "" || json.Unmarshal(body, &fields) != nil {
		return ""
	}
	text, _ := fields[key].(string)
	return text
}

// createdID は、作成の応答から、作ったリソースの識別子を取り出す。応答が一段包まれていても読む。
func createdID(body []byte) string {
	var fields map[string]any
	if json.Unmarshal(body, &fields) != nil {
		return ""
	}
	text := func(keys ...string) string {
		for _, key := range keys {
			if id, ok := fields[key].(string); ok {
				return id
			}
		}
		return ""
	}
	// テナントを操作する経路は、テナントを ID ではなく realm で指す。
	if id := text("realm", "id", "sub", "kid"); id != "" {
		return id
	}
	names := slices.Sorted(maps.Keys(fields))
	for _, key := range names {
		if nested, ok := fields[key].(map[string]any); ok {
			if data, err := json.Marshal(nested); err == nil && createdID(data) != "" {
				return createdID(data)
			}
		}
	}
	// 本体を包んだ応答では、外側の *_id は関係するほかのリソースを指す。
	return text(slices.DeleteFunc(names, func(key string) bool {
		return !strings.HasSuffix(key, "_id") || key == "tenant_id"
	})...)
}

// newSweepTarget は、Run と同じ順で設定の読み込み、依存の組み立て、サーバーの組み立てを行う。
// 流量制限と入場制御は、検査の要求がハンドラーの手前で止まらないように緩める。
func newSweepTarget(t *testing.T, log *lockedBuffer) *sweepTarget {
	t.Helper()
	db := pgtest.NewDatabase(t)
	settings := map[string]string{
		"DATABASE_URL": db.Config().ConnString(), "ISSUER": sweepIssuer, "KEY_PROVIDER": "local",
		"DATA_KEY_PROVIDER": "static", "DATA_MASTER_KEYSET_FILE": cleartexttest.KeysetFile(t),
		"WEBAUTHN_RP_ID": "idp.test", "WEBAUTHN_RP_ORIGINS": sweepIssuer, "ADMISSION_CONTROL_ENABLED": "false",
	}
	for _, policy := range []string{
		"RESOURCE_ACCESS", "TOKEN", "AUTHORIZE", "PAR", "DEVICE_AUTHORIZATION", "BACKCHANNEL_AUTHENTICATION",
		"PASSWORD_RESET", "LOGIN",
	} {
		settings["RATE_LIMIT_"+policy+"_MAX_REQUESTS"] = "1000000"
	}
	loader := bootstrap.NewConfigLoader(func(key string) string { return settings[key] })
	shared := bootstrap.LoadSharedConfig(loader)
	api := bootstrap.LoadAPIConfig(loader)
	if err := loader.Err(); err != nil {
		t.Fatal(err)
	}
	deps, err := bootstrap.Assemble(t.Context(), shared)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(deps.Close)
	logger := logging.New(log, slog.LevelError, "sweep", "test")
	server, err := newAPIServer(t.Context(), deps, apiServerInput{
		shared: shared, api: api, logger: logger,
		slogLogger:   logging.NewSlog(log, slog.LevelError, "sweep", "test"),
		shuttingDown: &atomic.Bool{}, startupComplete: &atomic.Bool{},
	})
	if err != nil {
		t.Fatal(err)
	}
	server.startupComplete.Store(true)

	tenant, err := deps.Tenancy.TenantRepo.FindByID(t.Context(), tenancydomain.DefaultTenantID)
	if err != nil || tenant == nil {
		t.Fatalf("tenant=%v err=%v", tenant, err)
	}
	ctx := tenantports.WithTenant(t.Context(), tenant, sweepIssuer+"/realms/default", "/realms/default")
	hash, err := passwordsArgon2id.NewArgon2idPasswordHasher().Hash("sweep-password-1234")
	if err != nil {
		t.Fatal(err)
	}
	// 同じ経路へ繰り返し送り、経路ごとにリソースを作るので、使用量の上限に先に当たらないようにする。
	unlimited := 1_000_000
	if err := deps.Tenancy.QuotaRepo.SetQuota(t.Context(), tenant.ID, &tenancydomain.TenantQuota{
		Users: &unlimited, Groups: &unlimited, Agents: &unlimited, Applications: &unlimited, OAuth2Clients: &unlimited,
		ActiveSessions: &unlimited, Consents: &unlimited, ActiveJobs: &unlimited, SsfStreams: &unlimited,
	}); err != nil {
		t.Fatal(err)
	}
	// クライアント認証の先にある検証まで、フォームの不正な値を届かせる。
	secretHash := oauthdomain.HashClientSecret(sweepClientSecret)
	if err := testing_oauth2.PutClient(t.Context(), deps.OAuth2.ClientRepo, &oauthdomain.OAuth2Client{
		TenantID: tenant.ID, ClientID: sweepClientID, ClientSecretHash: &secretHash, ClientType: spec.ClientConfidential,
		RedirectURIs: []string{sweepIssuer + "/callback"}, ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode},
		GrantTypes: []spec.GrantType{
			spec.GrantAuthorizationCode, spec.GrantRefreshToken, spec.GrantClientCredentials,
			spec.GrantDeviceCode, spec.GrantTokenExchange, spec.GrantJWTBearer, spec.GrantCiba,
		},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic, Scope: "openid profile ssf.read ssf.manage",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, FapiProfile: oauthdomain.FapiNone,
		CreatedAt: pgtest.Now(), UpdatedAt: pgtest.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	now := pgtest.Now()
	admin := &userdomain.User{
		ID: sweepAdminID, TenantID: tenant.ID, PreferredUsername: "admin",
		PasswordHash: hash, Roles: []string{"admin", "system_admin"},
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
		CreatedAt: now, UpdatedAt: now,
	}
	target := &sweepTarget{echo: server.echo, log: log, db: db}
	target.restore = func(t *testing.T) {
		t.Helper()
		// 経路ごとの準備は、呼び出し元の取り消しに関わらず最後まで進める。
		ctx := context.WithoutCancel(ctx)
		if err := testing_tenant.Put(ctx, deps.Tenancy.TenantRepo, tenant); err != nil {
			t.Fatal(err)
		}
		if err := testing_put.User(ctx, deps.IdManagement.UserRepo, admin); err != nil {
			t.Fatal(err)
		}
		// Entra の連携は、重ならない属性を sourceAnchor に求める。
		if err := testing_put.UserAttributeSchema(ctx, deps.IdManagement.AttrSchemaRepo, &userdomain.TenantUserAttributeSchema{
			TenantID: tenant.ID, CreatedAt: now, UpdatedAt: now, Attributes: []userdomain.UserAttributeDef{{
				Key: "object_guid", Type: idmdomain.AttributeTypeString, Unique: true, Visibility: idmdomain.AttrVisibilityAdminReadable,
			}},
		}); err != nil {
			t.Fatal(err)
		}
		// 同意は、利用者が認可画面で与えるものなので、管理者の要求では作れない。
		if err := testing_oauth2.PutConsent(ctx, deps.OAuth2.ConsentRepo, tenant.ID, &oauthdomain.Consent{
			UserID: admin.ID, ClientID: sweepClientID, State: oauthdomain.ConsentGranted, Scopes: []string{"openid"},
			GrantedAt: now, ExpiresAt: now.Add(24 * time.Hour),
		}); err != nil {
			t.Fatal(err)
		}
		// 先に検査した経路がトークンを失効させることがあるので、経路ごとに発行し直す。
		apiToken, _, err := apitoken.New(deps.ApiTokens.Repo,
			apitoken.WithTokenIssuer(deps.ApiTokens.TokenIssuer),
			apitoken.WithTokenIntrospector(deps.ApiTokens.TokenIntrospector),
		).Issue(ctx, tenant.ID, admin.ID, "sweep", apitokendomain.Scopes{
			apitokendomain.ScopeScimUsersRead, apitokendomain.ScopeScimUsersWrite,
			apitokendomain.ScopeScimGroupsRead, apitokendomain.ScopeScimGroupsWrite,
			apitokendomain.ScopeAgentObservationsImport,
		}.Strings(), 1, "")
		if err != nil {
			t.Fatal(err)
		}
		target.apiToken = apiToken
	}
	target.restore(t)
	target.session = func(t *testing.T, path string) http.Header {
		t.Helper()
		return target.signIn(ctx, t, deps.Authentication.SessionManager, path)
	}
	target.enrollConnector(t)
	return target
}

// signIn は、経路が求める段階まで管理者のサインインを進め、要求に付けるヘッダーを返す。
func (s *sweepTarget) signIn(ctx context.Context, t *testing.T, sessions *authentication.SessionManager, path string) http.Header {
	t.Helper()
	// 制御面の操作は、MFA で成立した直近の認証を求める。
	session, err := sessions.Create(ctx, sweepAdminID, []string{"pwd", "otp"}, time.Now().UTC())
	if err != nil {
		t.Fatal(err)
	}
	route := normalizeRoute(strings.Replace(path, "/realms/default", "", 1))
	switch route {
	case "/api/auth/totp", "/api/auth/recovery-code", "/api/auth/webauthn", "/api/auth/webauthn/challenge":
		_, err = sessions.RequireFactor(ctx, session.SessionID)
	case "/api/auth/mfa/enrollment/totp/start", "/api/auth/mfa/enrollment/totp/confirm":
		_, err = sessions.RequireEnrollment(ctx, session.SessionID, time.Now().UTC().Add(time.Hour), uuid.NewV4().String())
	case "/api/auth/required-password-change":
		_, err = sessions.RequirePasswordChange(ctx, session.SessionID)
	}
	if err != nil {
		t.Fatal(err)
	}
	cookies := []*http.Cookie{{Name: authentication.SessionCookie, Value: session.SessionID}, {Name: support.CSRFCookie, Value: "csrf"}}
	header := func() http.Header {
		req := http.Request{Header: http.Header{support.CSRFHeader: {"csrf"}, "Origin": {sweepIssuer}}}
		for _, cookie := range cookies {
			req.AddCookie(cookie)
		}
		return req.Header
	}
	switch {
	case slices.Contains([]string{"/api/auth/transaction", "/api/auth/consent", "/authorize/resume", "/authorize/response"}, route):
		cookies = append(cookies, s.authorize(t, header(), "consent").Cookies()...)
	case route == "/userinfo":
		location, err := s.authorize(t, header(), "").Location()
		if err != nil {
			t.Fatal(err)
		}
		return s.accessToken(t, url.Values{
			"grant_type": {"authorization_code"}, "code": {location.Query().Get("code")},
			"redirect_uri": {sweepIssuer + "/callback"}, "code_verifier": {sweepVerifier},
		})
	case strings.HasPrefix(route, "/ssf/stream") && !strings.HasPrefix(route, "/ssf/streams"), route == "/ssf/status", route == "/ssf/verify":
		return s.accessToken(t, url.Values{"grant_type": {"client_credentials"}, "scope": {"ssf.read ssf.manage"}})
	}
	return header()
}

// authorize は、管理者の認可要求を始めた応答を返す。
func (s *sweepTarget) authorize(t *testing.T, header http.Header, prompt string) *http.Response {
	t.Helper()
	challenge := sha256.Sum256([]byte(sweepVerifier))
	query := url.Values{
		"response_type": {"code"}, "client_id": {sweepClientID}, "redirect_uri": {sweepIssuer + "/callback"},
		"scope": {"openid"}, "state": {"sweep"}, "nonce": {"sweep"}, "code_challenge_method": {"S256"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(challenge[:])},
	}
	if prompt != "" {
		query.Set("prompt", prompt)
	}
	req := httptest.NewRequest(http.MethodGet, "/realms/default/authorize?"+query.Encode(), http.NoBody)
	req.Header = header
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	if rec.Code >= http.StatusBadRequest {
		t.Fatalf("authorize status=%d body=%s", rec.Code, rec.Body.String())
	}
	return rec.Result()
}

// accessToken は、検査のクライアントで発行したアクセストークンの Authorization ヘッダーを返す。
func (s *sweepTarget) accessToken(t *testing.T, form url.Values) http.Header {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/realms/default/token", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth(sweepClientID, sweepClientSecret)
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	token := jsonText(rec.Body.Bytes(), "access_token")
	if token == "" {
		t.Fatalf("token status=%d body=%s", rec.Code, rec.Body.String())
	}
	return http.Header{"Authorization": {"Bearer " + token}}
}

// enrollConnector は、Connector を一つ登録し、その JWT を要求ごとに作れるようにする。
func (s *sweepTarget) enrollConnector(t *testing.T) {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	point, err := private.PublicKey.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	s.connector = func() string { return "" }
	post := func(path, body string) []byte {
		rec := httptest.NewRecorder()
		s.echo.ServeHTTP(rec, s.request(http.MethodPost, "/realms/default"+path, testing_invalidinput.Probe{ContentType: "application/json", Body: body}, s.session(t, path), 0))
		if rec.Code >= http.StatusMultipleChoices {
			t.Fatalf("%s status=%d body=%s", path, rec.Code, rec.Body.String())
		}
		return rec.Body.Bytes()
	}
	token := jsonText(post("/api/admin/v1/directory-connectors", `{"display_name":"sweep"}`), "enrollment_token")
	enrolled := post("/directory-connector/v1/enrollment", fmt.Sprintf(
		`{"enrollment_token":%q,"jwk":{"kty":"EC","crv":"P-256","x":%q,"y":%q}}`, token,
		base64.RawURLEncoding.EncodeToString(point[1:33]), base64.RawURLEncoding.EncodeToString(point[33:65]),
	))
	s.connectorID = jsonText(enrolled, "connector_id")
	audience := jsonText(enrolled, "audience")
	s.connector = func() string {
		encode := func(text string) string { return base64.RawURLEncoding.EncodeToString([]byte(text)) }
		input := encode(`{"alg":"ES256","typ":"JWT"}`) + "." + encode(fmt.Sprintf(
			`{"iss":%q,"sub":%q,"aud":%q,"exp":%d,"jti":%q}`,
			s.connectorID, s.connectorID, audience, time.Now().Add(time.Minute).Unix(), uuid.NewV4().String(),
		))
		digest := sha256.Sum256([]byte(input))
		r, sig, err := ecdsa.Sign(rand.Reader, private, digest[:])
		if err != nil {
			panic(err)
		}
		signature := make([]byte, 64)
		r.FillBytes(signature[:32])
		sig.FillBytes(signature[32:])
		return input + "." + base64.RawURLEncoding.EncodeToString(signature)
	}
}

// preparedCollection は、識別子で一件を指す経路の、親のコレクションである。
type preparedCollection struct {
	pattern, path string
	// next は、識別子の後に続く経路までを含む、routeFixtures の鍵である。
	next string
}

// prepare は、コレクションに一件作り、その識別子を返す。作れなければ、一覧にある一件を使う。
// 検査の要求は準備したリソースを変えたり消したりするので、経路ごとに新しく作る。
func (s *sweepTarget) prepare(t *testing.T, api *sweepAPI, collection preparedCollection) (id, refusal string) {
	t.Helper()
	s.created++
	number := s.created
	call := func(method, path string, p testing_invalidinput.Probe) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.echo.ServeHTTP(rec, s.request(method, path, p, s.session(t, path), int(api.sent.Add(1))))
		return rec
	}
	fixed, special := routeFixtures[collection.next]
	if !special {
		fixed = fixtures[collection.pattern]
	}
	if fixed.id != "" && fixed.body == "" {
		return s.expand(t, api, fixed.id, number), ""
	}
	createPath, createPattern := collection.path, collection.pattern
	switch {
	case strings.HasPrefix(fixed.create, "../"):
		createPath, createPattern = pathpkg.Join(createPath, fixed.create), pathpkg.Join(createPattern, fixed.create)
	case fixed.create != "":
		createPath, createPattern = "/realms/default"+s.expand(t, api, fixed.create, number), fixtureReference.ReplaceAllString(fixed.create, "{}")
	}
	create, declared := api.operations["POST "+createPattern]
	if declared && len(create.RequestBody.Content) == 0 {
		create.RequestBody.Content = map[string]testing_invalidinput.Content{"": {}}
	}
	for mediaType, content := range create.RequestBody.Content {
		body := s.expand(t, api, fixed.body, number)
		if body == "" && strings.Contains(mediaType, "json") {
			// 名前や URL の重複で拒否されないように、作るたびに値を変える。
			unique := func(name string) string {
				switch text := testing_invalidinput.PlausibleText(name); {
				case text == "a":
					return fmt.Sprintf("sweep-%d", s.created)
				case strings.Contains(text, "sweep.example.com"):
					return strings.Replace(text, "sweep.", fmt.Sprintf("sweep-%d.", s.created), 1)
				default:
					return text
				}
			}
			data, err := json.Marshal(api.document.Sample(content.Schema, "", unique, 0))
			if err != nil {
				t.Fatal(err)
			}
			body = string(data)
		}
		rec := call(http.MethodPost, createPath, testing_invalidinput.Probe{ContentType: mediaType, Body: body})
		// 本文のない成功の応答では、要求に書いた識別子が、作った一件を指す。
		if id := cmp.Or(s.expand(t, api, fixed.id, number), jsonText(rec.Body.Bytes(), fixed.key), createdID(rec.Body.Bytes()), createdID([]byte(body))); rec.Code < http.StatusMultipleChoices && id != "" {
			for suffix, body := range fixed.then {
				if rec := call(http.MethodPost, collection.path+"/"+id+suffix, testing_invalidinput.Probe{ContentType: "application/json", Body: body}); rec.Code >= http.StatusMultipleChoices {
					t.Errorf("準備の要求 %s%s が status=%d response=%.300s", collection.pattern, suffix, rec.Code, rec.Body.String())
				}
			}
			return id, ""
		}
		refusal = fmt.Sprintf("status=%d body=%.300s response=%.300s", rec.Code, body, rec.Body.String())
	}
	if _, ok := api.operations["GET "+collection.pattern]; ok {
		if rec := call(http.MethodGet, collection.path, testing_invalidinput.Probe{}); rec.Code == http.StatusOK {
			if id := listedID(rec.Body.Bytes()); id != "" {
				return id, ""
			}
		}
	}
	return "", cmp.Or(refusal, "作成の経路も、一覧の一件もない")
}

// listedID は、一覧の応答の最初の一件の識別子を取り出す。
func listedID(body []byte) string {
	var items []json.RawMessage
	if json.Unmarshal(body, &items) != nil {
		var fields map[string]json.RawMessage
		if json.Unmarshal(body, &fields) != nil {
			return ""
		}
		for _, name := range slices.Sorted(maps.Keys(fields)) {
			if json.Unmarshal(fields[name], &items) == nil && len(items) > 0 {
				break
			}
		}
	}
	if len(items) == 0 {
		return ""
	}
	return createdID(items[0])
}

// sweepAPI は、並行する経路の検査が共有する、公開契約と集計である。
type sweepAPI struct {
	document   *testing_invalidinput.Document
	operations map[string]testing_invalidinput.Operation
	sent       atomic.Int64
	mu         sync.Mutex
	// unprepared は、一件も準備できなかったコレクションと、その理由である。
	unprepared map[string]string
	// blocked は、どの要求も認証、認可、不在の拒否より先へ進まなかった経路と、最後の応答である。
	blocked map[string]string
}

var routeParameter = regexp.MustCompile(`:[^/]+|\{[^/}]+\}|\*`)

// normalizeRoute は、経路と OpenAPI のパスを、テナントの接頭辞と引数の名前によらない形にそろえる。
func normalizeRoute(path string) string {
	path = routeParameter.ReplaceAllString(strings.TrimPrefix(path, "/realms/:tenant_id"), "{}")
	return strings.TrimPrefix(path, "/realms/{}")
}

const missingID = "00000000-0000-4000-8000-000000000999"

// fixtureProbes は、この経路で一件を作れると分かっている本文を、一か所ずつ壊した要求の一覧を返す。
// 宣言から組み立てた本文は、項目どうしの制約で手前の拒否に当たり、その先の検証へ届かないことがある。
func (s *sweepTarget) fixtureProbes(t *testing.T, api *sweepAPI, route string) []testing_invalidinput.Probe {
	t.Helper()
	var out []testing_invalidinput.Probe
	for _, collection := range slices.Sorted(maps.Keys(fixtures)) {
		fixed := fixtures[collection]
		creates := cmp.Or(fixtureReference.ReplaceAllString(fixed.create, "{}"), collection)
		if strings.HasPrefix(creates, "../") {
			creates = pathpkg.Join(collection, creates)
		}
		if creates != route || !strings.HasPrefix(fixed.body, "{") {
			continue
		}
		// 番号は送るたびに変えるので、参照だけを先に置き換える。
		body := s.expand(t, api, strings.ReplaceAll(fixed.body, "%d", "<<number>>"), 0)
		var value any
		if err := json.Unmarshal([]byte(body), &value); err != nil {
			t.Fatalf("%s: %v", collection, err)
		}
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, testing_invalidinput.Probe{ContentType: "application/json", Body: string(data), Intact: true})
		for _, body := range testing_invalidinput.Mutations(value) {
			out = append(out, testing_invalidinput.Probe{ContentType: "application/json", Body: body})
		}
	}
	return out
}

// sweepRoute は、一つの経路へ不正な値を送る。
func (s *sweepTarget) sweepRoute(t *testing.T, api *sweepAPI, route echo.RouteInfo, brief bool) {
	t.Helper()
	// 本文のない要求は、管理者自身を無効にしたりセッションを失効させたりできるので、経路ごとに戻す。
	s.restore(t)
	session := s.session(t, route.Path)
	pattern := strings.Replace(route.Path, ":tenant_id", "default", 1)
	positions := routeParameter.FindAllStringIndex(pattern, -1)
	// build は、引数へ順に値を入れたパスを返す。
	build := func(values []string) string {
		var path strings.Builder
		end := 0
		for i, at := range positions[:len(values)] {
			path.WriteString(pattern[end:at[0]] + values[i])
			end = at[1]
		}
		if len(values) < len(positions) {
			return path.String() + pattern[end:positions[len(values)][0]]
		}
		return path.String() + pattern[end:]
	}

	// 準備したリソースのうち、一件を読む経路があるものは、読めることを確かめる。
	var items []string
	prepare := func() []string {
		values := []string{}
		items = nil
		if brief {
			return slices.Repeat([]string{missingID}, len(positions))
		}
		for i, at := range positions {
			collection := preparedCollection{
				pattern: normalizeRoute(strings.TrimSuffix(strings.Replace(pattern[:at[0]], "/realms/default", "", 1), "/")),
				path:    strings.TrimSuffix(build(values), "/"),
			}
			end := len(pattern)
			if i+1 < len(positions) {
				end = positions[i+1][0]
			}
			collection.next = collection.pattern + "/{}" + strings.TrimSuffix(pattern[at[1]:end], "/")
			id, refusal := "", ""
			if len(values) == i && !slices.Contains(values, missingID) {
				id, refusal = s.prepare(t, api, collection)
			}
			if id == "" {
				if !slices.Contains(values, missingID) {
					api.mu.Lock()
					api.unprepared[collection.pattern] = refusal
					api.mu.Unlock()
				}
				id = missingID
			} else if _, readable := api.operations["GET "+collection.pattern+"/{}"]; readable && routeFixtures[collection.next].key == "" {
				items = append(items, collection.path+"/"+id)
			}
			values = append(values, id)
		}
		return values
	}
	requireItems := func(when string) {
		for _, item := range items {
			rec := httptest.NewRecorder()
			s.echo.ServeHTTP(rec, s.request(http.MethodGet, item, testing_invalidinput.Probe{}, s.session(t, item), int(api.sent.Add(1))))
			// 画面へ進む経路は、引数が足りないと 400 を返す。不在と認可の拒否だけを、準備の失敗とする。
			if slices.Contains([]int{http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound}, rec.Code) {
				t.Errorf("%s: 準備したリソース %s が status=%d で読めず、後の要求が検証まで届かない", when, item, rec.Code)
			}
		}
	}

	// 一つの経路に原因が複数あれば、まとめて報告する。同じ原因は一度だけ出す。
	reported := map[string]bool{}
	reached, last := false, ""
	send := func(path string, p testing_invalidinput.Probe) int {
		rec := httptest.NewRecorder()
		s.echo.ServeHTTP(rec, s.request(route.Method, path, p, session, int(api.sent.Add(1))))
		// 通った要求が認証や認可の途中の状態を使い切ったら、作り直して同じ値を送り直す。
		if rec.Code == http.StatusUnauthorized && p.Header == nil && reached {
			session = s.session(t, route.Path)
			rec = httptest.NewRecorder()
			s.echo.ServeHTTP(rec, s.request(route.Method, path, p, session, int(api.sent.Add(1))))
		}
		switch rec.Code {
		case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
			if p.Header == nil {
				last = fmt.Sprintf("status=%d response=%.200s", rec.Code, rec.Body.String())
			}
		default:
			// 文字列の検査は認証より手前で拒否するので、届いたことにしない。
			reached = reached || !strings.Contains(rec.Body.String(), "must not contain the NUL character")
		}
		// 誤ったコードとパスワードを送り続けるので、利用者ごとの試行の制限を解いて同じ値を送り直す。
		if rec.Code == http.StatusTooManyRequests {
			if _, err := s.db.Exec(t.Context(), "DELETE FROM login_throttle_counters WHERE kind IN ('second_factor', 'reauthentication')"); err != nil {
				t.Fatal(err)
			}
			rec = httptest.NewRecorder()
			s.echo.ServeHTTP(rec, s.request(route.Method, path, p, session, int(api.sent.Add(1))))
		}
		// panic は回復のミドルウェアが 500 にし、位置を記録に残す。429 は、入力が検査に届いていない。
		if rec.Code >= http.StatusInternalServerError || rec.Code == http.StatusTooManyRequests {
			log := s.log.lines(rec.Header().Get(support.RequestIDHeader))
			cause := fmt.Sprint(rec.Code, logCause.FindString(log))
			if !reported[cause] {
				reported[cause] = true
				t.Errorf("status=%d path=%.200q query=%.200q header=%.200q body=%.300q cause=%s at=%v",
					rec.Code, path, p.Query, p.Header, p.Body, cause, productFrame.FindAllString(log, 8))
			}
		}
		return rec.Code
	}

	values := prepare()
	requireItems("準備の直後")
	// 識別子は一つずつ壊す。まとめて壊すと、最初の識別子の拒否より先の検証に届かない。
	for i := range values {
		for _, bad := range testing_invalidinput.BrokenSegments {
			broken := slices.Clone(values)
			broken[i] = bad
			send(build(broken), testing_invalidinput.Probe{ContentType: "application/json", Body: "{}"})
		}
	}
	probes := api.document.Probes(route.Method, api.operations[route.Method+" "+normalizeRoute(route.Path)])
	if !brief && route.Method == http.MethodPost {
		probes = append(probes, s.fixtureProbes(t, api, normalizeRoute(route.Path))...)
	}
	for i, p := range probes {
		s.created++
		p.Body = strings.ReplaceAll(p.Body, "%d", strconv.Itoa(s.created))
		if (i < testing_invalidinput.CommonProbes || p.Intact) && slices.ContainsFunc(values, func(value string) bool { return value != missingID }) {
			missing := slices.Repeat([]string{missingID}, len(values))
			send(build(missing), p)
		}
		if brief && i >= testing_invalidinput.CommonProbes {
			break
		}
		// 削除が通ったら、次の要求のために作り直す。
		if code := send(build(values), p); route.Method == http.MethodDelete && code < http.StatusMultipleChoices {
			values = prepare()
		}
	}
	if route.Method != http.MethodDelete {
		requireItems("検査の後")
	}
	if !reached && !brief {
		api.mu.Lock()
		api.blocked[route.Method+" "+normalizeRoute(route.Path)] = last
		api.mu.Unlock()
	}
}

func TestInvalidInputNeverCausesServerErrors(t *testing.T) {
	document, err := testing_invalidinput.Load("../../../spec/idmagic/generated/openapi/idmagic.openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	document.Client = http.Header{"Authorization": {"Basic " + base64.StdEncoding.EncodeToString([]byte(sweepClientID+":"+sweepClientSecret))}}
	api := &sweepAPI{document: document, operations: map[string]testing_invalidinput.Operation{}, unprepared: map[string]string{}, blocked: map[string]string{}}
	for key, operation := range document.Operations() {
		method, path, _ := strings.Cut(key, " ")
		api.operations[method+" "+normalizeRoute(path)] = operation
	}

	log := &lockedBuffer{}
	previous := logging.Default()
	logging.SetDefault(logging.New(log, slog.LevelError, "sweep", "test"))
	t.Cleanup(func() { logging.SetDefault(previous) })
	// 経路の検査は互いのリソースを消すので、並行する数だけサーバーとデータベースを分ける。
	targets := make(chan *sweepTarget, min(4, runtime.GOMAXPROCS(0)))
	for range cap(targets) {
		targets <- newSweepTarget(t, log)
	}
	first := <-targets
	routes := slices.Clone(first.echo.Router().Routes())
	targets <- first

	registered := map[string]bool{}
	covered := 0
	for _, route := range routes {
		registered[route.Method+" "+route.Path] = true
		if _, declared := api.operations[route.Method+" "+normalizeRoute(route.Path)]; declared {
			covered++
		}
	}
	t.Run("routes", func(t *testing.T) {
		for _, route := range routes {
			if route.Method == echo.RouteNotFound {
				continue
			}
			t.Run(route.Method+" "+route.Path, func(t *testing.T) {
				t.Parallel()
				target := <-targets
				defer func() { targets <- target }()
				// テナントの接頭辞の有無だけが違う経路は、同じハンドラーへ届く。値の検査は接頭辞のある側で行う。
				target.sweepRoute(t, api, route, registered[route.Method+" /realms/:tenant_id"+route.Path])
			})
		}
	})
	// 経路や契約の読み方が変わって送らなくなったことを、成功と取り違えない。
	if covered < 800 || api.sent.Load() < 30_000 {
		t.Errorf("covered=%d sent=%d, want every declared operation", covered, api.sent.Load())
	}
	for _, pattern := range slices.Sorted(maps.Keys(api.unprepared)) {
		if unpreparable[pattern] == "" {
			t.Errorf("%s に一件を準備できず、配下の経路は存在しない識別子でしか検査していない。fixtures に作り方を書くか、作れない理由を unpreparable に書く: %s", pattern, api.unprepared[pattern])
		}
	}
	for _, name := range slices.Sorted(maps.Keys(api.blocked)) {
		inUnpreparable := func(pattern string) bool { return strings.Contains(name, " "+pattern+"/{}") }
		if unreached[name] == "" && !slices.ContainsFunc(slices.Collect(maps.Keys(unpreparable)), inUnpreparable) {
			t.Errorf("%s は、どの要求も認証、認可、不在の拒否より先へ進まない。準備を足すか、進めない理由を unreached に書く: %s", name, api.blocked[name])
		}
	}
	for pattern := range unpreparable {
		if api.unprepared[pattern] == "" {
			t.Errorf("%s は準備できるので、unpreparable から消す", pattern)
		}
	}
	for name := range unreached {
		if api.blocked[name] == "" {
			t.Errorf("%s は検証まで届くので、unreached から消す", name)
		}
	}
	t.Logf("covered=%d sent=%d", covered, api.sent.Load())
}
