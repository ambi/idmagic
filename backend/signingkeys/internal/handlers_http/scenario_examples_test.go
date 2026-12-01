package handlers_http_test

// SigningKeys が宣言する具体例のうち、管理 API と JWKS から観測できるものを、製品と同じ
// `server_http.Register` の組み立てで観測する。
//
// ローテーションと無効化の効果は、応答ではなく `/jwks` と鍵ストアの現在の鍵から読み直す。拒否を
// 返しながらローテーションだけ済ませる実装は、応答だけを読むテストを通ってしまう。

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	auditports "github.com/ambi/idmagic/backend/audit/ports"
	"github.com/ambi/idmagic/backend/authentication"
	"github.com/ambi/idmagic/backend/idmanagement"

	apitokendomain "github.com/ambi/idmagic/backend/apitoken/domain"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	stack "github.com/ambi/idmagic/backend/shared/http/testing_stack"
	"github.com/ambi/idmagic/backend/shared/spec"
	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	signinghttp "github.com/ambi/idmagic/backend/signingkeys/internal/handlers_http"
	signingusecases "github.com/ambi/idmagic/backend/signingkeys/internal/usecases"
	signingports "github.com/ambi/idmagic/backend/signingkeys/ports"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

const (
	realm          = tenancydomain.DefaultRealm
	adminKeysPath  = "/realms/" + realm + "/api/admin/v1/keys"
	rotatePath     = adminKeysPath + "/rotate"
	csrfTokenValue = "csrf-token-for-examples"
)

func newExampleStack(t *testing.T) *stack.Stack {
	t.Helper()
	return stack.New(t, stack.WithAuthorizationCodeFlow(), stack.WithApiTokens())
}

// sessionClient はログインセッションを持つブラウザーとして管理 API を呼ぶ。
// Origin と CSRF の二重送信は成立させておき、拒否があれば認証と認可によるものだけにする。
type sessionClient struct {
	s         *stack.Stack
	sessionID string
}

func signedInAdmin(t *testing.T, s *stack.Stack) sessionClient {
	t.Helper()
	authn, err := s.Sessions.Create(s.RealmContext(t, realm), stack.AdminUserID, []string{"pwd", "otp"}, time.Now().UTC())
	if err != nil || authn == nil || authn.SessionID == "" {
		t.Fatalf("create admin session: authn=%+v err=%v", authn, err)
	}
	return sessionClient{s: s, sessionID: authn.SessionID}
}

func (c sessionClient) post(t *testing.T, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	request := newRequest(t, http.MethodPost, path, body)
	request.Header.Set("Origin", stack.Issuer)
	request.Header.Set(support.CSRFHeader, csrfTokenValue)
	request.AddCookie(&http.Cookie{Name: authentication.SessionCookie, Value: c.sessionID})
	request.AddCookie(&http.Cookie{Name: support.CSRFCookie, Value: csrfTokenValue})
	recorder := httptest.NewRecorder()
	c.s.Echo.ServeHTTP(recorder, request)
	return recorder
}

func bearerPost(t *testing.T, s *stack.Stack, path, token string) *httptest.ResponseRecorder {
	t.Helper()
	request := newRequest(t, http.MethodPost, path, "")
	request.Header.Set("Authorization", "Bearer "+token)
	recorder := httptest.NewRecorder()
	s.Echo.ServeHTTP(recorder, request)
	return recorder
}

func newRequest(t *testing.T, method, path, body string) *http.Request {
	t.Helper()
	request := httptest.NewRequestWithContext(t.Context(), method, stack.Issuer+path, bytes.NewReader([]byte(body)))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	return request
}

// jwksKids は `/realms/<realm>/jwks` が公開している kid の集合を返す。
func jwksKids(t *testing.T, s *stack.Stack, jwksRealm string) []string {
	t.Helper()
	recorder := httptest.NewRecorder()
	s.Echo.ServeHTTP(recorder, newRequest(t, http.MethodGet, "/realms/"+jwksRealm+"/jwks", ""))
	if recorder.Code != http.StatusOK {
		t.Fatalf("jwks %s status=%d body=%s", jwksRealm, recorder.Code, recorder.Body.String())
	}
	var body struct {
		Keys []struct {
			Kid string `json:"kid"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode jwks: %v", err)
	}
	kids := make([]string, 0, len(body.Keys))
	for _, key := range body.Keys {
		kids = append(kids, key.Kid)
	}
	return kids
}

func activeKid(t *testing.T, s *stack.Stack, keyRealm string, usage signingdomain.KeyUsage) string {
	t.Helper()
	key, err := s.KeyStore.GetActiveKey(signingports.WithKeyUsage(s.RealmContext(t, keyRealm), usage), time.Now().UTC())
	if err != nil || key == nil {
		t.Fatalf("active %s key of %s: key=%v err=%v", usage, keyRealm, key, err)
	}
	return key.Kid
}

func decodeRotation(t *testing.T, recorder *httptest.ResponseRecorder) signinghttp.AdminRotateKeyResponse {
	t.Helper()
	if recorder.Code != http.StatusOK {
		t.Fatalf("rotate status=%d body=%s, want 200", recorder.Code, recorder.Body.String())
	}
	var rotation signinghttp.AdminRotateKeyResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &rotation); err != nil {
		t.Fatalf("decode rotation: %v", err)
	}
	assertPublicKeyMetadata(t, rotation.Next, rotation.Next.Kid)
	if rotation.Previous != nil {
		assertPublicKeyMetadata(t, *rotation.Previous, rotation.Previous.Kid)
	}
	return rotation
}

func assertPublicKeyMetadata(t *testing.T, key signinghttp.AdminKeyResponse, kid string) {
	t.Helper()
	if kid == "" || key.Kid != kid || key.Alg != "PS256" || key.CreatedAt.IsZero() || key.PublicJWK["kid"] != kid || key.PublicJWK["kty"] != "RSA" {
		t.Fatalf("key=%+v, want %q PS256 public RSA key metadata", key, kid)
	}
	for _, private := range []string{"d", "p", "q", "dp", "dq", "qi"} {
		if _, present := key.PublicJWK[private]; present {
			t.Fatalf("public JWK contains private field %q", private)
		}
	}
}

func problemType(t *testing.T, recorder *httptest.ResponseRecorder) string {
	t.Helper()
	var problem support.Problem
	if err := json.Unmarshal(recorder.Body.Bytes(), &problem); err != nil {
		t.Fatalf("decode problem: %v; body=%s", err, recorder.Body.String())
	}
	return problem.Type
}

// rotatedTenant は管理者のセッションで 1 回ローテートし、現在の鍵 K2 と、JWKS に残る検証用鍵 K1 を返す。
func rotatedTenant(t *testing.T, s *stack.Stack) (admin sessionClient, k1, k2 string) {
	t.Helper()
	k1 = activeKid(t, s, realm, signingdomain.KeyUsageSigning)
	admin = signedInAdmin(t, s)
	rotation := decodeRotation(t, admin.post(t, rotatePath, ""))
	return admin, k1, rotation.Next.Kid
}

//spec:covers EX-SIGNINGKEYS-001-01: admin のログインセッションでローテートすると応答の next が新しい有効鍵として鍵ストアの現在の鍵になり、previous がローテーション前の kid を指し、/jwks には旧 kid と新 kid の両方が載る。
//verify:operation RotateTenantSigningKey: 管理者の POST の 200 本文に新旧の公開鍵メタデータを返し、現在の鍵と JWKS の重複期間を照合する。
func TestAdministratorRotationKeepsThePreviousKidOnTheJWKS(t *testing.T) {
	s := newExampleStack(t)
	kidOld := activeKid(t, s, realm, signingdomain.KeyUsageSigning)

	rotation := decodeRotation(t, signedInAdmin(t, s).post(t, rotatePath, ""))

	kidNew := rotation.Next.Kid
	if kidNew == kidOld || !rotation.Next.Active {
		t.Fatalf("next = %+v, want a new active key distinct from %q", rotation.Next, kidOld)
	}
	if rotation.Previous == nil || rotation.Previous.Kid != kidOld || rotation.Previous.Active {
		t.Fatalf("previous = %+v, want the inactive %q", rotation.Previous, kidOld)
	}
	if current := activeKid(t, s, realm, signingdomain.KeyUsageSigning); current != kidNew {
		t.Fatalf("active kid = %q, want the rotated %q", current, kidNew)
	}
	if kids := jwksKids(t, s, realm); !slices.Contains(kids, kidOld) || !slices.Contains(kids, kidNew) {
		t.Fatalf("jwks kids = %v, want both %q and %q", kids, kidOld, kidNew)
	}
}

//spec:covers EX-SIGNINGKEYS-002-01: expires_at を過ぎた検証用鍵に、スケジューラーが呼ぶのと同じアーカイブのユースケースを実行すると、/jwks からその kid が消えて現在の鍵だけが残り、SigningKeyArchived がその kid と retiredAt、expiresAt、disposedAt を記録する。
func TestArchivingAnExpiredVerifyingKeyRemovesItFromTheJWKS(t *testing.T) {
	s := newExampleStack(t)
	ctx := s.RealmContext(t, realm)
	kidOld := activeKid(t, s, realm, signingdomain.KeyUsageSigning)
	now := time.Now().UTC()
	retiredAt := now.Add(-8 * 24 * time.Hour)
	const grace = 7 * 24 * time.Hour
	current, err := s.KeyStore.Rotate(ctx, retiredAt, grace)
	if err != nil {
		t.Fatalf("rotate: %v", err)
	}

	var events []spec.DomainEvent
	archived, err := signingusecases.ArchiveExpiredSigningKeys(ctx, signingusecases.ArchiveExpiredSigningKeysDeps{
		KeyStore: s.KeyStore,
		Emit:     func(event spec.DomainEvent) { events = append(events, event) },
	}, now)
	if err != nil {
		t.Fatalf("archive: %v", err)
	}
	if len(archived) != 1 || archived[0].Kid != kidOld {
		t.Fatalf("archived = %+v, want only %q", archived, kidOld)
	}

	if kids := jwksKids(t, s, realm); slices.Contains(kids, kidOld) || !slices.Contains(kids, current.Kid) {
		t.Fatalf("jwks kids = %v, want %q gone and the current %q kept", kids, kidOld, current.Kid)
	}
	if len(events) != 1 {
		t.Fatalf("events = %+v, want exactly one SigningKeyArchived", events)
	}
	event, ok := events[0].(*signingdomain.SigningKeyArchived)
	if !ok {
		t.Fatalf("event = %T, want *SigningKeyArchived", events[0])
	}
	wantExpiry := retiredAt.Add(grace)
	if event.Kid != kidOld || event.RetiredAt == nil || !event.RetiredAt.Equal(retiredAt) ||
		event.ExpiresAt == nil || !event.ExpiresAt.Equal(wantExpiry) || !event.DisposedAt.Equal(now) {
		t.Fatalf("event = %+v, want kid %q retiredAt %v expiresAt %v disposedAt %v", event, kidOld, retiredAt, wantExpiry, now)
	}
}

//spec:covers EX-SIGNINGKEYS-004-01: 両テナントが鍵を持つ状態で default テナントの管理者がローテートすると、default の /jwks は自テナントの kid だけを載せ、acme の kid を載せない。acme の /jwks も同様に default の kid を載せない。
func TestTenantJwksCarryOnlyTheirOwnKids(t *testing.T) {
	s := newExampleStack(t)
	otherKid := activeKid(t, s, stack.OtherRealm, signingdomain.KeyUsageSigning)
	_, k1, k2 := rotatedTenant(t, s)

	ownKids := jwksKids(t, s, realm)
	if !slices.Contains(ownKids, k1) || !slices.Contains(ownKids, k2) || slices.Contains(ownKids, otherKid) {
		t.Fatalf("%s jwks = %v, want %q and %q without %s's %q", realm, ownKids, k1, k2, stack.OtherRealm, otherKid)
	}
	otherKids := jwksKids(t, s, stack.OtherRealm)
	if !slices.Contains(otherKids, otherKid) || slices.Contains(otherKids, k1) || slices.Contains(otherKids, k2) {
		t.Fatalf("%s jwks = %v, want only its own %q", stack.OtherRealm, otherKids, otherKid)
	}
}

//spec:covers REQ-SIGNINGKEYS-010, EX-SIGNINGKEYS-010-01: 無効化した鍵を保持して公開から除き、契約の項目名でイベントを一度だけ発行する。
//verify:operation DisableTenantKey: 無効化の 200 本文は対象の公開鍵メタデータと active=false を返し、JWKS からだけ対象を除く。
func TestAdministratorDisablesTheVerifyingKey(t *testing.T) {
	s := stack.New(t, stack.WithAuthorizationCodeFlow(), stack.WithApiTokens(), stack.WithAudit())
	admin, k1, k2 := rotatedTenant(t, s)

	disabled := admin.post(t, adminKeysPath+"/"+k1+"/disable", "")
	if disabled.Code != http.StatusOK {
		t.Fatalf("disable K1 status=%d body=%s, want 200", disabled.Code, disabled.Body.String())
	}
	var key signinghttp.AdminKeyResponse
	if err := json.Unmarshal(disabled.Body.Bytes(), &key); err != nil {
		t.Fatal(err)
	}
	assertPublicKeyMetadata(t, key, k1)
	if key.Active {
		t.Fatal("disabled key is still active in the response")
	}
	if kids := jwksKids(t, s, realm); slices.Contains(kids, k1) || !slices.Contains(kids, k2) {
		t.Fatalf("jwks kids = %v, want %q gone and %q kept", kids, k1, k2)
	}
	if current := activeKid(t, s, realm, signingdomain.KeyUsageSigning); current != k2 {
		t.Fatalf("active kid = %q, want %q to stay current", current, k2)
	}
	s.Events.AssertEmitted(t, "SigningKeyDisabled")
	ctx := s.RealmContext(t, realm)
	stored, err := s.KeyStore.FindByKID(ctx, k1)
	if err != nil || stored == nil || stored.ArchivedAt == nil {
		t.Fatalf("disabled key material missing: %v %+v", err, stored)
	}
	if repeated := admin.post(t, adminKeysPath+"/"+k1+"/disable", ""); repeated.Code != http.StatusOK {
		t.Fatalf("repeated disable: %d %s", repeated.Code, repeated.Body.String())
	}
	if refused := admin.post(t, adminKeysPath+"/"+k2+"/disable", ""); refused.Code != http.StatusBadRequest || problemType(t, refused) != "urn:idmagic:error:invalid_request" {
		t.Fatalf("active disable: %d %s", refused.Code, refused.Body.String())
	}
	if missing := admin.post(t, adminKeysPath+"/unknown/disable", ""); missing.Code != http.StatusNotFound || problemType(t, missing) != "urn:idmagic:error:key_not_found" {
		t.Fatalf("missing disable: %d %s", missing.Code, missing.Body.String())
	}
	count := 0
	for _, event := range s.Events.All() {
		if event.EventType() != "SigningKeyDisabled" {
			continue
		}
		count++
		wire, err := spec.MarshalDomainEvent(event)
		if err != nil {
			t.Fatal(err)
		}
		var payload map[string]any
		if err := json.Unmarshal(wire, &payload); err != nil {
			t.Fatal(err)
		}
		if len(payload) != 4 || payload["type"] != "SigningKeyDisabled" || payload["tenantId"] != stored.TenantID || payload["kid"] != k1 || payload["occurredAt"] != stored.ArchivedAt.UTC().Format(time.RFC3339Nano) {
			t.Fatalf("disabled event wire: %s", wire)
		}
	}
	if count != 1 {
		t.Fatalf("disabled events = %d, want 1", count)
	}
	records, err := s.AuditEvents.List(ctx, auditports.AuditEventQuery{TenantID: stored.TenantID, Type: "SigningKeyDisabled", Limit: 10})
	if err != nil || len(records) != 1 {
		t.Fatalf("audit records: %v %+v", err, records)
	}
	if records[0].Payload["kid"] != k1 || records[0].Payload["tenantId"] != stored.TenantID || !records[0].OccurredAt.Equal(*stored.ArchivedAt) {
		t.Fatalf("audit record = %+v", records[0])
	}
}

//spec:covers EX-SIGNINGKEYS-010-02: K1 を無効化した後に現在の署名鍵 K2 の無効化を求めると invalid_request で拒否され、K2 は現在の署名鍵として /jwks に残る。
//verify:operation DisableTenantKey: 現在の鍵の無効化は 400 invalid_request の本文を返し、署名鍵を維持する。
func TestAdministratorCannotDisableTheCurrentSigningKey(t *testing.T) {
	s := newExampleStack(t)
	admin, k1, k2 := rotatedTenant(t, s)
	if disabled := admin.post(t, adminKeysPath+"/"+k1+"/disable", ""); disabled.Code != http.StatusOK {
		t.Fatalf("disable K1 status=%d body=%s, want 200", disabled.Code, disabled.Body.String())
	}

	refused := admin.post(t, adminKeysPath+"/"+k2+"/disable", "")
	if refused.Code != http.StatusBadRequest || problemType(t, refused) != "urn:idmagic:error:invalid_request" {
		t.Fatalf("disable K2 status=%d body=%s, want 400 invalid_request", refused.Code, refused.Body.String())
	}
	if current := activeKid(t, s, realm, signingdomain.KeyUsageSigning); current != k2 {
		t.Fatalf("active kid = %q, want %q to stay current", current, k2)
	}
	if kids := jwksKids(t, s, realm); !slices.Contains(kids, k2) {
		t.Fatalf("jwks kids = %v, want %q kept", kids, k2)
	}
}

//spec:covers EX-SIGNINGKEYS-011-02: signing-keys:read だけの API アクセストークンでローテーションと無効化を求めると、どちらも signing-keys:write を WWW-Authenticate に示す insufficient_scope で拒否され、現在の鍵も /jwks の K1 も変わらず、SigningKeyRotated も出ない。
func TestReadOnlyApiTokenCannotRotateOrDisable(t *testing.T) {
	s := newExampleStack(t)
	_, k1, k2 := rotatedTenant(t, s)
	before := len(s.Events.Types())
	token, _ := s.IssueApiToken(t, realm, apitokendomain.ScopeSigningKeysRead)

	for _, path := range []string{rotatePath, adminKeysPath + "/" + k1 + "/disable"} {
		refused := bearerPost(t, s, path, token)
		if refused.Code != http.StatusForbidden || problemType(t, refused) != "urn:idmagic:error:insufficient_scope" {
			t.Fatalf("%s status=%d body=%s, want 403 insufficient_scope", path, refused.Code, refused.Body.String())
		}
		want := `Bearer error="insufficient_scope", scope="signing-keys:write"`
		if got := refused.Header().Get("WWW-Authenticate"); !strings.HasPrefix(got, want) {
			t.Fatalf("%s WWW-Authenticate = %q, want it to start with %q", path, got, want)
		}
	}
	if current := activeKid(t, s, realm, signingdomain.KeyUsageSigning); current != k2 {
		t.Fatalf("active kid = %q, want %q unchanged", current, k2)
	}
	if kids := jwksKids(t, s, realm); !slices.Contains(kids, k1) {
		t.Fatalf("jwks kids = %v, want %q kept", kids, k1)
	}
	if after := s.Events.Types()[before:]; slices.Contains(after, "SigningKeyRotated") {
		t.Fatalf("events after the refusals = %v, want no SigningKeyRotated", after)
	}
}

// usage に XmlFederationSigning を指定したローテーションは XML フェデレーション鍵だけを入れ替え、
// JWT の署名鍵には触れない。EX-SIGNINGKEYS-006-01 の入口であり、具体例の観測そのものは
// SAML のメタデータと Assertion を読む backend/saml/handlers_http が持つ。
//
//spec:covers REQ-SIGNINGKEYS-006: 準備と切り替えは重複するイベントを発行せず、切り替えから 7 日の猶予を設けること。
func TestRotationWithXmlFederationUsageRotatesOnlyTheXmlKey(t *testing.T) {
	s := newExampleStack(t)
	jwtKid := activeKid(t, s, realm, signingdomain.KeyUsageSigning)
	xmlKid := activeKid(t, s, realm, signingdomain.KeyUsageXMLFederationSigning)

	admin := signedInAdmin(t, s)
	prepared := decodeRotation(t, admin.post(t, rotatePath, `{"usage":"xml_federation_signing"}`))
	if !prepared.Next.Prepared || prepared.Next.Active || activeKid(t, s, realm, signingdomain.KeyUsageXMLFederationSigning) != xmlKid {
		t.Fatal("preparation changed the active XML key")
	}
	decodeRotation(t, admin.post(t, rotatePath, `{"usage":"xml_federation_signing"}`))
	s.Events.AssertEmitted(t, "SigningKeyPrepared")
	s.Events.AssertNotEmitted(t, "SigningKeyRotated")
	before := time.Now().UTC()
	rotation := decodeRotation(t, admin.post(t, rotatePath, `{"usage":"xml_federation_signing","action":"activate","trust_updated":true,"kid":"`+prepared.Next.Kid+`"}`))
	after := time.Now().UTC()
	decodeRotation(t, admin.post(t, rotatePath, `{"usage":"xml_federation_signing","action":"activate","trust_updated":true,"kid":"`+prepared.Next.Kid+`"}`))
	counts := map[string]int{}
	for _, event := range s.Events.All() {
		counts[event.EventType()]++
		if event, ok := event.(*signingdomain.SigningKeyRotated); ok && event.PreviousKID != xmlKid {
			t.Fatalf("rotation event has wrong previous kid: %+v", event)
		}
	}
	if counts["SigningKeyPrepared"] != 1 || counts["SigningKeyRotated"] != 1 {
		t.Fatalf("wrong event counts: %v", counts)
	}
	old, err := s.KeyStore.FindByKID(signingports.WithKeyUsage(s.RealmContext(t, realm), signingdomain.KeyUsageXMLFederationSigning), xmlKid)
	if err != nil || old.ExpiresAt == nil || old.ExpiresAt.Before(before.Add(7*24*time.Hour)) || old.ExpiresAt.After(after.Add(7*24*time.Hour)) {
		t.Fatalf("old key has the wrong grace: %v %+v", err, old)
	}

	if rotation.Previous == nil || rotation.Previous.Kid != xmlKid {
		t.Fatalf("previous = %+v, want the XML key %q", rotation.Previous, xmlKid)
	}
	if current := activeKid(t, s, realm, signingdomain.KeyUsageXMLFederationSigning); current != rotation.Next.Kid || current == xmlKid {
		t.Fatalf("active XML kid = %q, want the rotated %q", current, rotation.Next.Kid)
	}
	if current := activeKid(t, s, realm, signingdomain.KeyUsageSigning); current != jwtKid {
		t.Fatalf("active JWT kid = %q, want %q untouched", current, jwtKid)
	}
}

//spec:covers REQ-SIGNINGKEYS-006: 管理者は XML プロファイルを選んで準備済み鍵を取得と無効化ができ、他の集合の鍵は変えないこと。
//verify:operation ListAdminKeys: usage と scope_id で選んだ XML 鍵を 200 で返し、不正な組み合わせは 400 で拒否する。
//verify:operation GetAdminKey: 選択した XML 鍵の公開メタデータを返し、別のスコープの kid は 404 で拒否する。
//verify:operation DisableTenantKey: 選択した準備済み XML 鍵を無効化し、200 と準備済みでない公開メタデータを返す。
func TestAdminCanReadAndCancelPreparedXMLProfileKey(t *testing.T) {
	s := newExampleStack(t)
	admin := signedInAdmin(t, s)
	// プロファイルの作成と同じく、プロファイルのスコープの鍵の集合を先に始める。
	profileKeys := signingports.WithKeyScope(signingports.WithKeyUsage(s.RealmContext(t, realm), signingdomain.KeyUsageXMLFederationSigning), "profile")
	if _, err := s.KeyStore.Provision(profileKeys, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	prepared := decodeRotation(t, admin.post(t, rotatePath, `{"usage":"xml_federation_signing","scope_id":"profile","action":"prepare"}`))
	const query = "?usage=xml_federation_signing&scope_id=profile"
	get := func(path string) *httptest.ResponseRecorder {
		r := newRequest(t, http.MethodGet, path, "")
		r.AddCookie(&http.Cookie{Name: authentication.SessionCookie, Value: admin.sessionID})
		out := httptest.NewRecorder()
		s.Echo.ServeHTTP(out, r)
		return out
	}
	if r := get(adminKeysPath + query); r.Code != 200 || !strings.Contains(r.Body.String(), prepared.Next.Kid) {
		t.Fatalf("profile list: %d %s", r.Code, r.Body.String())
	}
	if r := get(adminKeysPath + "/" + prepared.Next.Kid + query); r.Code != 200 || !strings.Contains(r.Body.String(), `"prepared":true`) {
		t.Fatalf("profile key: %d %s", r.Code, r.Body.String())
	}
	if r := get(adminKeysPath + "/" + prepared.Next.Kid + "?usage=xml_federation_signing"); r.Code != 404 {
		t.Fatal("profile key escaped to the shared scope")
	}
	if r := get(adminKeysPath + "?usage=signing&scope_id=profile"); r.Code != 400 {
		t.Fatal("JWT profile query was accepted")
	}
	if r := admin.post(t, adminKeysPath+"/"+prepared.Next.Kid+"/disable"+query, ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"prepared":false`) {
		t.Fatalf("cancel candidate: %d %s", r.Code, r.Body.String())
	}
	if r := get(adminKeysPath + query); r.Code != 200 || strings.Contains(r.Body.String(), prepared.Next.Kid) {
		t.Fatal("cancelled candidate is still listed")
	}
}

//spec:covers REQ-SIGNINGKEYS-001: 管理者の一覧は、XML 鍵の証明書のフィンガープリントと、切り替えで退いた鍵の公開の期限を返すこと。
func TestAdminKeyListShowsXmlFingerprintAndOverlapExpiry(t *testing.T) {
	s := newExampleStack(t)
	admin := signedInAdmin(t, s)
	xmlKid := activeKid(t, s, realm, signingdomain.KeyUsageXMLFederationSigning)
	prepared := decodeRotation(t, admin.post(t, rotatePath, `{"usage":"xml_federation_signing","action":"prepare"}`))
	decodeRotation(t, admin.post(t, rotatePath, `{"usage":"xml_federation_signing","action":"activate","trust_updated":true,"kid":"`+prepared.Next.Kid+`"}`))
	old, err := s.KeyStore.FindByKID(signingports.WithKeyUsage(s.RealmContext(t, realm), signingdomain.KeyUsageXMLFederationSigning), xmlKid)
	if err != nil || old == nil || old.ExpiresAt == nil {
		t.Fatalf("old key: %v %+v", err, old)
	}

	type listed struct {
		Kid         string     `json:"kid"`
		Active      bool       `json:"active"`
		Certificate string     `json:"signing_certificate"`
		Fingerprint string     `json:"certificate_fingerprint_sha256"`
		ExpiresAt   *time.Time `json:"expires_at"`
	}
	list := func(query string) []listed {
		r := newRequest(t, http.MethodGet, adminKeysPath+query, "")
		r.AddCookie(&http.Cookie{Name: authentication.SessionCookie, Value: admin.sessionID})
		out := httptest.NewRecorder()
		s.Echo.ServeHTTP(out, r)
		var body struct{ Keys []listed }
		if out.Code != 200 || json.Unmarshal(out.Body.Bytes(), &body) != nil {
			t.Fatalf("list %s: %d %s", query, out.Code, out.Body.String())
		}
		return body.Keys
	}
	seen := map[string]listed{}
	for _, key := range list("?usage=xml_federation_signing") {
		der, err := base64.StdEncoding.DecodeString(key.Certificate)
		sum := sha256.Sum256(der)
		if err != nil || len(der) == 0 || key.Fingerprint != hex.EncodeToString(sum[:]) {
			t.Fatalf("key %s fingerprint %q does not digest its certificate", key.Kid, key.Fingerprint)
		}
		seen[key.Kid] = key
	}
	if current := seen[prepared.Next.Kid]; !current.Active || current.ExpiresAt != nil {
		t.Fatalf("active key = %+v, want no expiry", current)
	}
	if previous := seen[xmlKid]; previous.Active || previous.ExpiresAt == nil || !previous.ExpiresAt.Equal(*old.ExpiresAt) {
		t.Fatalf("previous key = %+v, want expiry %v", previous, old.ExpiresAt)
	}
	for _, key := range list("") {
		if key.Fingerprint != "" {
			t.Fatalf("JWT key %s has a certificate fingerprint", key.Kid)
		}
	}
}

// KeyUsage のどれでもない usage は invalid_request で拒否され、どちらの用途の鍵も回らない。
//
//verify:operation RotateTenantSigningKey: 不正な usage または JSON の POST は 400 invalid_request の本文を返し、両用途の鍵を維持する。
func TestRotationRefusesAnUnknownUsage(t *testing.T) {
	s := newExampleStack(t)
	jwtKid := activeKid(t, s, realm, signingdomain.KeyUsageSigning)
	xmlKid := activeKid(t, s, realm, signingdomain.KeyUsageXMLFederationSigning)

	for _, body := range []string{`{"usage":"Encryption"}`, `{"usage":1}`, `not json`} {
		refused := signedInAdmin(t, s).post(t, rotatePath, body)
		if refused.Code != http.StatusBadRequest || problemType(t, refused) != "urn:idmagic:error:invalid_request" {
			t.Fatalf("%s: status=%d body=%s, want 400 invalid_request", body, refused.Code, refused.Body.String())
		}
	}
	if current := activeKid(t, s, realm, signingdomain.KeyUsageSigning); current != jwtKid {
		t.Fatalf("active JWT kid = %q, want %q untouched", current, jwtKid)
	}
	if current := activeKid(t, s, realm, signingdomain.KeyUsageXMLFederationSigning); current != xmlKid {
		t.Fatalf("active XML kid = %q, want %q untouched", current, xmlKid)
	}
}

//verify:operation GetAdminKey: 管理者の GET は 200 の公開鍵メタデータを返し、不明な kid は 404 key_not_found の本文で拒否する。
func TestAdminKeyHTTPContract(t *testing.T) {
	s := newExampleStack(t)
	admin := signedInAdmin(t, s)
	kid := activeKid(t, s, realm, signingdomain.KeyUsageSigning)
	for _, tc := range []struct {
		name, kid string
		status    int
	}{
		{"existing", kid, http.StatusOK},
		{"missing", "missing-key", http.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := newRequest(t, http.MethodGet, adminKeysPath+"/"+tc.kid, "")
			request.AddCookie(&http.Cookie{Name: authentication.SessionCookie, Value: admin.sessionID})
			recorder := httptest.NewRecorder()
			s.Echo.ServeHTTP(recorder, request)
			if recorder.Code != tc.status {
				t.Fatalf("status=%d body=%s, want %d", recorder.Code, recorder.Body.String(), tc.status)
			}
			if tc.status == http.StatusNotFound {
				if problemType(t, recorder) != "urn:idmagic:error:key_not_found" {
					t.Fatalf("missing key body=%s", recorder.Body.String())
				}
				return
			}
			var key signinghttp.AdminKeyResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &key); err != nil {
				t.Fatal(err)
			}
			assertPublicKeyMetadata(t, key, kid)
			if !key.Active {
				t.Fatal("current key must be active")
			}
		})
	}
}

//spec:covers REQ-SYSTEM-035: 小文字の用途でローテーションし、読み戻した鍵とヘルスも小文字の用途とプロバイダーを返す。
func TestAdminKeyEnumsUseLowerSnakeCase(t *testing.T) {
	s := newExampleStack(t)
	admin := signedInAdmin(t, s)
	rotation := decodeRotation(t, admin.post(t, rotatePath, `{"usage":"signing"}`))
	if rotation.Next.Usage != "signing" {
		t.Fatalf("rotation usage=%q, want signing", rotation.Next.Usage)
	}
	request := newRequest(t, http.MethodGet, adminKeysPath+"?usage=signing", "")
	request.AddCookie(&http.Cookie{Name: authentication.SessionCookie, Value: admin.sessionID})
	recorder := httptest.NewRecorder()
	s.Echo.ServeHTTP(recorder, request)
	var body struct {
		Keys []signinghttp.AdminKeyResponse `json:"keys"`
	}
	if recorder.Code != http.StatusOK || json.Unmarshal(recorder.Body.Bytes(), &body) != nil || len(body.Keys) == 0 {
		t.Fatalf("list: status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	for _, key := range body.Keys {
		if key.Usage != "signing" {
			t.Fatalf("listed usage=%q, want signing", key.Usage)
		}
	}
	if key := activeKid(t, s, realm, signingdomain.KeyUsageSigning); key != rotation.Next.Kid {
		t.Fatalf("stored active kid=%s, want %s", key, rotation.Next.Kid)
	}
	healthServer := newHealthServer(t, s.KeyStore, idmanagement.NewMemoryModule().GroupRepo,
		healthUser("system-operator", tenancydomain.DefaultTenantID, "system_admin"))
	health := decodeHealth(t, healthServer.get(t, adminKeysPath+"/health"))[tenancydomain.DefaultTenantID]
	if health.Provider != "local" || health.Usage != "signing" || health.ActiveKid != rotation.Next.Kid {
		t.Fatalf("health=%+v, want local signing key %s", health, rotation.Next.Kid)
	}
	refused := admin.post(t, rotatePath, `{"usage":"Signing"}`)
	if refused.Code != http.StatusBadRequest {
		t.Fatalf("legacy usage: status=%d body=%s, want 400", refused.Code, refused.Body.String())
	}
	if key := activeKid(t, s, realm, signingdomain.KeyUsageSigning); key != rotation.Next.Kid {
		t.Fatalf("legacy usage changed active kid to %s", key)
	}
}

// 鍵の集合は主体の作成で始めるので、主体のないスコープのローテーションは集合を作らずに拒否する。
// 拒否だけを見ると、集合を作ってから失敗する実装を見分けられないので、拒否の後に鍵がないことも読む。
//
//spec:covers REQ-SIGNINGKEYS-001: Active の鍵を持たない用途とスコープの組のローテーションは 404 key_not_found で拒否し、鍵を作らないこと。
func TestRotationOfUnprovisionedKeySetIsRejected(t *testing.T) {
	s := newExampleStack(t)
	admin := signedInAdmin(t, s)

	refused := admin.post(t, rotatePath, `{"usage":"xml_federation_signing","scope_id":"no-such-profile","action":"rotate"}`)
	if refused.Code != http.StatusNotFound || !strings.Contains(refused.Body.String(), "key_not_found") {
		t.Fatalf("rotation of an unprovisioned set status=%d body=%s, want 404 key_not_found", refused.Code, refused.Body.String())
	}
	unprovisioned := signingports.WithKeyScope(signingports.WithKeyUsage(s.RealmContext(t, realm), signingdomain.KeyUsageXMLFederationSigning), "no-such-profile")
	if keys, err := s.KeyStore.GetAllKeys(unprovisioned); err != nil || len(keys) != 0 {
		t.Fatalf("keys after the refused rotation = %d err=%v, want none", len(keys), err)
	}
	// 対照: テナントの作成で作った集合は同じ要求で回る。
	if accepted := admin.post(t, rotatePath, `{"usage":"signing","action":"rotate"}`); accepted.Code != http.StatusOK {
		t.Fatalf("rotation of the tenant's set status=%d body=%s, want 200", accepted.Code, accepted.Body.String())
	}
}
