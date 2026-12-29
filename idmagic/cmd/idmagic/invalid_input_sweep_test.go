package main

import (
	"bytes"
	"compress/flate"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"

	"github.com/labstack/echo/v5"
)

// 外部入力だけが原因の 500 は不具合である。担保するルールは docs/design/security/README.md の「外部入力の扱い」。
//
// サーバーは Run と同じ newAPIServer で組み立てるので、経路や保存先の配線は本番と一致する。
// 対象は登録済みの全経路なので、経路を足せば自動で対象になる。本文、クエリの項目は、公開契約の
// OpenAPI の宣言から組み立てる。経路と OpenAPI の一致は TestAssembledRoutesMatchGeneratedOpenAPI が保つ。
// 本文は、宣言に沿った値を一つずつ壊して、手前の検証を通った先まで届かせる。

// badTexts は、文字列を受ける場所へ送る値である。
var badTexts = []string{
	"", " ", "\x00", "a\x00b", "\xff\xfe", strings.Repeat("a", 20_000), "not-a-uuid",
	"00000000-0000-0000-0000-000000000000", "-1", "999999999999999999999999", "1e309",
	"%", "%zz", "'\"<>&;{{}}", "../../../etc/passwd", "http://[::1", "a\r\nX-Injected: 1", "\u202e\U0001F600",
}

// badJSON は、型を問わず JSON の一つの値を置き換える。
var badJSON = []string{
	`null`, `true`, `-1`, `1.5`, `1e309`, `9223372036854775808`, `{}`, `[]`, `[null]`, `[{}]`, `{"":null}`,
	strings.Repeat("[", 10_000) + strings.Repeat("]", 10_000),
}

// badEncodedTexts は、復号してから使う項目へ送る、壊れた中身を包んだ値である。
func badEncodedTexts() []string {
	b64 := base64.RawURLEncoding.EncodeToString
	jwt := func(header, payload string) string { return b64([]byte(header)) + "." + b64([]byte(payload)) + ".c2ln" }
	deflated := func(s string) string {
		var buffer bytes.Buffer
		writer, _ := flate.NewWriter(&buffer, flate.BestSpeed)
		_, _ = writer.Write([]byte(s))
		_ = writer.Close()
		return base64.StdEncoding.EncodeToString(buffer.Bytes())
	}
	out := []string{
		"a.b.c", "a.b.c.d.e", jwt(`null`, `null`), jwt(`{"alg":"none"}`, `{}`),
		jwt(`{"alg":"RS256","kid":1,"crit":{}}`, `{"aud":{},"sub":1,"exp":1e309}`),
		jwt(`{"alg":"PS256","kid":"\u0000"}`, `{"iss":"\u0000","sub":"\u0000","jti":"\u0000"}`),
	}
	for _, content := range []string{
		"", "\x00\xff", "null", `{"\u0000":null}`, "a|\x00", "<a>", "<a xmlns:b=\"\x00\"/>",
		`<!DOCTYPE a [<!ENTITY e "e">]><a>&e;</a>`, strings.Repeat("<a>", 10_000),
	} {
		out = append(out, base64.StdEncoding.EncodeToString([]byte(content)), deflated(content))
	}
	return out
}

// badHeaders は、復号してから使うヘッダーの値である。
func badHeaders() []http.Header {
	b64 := base64.RawURLEncoding.EncodeToString
	jwt := func(header, payload string) string { return b64([]byte(header)) + "." + b64([]byte(payload)) + ".c2ln" }
	basic := func(s string) string { return "Basic " + base64.StdEncoding.EncodeToString([]byte(s)) }
	authorizations := []string{
		"Basic !!!", basic("no-colon"), basic("\x00:\x00"), basic("\xff:\xfe"), basic("%zz:%"), basic("%00:%ff"),
		basic(sweepClientID + ":\x00"), basic(strings.Repeat("a", 10_000) + ":b"),
		"Bearer ", "Bearer a.b.c", "Bearer " + jwt(`{"alg":"none"}`, `{}`), "Bearer " + jwt(`null`, `null`),
		"Bearer " + jwt(`{"alg":"PS256","kid":"\u0000"}`, `{"sub":"\u0000","iss":1,"exp":"x"}`),
		"Bearer " + jwt(`{"alg":"RS256","kid":1,"crit":{}}`, `{"aud":{},"scope":[],"exp":1e309}`),
		"DPoP a.b.c",
	}
	headers := make([]http.Header, 0, len(authorizations)+6)
	for _, value := range authorizations {
		headers = append(headers, http.Header{"Authorization": {value}})
	}
	return append(headers,
		http.Header{"Dpop": {jwt(`{"typ":"dpop+jwt","alg":"ES256","jwk":{"kty":"EC","x":1}}`, `{"htu":1}`)}},
		http.Header{"Cookie": {"idmagic_session=%zz; idmagic_csrf=\"; __Host-idmagic_session=" + strings.Repeat("a", 5_000)}},
		http.Header{"X-Forwarded-For": {"not-an-ip, \x00, 999.999.999.999"}},
		http.Header{"If-Match": {"W/\"\x00"}, "Idempotency-Key": {"\"" + strings.Repeat("a", 5_000)}},
		http.Header{"Content-Type": {"application/json; charset=\x00"}},
		http.Header{"Accept-Language": {strings.Repeat("a;q=2,", 1_000)}},
	)
}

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

func (b *lockedBuffer) take() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	defer b.buffer.Reset()
	return b.buffer.String()
}

type apiDocument struct {
	Paths      map[string]map[string]json.RawMessage `json:"paths"`
	Components struct {
		Schemas    map[string]map[string]any `json:"schemas"`
		Parameters map[string]apiParameter   `json:"parameters"`
	} `json:"components"`
}

type apiParameter struct {
	Ref  string `json:"$ref"`
	Name string `json:"name"`
	In   string `json:"in"`
}

type apiOperation struct {
	Parameters  []apiParameter `json:"parameters"`
	RequestBody struct {
		Content map[string]struct {
			Schema map[string]any `json:"schema"`
		} `json:"content"`
	} `json:"requestBody"`
}

// plausibleText は、項目の名前から、形式の検証を通りそうな文字列を選ぶ。
func plausibleText(name string) string {
	switch name = strings.ToLower(name); {
	case strings.Contains(name, "password"):
		return "sweep-password-1234"
	case strings.Contains(name, "email"):
		return "sweep@example.com"
	case strings.Contains(name, "uri"), strings.Contains(name, "url"), strings.Contains(name, "issuer"),
		strings.Contains(name, "endpoint"), strings.Contains(name, "audience"):
		return "https://sweep.example.com/x"
	case strings.Contains(name, "domain"):
		return "sweep.example.com"
	case strings.HasSuffix(name, "_at"):
		return "2030-01-01T00:00:00Z"
	case strings.HasSuffix(name, "_id"), name == "sub":
		return "00000000-0000-4000-8000-000000000101"
	default:
		return "a"
	}
}

// sample は、宣言に沿った値を一つ組み立てる。text は文字列の項目の値を、項目の名前から選ぶ。
func (d *apiDocument) sample(schema map[string]any, name string, text func(string) string, depth int) any {
	if depth > 6 {
		return nil
	}
	if ref, ok := schema["$ref"].(string); ok {
		return d.sample(d.Components.Schemas[ref[strings.LastIndex(ref, "/")+1:]], name, text, depth+1)
	}
	if values, ok := schema["enum"].([]any); ok && len(values) > 0 {
		return values[0]
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		if choices, ok := schema[key].([]any); ok && len(choices) > 0 {
			choice, _ := choices[0].(map[string]any)
			return d.sample(choice, name, text, depth+1)
		}
	}
	object := map[string]any{}
	if parts, ok := schema["allOf"].([]any); ok {
		for _, part := range parts {
			child, _ := part.(map[string]any)
			sampled := d.sample(child, name, text, depth+1)
			if fields, ok := sampled.(map[string]any); ok {
				maps.Copy(object, fields)
			} else if len(parts) == 1 {
				return sampled
			}
		}
	}
	switch schema["type"] {
	case "string":
		return text(name)
	case "integer", "number":
		return 1
	case "boolean":
		return true
	case "array":
		items, _ := schema["items"].(map[string]any)
		return []any{d.sample(items, name, text, depth+1)}
	}
	properties, _ := schema["properties"].(map[string]any)
	for field, property := range properties {
		child, _ := property.(map[string]any)
		object[field] = d.sample(child, field, text, depth+1)
	}
	return object
}

// withEmptyArrays は、値の中の配列をすべて空にする。
func withEmptyArrays(value any) any {
	switch typed := value.(type) {
	case []any:
		return []any{}
	case map[string]any:
		out := make(map[string]any, len(typed))
		for name, child := range typed {
			out[name] = withEmptyArrays(child)
		}
		return out
	}
	return value
}

// mutations は、値の中の一か所だけを壊した JSON の一覧を返す。
func mutations(value any) []string {
	encode := func(text string) string {
		data, err := json.Marshal(text)
		if err != nil {
			return `""`
		}
		return string(data)
	}
	out := slices.Clone(badJSON)
	for _, text := range badTexts {
		out = append(out, encode(text))
	}
	switch typed := value.(type) {
	case map[string]any:
		for name, child := range typed {
			for _, mutated := range mutations(child) {
				copied := maps.Clone(typed)
				copied[name] = json.RawMessage(mutated)
				if data, err := json.Marshal(copied); err == nil {
					out = append(out, string(data))
				} else {
					// 上限を超える数値や深い入れ子は Marshal できないので、手で組み立てる。
					out = append(out, `{`+encode(name)+`:`+mutated+`}`)
				}
			}
		}
	case []any:
		if len(typed) > 0 {
			for _, mutated := range mutations(typed[0]) {
				out = append(out, `[`+mutated+`]`)
			}
		}
	}
	return out
}

type inputProbe struct {
	query, contentType, body string
	header                   http.Header
}

// probes は一つの操作へ送る要求の一覧を組み立てる。
func (d *apiDocument) probes(method string, operation apiOperation) []inputProbe {
	const jsonType, formType = "application/json", "application/x-www-form-urlencoded"
	var queryNames []string
	for _, parameter := range operation.Parameters {
		if parameter.Ref != "" {
			parameter = d.Components.Parameters[parameter.Ref[strings.LastIndex(parameter.Ref, "/")+1:]]
		}
		if parameter.In == "query" {
			queryNames = append(queryNames, parameter.Name)
		}
	}
	// 何も宣言しない経路にも、本文、クエリ、ヘッダーの不正な値は届く。
	out := []inputProbe{{}, {query: "a=%zz&%00=%ff"}, {contentType: jsonType, body: "{"}, {contentType: formType, body: "a=%zz&%ff=%00"}}
	for _, name := range queryNames {
		for _, text := range slices.Concat(badTexts, badEncodedTexts()) {
			out = append(out, inputProbe{query: url.Values{name: {text}}.Encode()})
		}
		out = append(out, inputProbe{query: name + "=a&" + name + "=b"}, inputProbe{query: name + "[]=1"})
	}
	for _, header := range badHeaders() {
		out = append(out, inputProbe{header: header, contentType: formType, body: "grant_type=client_credentials"})
	}
	if method == http.MethodGet {
		return out
	}
	for mediaType, content := range operation.RequestBody.Content {
		switch {
		case strings.Contains(mediaType, "json"):
			// 最短の値は手前の拒否を、形式に合う値はその先の検証を通る。
			// 配列を空にした値は、配列の要素の拒否より後の検証を通る。
			plausible := d.sample(content.Schema, "", plausibleText, 0)
			bodies := slices.Concat(
				mutations(d.sample(content.Schema, "", func(string) string { return "a" }, 0)),
				mutations(plausible),
				mutations(withEmptyArrays(plausible)),
			)
			slices.Sort(bodies)
			for _, body := range slices.Compact(bodies) {
				out = append(out, inputProbe{contentType: mediaType, body: body})
			}
		case mediaType == formType:
			fields, _ := d.sample(content.Schema, "", plausibleText, 0).(map[string]any)
			base := url.Values{}
			for name := range fields {
				base.Set(name, plausibleText(name))
			}
			client := http.Header{"Authorization": {"Basic " + base64.StdEncoding.EncodeToString([]byte(sweepClientID+":"+sweepClientSecret))}}
			for name := range fields {
				for _, text := range slices.Concat(badTexts, badEncodedTexts()) {
					values := maps.Clone(base)
					values.Set(name, text)
					out = append(out, inputProbe{contentType: formType, body: values.Encode()},
						inputProbe{header: client, contentType: formType, body: values.Encode()})
				}
				out = append(out, inputProbe{contentType: formType, body: base.Encode() + "&" + url.QueryEscape(name) + "=b"})
			}
		default:
			// アップロードとプロトコルの本文は、宣言された媒体型で壊れた中身を送る。
			contentType := mediaType
			if mediaType == "multipart/form-data" {
				contentType += "; boundary=b"
			}
			part := "--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"../\x00.png\"\r\nContent-Type: image/png\r\n\r\n"
			for _, body := range []string{
				"", "\x00\xff\xfe", "a,b\n\"c", "a,a\n1,2,3\n", "\xef\xbb\xbfusername\n\x00\n", "<a><b></a>",
				`<?xml version="1.0"?><!DOCTYPE a [<!ENTITY e "e">]><a>&e;</a>`, "a.b.c", strings.Repeat("<a>", 10_000),
				part + "not-an-image\r\n--b--\r\n", part + "\x89PNG\r\n\x1a\n", "--b--\r\n",
			} {
				out = append(out, inputProbe{contentType: contentType, body: body})
			}
		}
	}
	return out
}

const (
	sweepIssuer       = "http://idp.test"
	sweepClientID     = "00000000-0000-4000-8000-000000000201"
	sweepClientSecret = "sweep-client-secret-0123456789"
)

// sweepTarget は、本番の組み立てで建てたサーバーと、認証を通るための資格情報である。
type sweepTarget struct {
	echo    *echo.Echo
	log     *lockedBuffer
	session func() *http.Cookie
	restore func()
	scim    string
}

// request は、管理者のセッション、CSRF、Origin をそろえた要求を組み立てる。SCIM の経路は API トークンで認証する。
func (s sweepTarget) request(method, path string, p inputProbe, session *http.Cookie, key int) *http.Request {
	req := httptest.NewRequest(method, "/", strings.NewReader(p.body))
	// httptest.NewRequest は不正なパスで panic するので、URL は組み立て直す。
	req.URL = &url.URL{Path: path, RawQuery: p.query}
	if p.contentType != "" {
		req.Header.Set("Content-Type", p.contentType)
	}
	// 同じキーで本文を変えると、冪等の受付がハンドラーの手前で拒否する。
	req.Header.Set("Idempotency-Key", fmt.Sprintf(`"sweep-%d"`, key))
	switch {
	case p.header != nil:
		maps.Copy(req.Header, p.header)
	case strings.Contains(path, "/scim/"):
		req.Header.Set("Authorization", "Bearer "+s.scim)
	default:
		req.AddCookie(session)
		req.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: "csrf"})
		req.Header.Set(support.CSRFHeader, "csrf")
		req.Header.Set("Origin", sweepIssuer)
	}
	return req
}

// fixtureBodies は、項目どうしの制約があり、宣言から組み立てた値では作れないリソースの本文である。
// 経路の一覧ではなく、配下の経路へ深く届かせるための準備である。
var fixtureBodies = map[string]string{
	"/realms/default/api/admin/v1/users":        `{"preferred_username":"sweep-user","password":"sweep-password-1234","email_verified":false,"roles":[]}`,
	"/realms/default/api/admin/v1/applications": `{"name":"sweep-app","type":"weblink","launch_url":"https://sweep.example.com/x"}`,
	"/realms/default/api/admin/v1/agents":       `{"name":"sweep-agent","kind":"autonomous","owner_user_id":"00000000-0000-4000-8000-000000000101"}`,
}

// createdID は、作成の応答から、作ったリソースの識別子を取り出す。応答が一段包まれていても読む。
func createdID(body []byte) string {
	var fields map[string]any
	if json.Unmarshal(body, &fields) != nil {
		return ""
	}
	for _, key := range []string{"id", "sub", "client_id"} {
		if id, ok := fields[key].(string); ok {
			return id
		}
	}
	for _, key := range slices.Sorted(maps.Keys(fields)) {
		if id, ok := fields[key].(string); ok && strings.HasSuffix(key, "_id") && key != "tenant_id" {
			return id
		}
		if nested, ok := fields[key].(map[string]any); ok {
			if data, err := json.Marshal(nested); err == nil && createdID(data) != "" {
				return createdID(data)
			}
		}
	}
	return ""
}

// newSweepTarget は、Run と同じ順で設定の読み込み、依存の組み立て、サーバーの組み立てを行う。
// 流量制限と入場制御は、検査の要求がハンドラーの手前で止まらないように緩める。
func newSweepTarget(t *testing.T) sweepTarget {
	t.Helper()
	settings := map[string]string{
		"DATABASE_URL": pgtest.NewDatabase(t).Config().ConnString(), "ISSUER": sweepIssuer, "KEY_PROVIDER": "local",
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
	log := &lockedBuffer{}
	logger := logging.New(log, slog.LevelError, "sweep", "test")
	previous := logging.Default()
	logging.SetDefault(logger)
	t.Cleanup(func() { logging.SetDefault(previous) })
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
	// 同じ経路へ繰り返し送るので、ジョブの上限に先に当たらないようにする。
	unlimited := 1_000_000
	if err := deps.Tenancy.QuotaRepo.SetQuota(t.Context(), tenant.ID, &tenancydomain.TenantQuota{ActiveJobs: &unlimited}); err != nil {
		t.Fatal(err)
	}
	// クライアント認証の先にある検証まで、フォームの不正な値を届かせる。
	secretHash := oauthdomain.HashClientSecret(sweepClientSecret)
	if err := deps.OAuth2.ClientRepo.Save(t.Context(), &oauthdomain.OAuth2Client{
		TenantID: tenant.ID, ClientID: sweepClientID, ClientSecretHash: &secretHash, ClientType: spec.ClientConfidential,
		RedirectURIs: []string{sweepIssuer + "/callback"}, ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode},
		GrantTypes: []spec.GrantType{
			spec.GrantAuthorizationCode, spec.GrantRefreshToken, spec.GrantClientCredentials,
			spec.GrantDeviceCode, spec.GrantTokenExchange, spec.GrantJWTBearer, spec.GrantCiba,
		},
		TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic, Scope: "openid profile",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, FapiProfile: oauthdomain.FapiNone,
		CreatedAt: pgtest.Now(), UpdatedAt: pgtest.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	now := pgtest.Now()
	admin := &userdomain.User{
		ID: "00000000-0000-4000-8000-000000000101", TenantID: tenant.ID, PreferredUsername: "admin",
		PasswordHash: hash, Roles: []string{"admin", "system_admin"},
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
		CreatedAt: now, UpdatedAt: now,
	}
	restore := func() {
		if err := deps.Tenancy.TenantRepo.Save(t.Context(), tenant); err != nil {
			t.Fatal(err)
		}
		if err := deps.IdManagement.UserRepo.Save(t.Context(), admin); err != nil {
			t.Fatal(err)
		}
	}
	restore()
	scim, _, err := apitoken.New(deps.ApiTokens.Repo,
		apitoken.WithTokenIssuer(deps.ApiTokens.TokenIssuer),
		apitoken.WithTokenIntrospector(deps.ApiTokens.TokenIntrospector),
	).Issue(ctx, tenant.ID, admin.ID, "sweep", apitokendomain.Scopes{
		apitokendomain.ScopeScimUsersRead, apitokendomain.ScopeScimUsersWrite,
		apitokendomain.ScopeScimGroupsRead, apitokendomain.ScopeScimGroupsWrite,
	}.Strings(), 1, "")
	if err != nil {
		t.Fatal(err)
	}
	return sweepTarget{
		echo: server.echo, log: log, restore: restore, scim: scim,
		session: func() *http.Cookie {
			// 制御面の操作は、MFA で成立した直近の認証を求める。
			session, err := deps.Authentication.SessionManager.Create(ctx, admin.ID, []string{"pwd", "otp"}, time.Now().UTC())
			if err != nil {
				t.Fatal(err)
			}
			return &http.Cookie{Name: authentication.SessionCookie, Value: session.SessionID}
		},
	}
}

func TestInvalidInputNeverCausesServerErrors(t *testing.T) {
	data, err := os.ReadFile("../../../spec/idmagic/generated/openapi/idmagic.openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var document apiDocument
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	parameter := regexp.MustCompile(`:[^/]+|\{[^/}]+\}|\*`)
	normalize := func(path string) string {
		path = parameter.ReplaceAllString(strings.TrimPrefix(path, "/realms/:tenant_id"), "{}")
		return strings.TrimPrefix(path, "/realms/{}")
	}
	operations := map[string]apiOperation{}
	for path, methods := range document.Paths {
		for method, raw := range methods {
			var operation apiOperation
			if json.Unmarshal(raw, &operation) == nil {
				operations[strings.ToUpper(method)+" "+normalize(path)] = operation
			}
		}
	}

	target := newSweepTarget(t)

	sent, covered := 0, 0
	// コレクションへ先に一件ずつ作り、配下の経路が存在するリソースの先まで届くようにする。
	// 作れないコレクションがあっても、存在しない ID で送る検査は残る。
	existing := map[string]string{}
	for _, route := range target.echo.Router().Routes() {
		path := strings.Replace(route.Path, ":tenant_id", "default", 1)
		operation := operations[route.Method+" "+normalize(route.Path)]
		content, ok := operation.RequestBody.Content["application/json"]
		if route.Method != http.MethodPost || !ok || parameter.MatchString(path) {
			continue
		}
		body, err := json.Marshal(document.sample(content.Schema, "", plausibleText, 0))
		if err != nil {
			t.Fatal(err)
		}
		fixture, required := fixtureBodies[path]
		if required {
			body = []byte(fixture)
		}
		sent++
		rec := httptest.NewRecorder()
		target.echo.ServeHTTP(rec, target.request(route.Method, path,
			inputProbe{contentType: "application/json", body: string(body)}, target.session(), sent))
		if rec.Code < http.StatusBadRequest {
			if id := createdID(rec.Body.Bytes()); id != "" {
				existing[path] = id
			}
		}
		if required && existing[path] == "" {
			t.Fatalf("fixture %s status=%d response=%.300s", path, rec.Code, rec.Body.String())
		}
	}
	for _, route := range target.echo.Router().Routes() {
		if route.Method == echo.RouteNotFound {
			continue
		}
		operation, declared := operations[route.Method+" "+normalize(route.Path)]
		if declared {
			covered++
		}
		t.Run(route.Method+" "+route.Path, func(t *testing.T) {
			// 本文のない要求は、管理者自身を無効にしたりセッションを失効させたりできるので、経路ごとに戻す。
			target.restore()
			session := target.session()
			// 一つの経路に原因が複数あれば、まとめて報告する。同じ原因は一度だけ出す。
			reported := map[string]bool{}
			base := strings.Replace(route.Path, ":tenant_id", "default", 1)
			send := func(path string, p inputProbe) {
				sent++
				req := target.request(route.Method, path, p, session, sent)
				rec := httptest.NewRecorder()
				target.log.take()
				target.echo.ServeHTTP(rec, req)
				if rec.Code == http.StatusUnauthorized && p.header == nil {
					session = target.session()
				}
				// panic は回復のミドルウェアが 500 にし、位置を記録に残す。429 は、入力が検査に届いていない。
				if rec.Code >= http.StatusInternalServerError || rec.Code == http.StatusTooManyRequests {
					log := target.log.take()
					cause := fmt.Sprint(rec.Code, logCause.FindString(log))
					if !reported[cause] {
						reported[cause] = true
						t.Errorf("status=%d path=%.200q query=%.200q header=%.200q body=%.300q cause=%s at=%v",
							rec.Code, path, p.query, p.header, p.body, cause, productFrame.FindAllString(log, 8))
					}
				}
			}
			for _, value := range []string{"not-a-uuid", "\x00", "\xff", "..", "a/b", strings.Repeat("a", 5_000)} {
				if parameter.MatchString(base) {
					send(parameter.ReplaceAllLiteralString(base, value), inputProbe{contentType: "application/json", body: "{}"})
				}
			}
			paths := []string{parameter.ReplaceAllLiteralString(base, "00000000-0000-4000-8000-000000000999")}
			if at := parameter.FindStringIndex(base); at != nil {
				if id, ok := existing[strings.TrimSuffix(base[:at[0]], "/")]; ok {
					first := base[:at[0]] + id + base[at[1]:]
					paths = append(paths, parameter.ReplaceAllLiteralString(first, "00000000-0000-4000-8000-000000000999"))
				}
			}
			for _, path := range paths {
				for _, p := range document.probes(route.Method, operation) {
					send(path, p)
				}
			}
		})
	}
	// 経路や契約の読み方が変わって送らなくなったことを、成功と取り違えない。
	if covered < 400 || sent < 5_000 {
		t.Logf("covered=%d sent=%d", covered, sent)
		if !t.Failed() {
			t.Fatalf("covered=%d sent=%d, want every declared operation", covered, sent)
		}
	}
}
