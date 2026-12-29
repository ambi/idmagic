package handlers_http_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const (
	realmIssuer        = exampleIssuer + "/realms/default"
	accountDisabledURI = "https://schemas.openid.net/secevent/risc/event-type/account-disabled"
	unknownEventURI    = "https://schemas.example/event-type/unknown"
	receiverEndpoint   = "https://receiver.example/events"
)

// stubTokens は、文字列からアクセストークンを引く検証器である。実際のトークンの発行と検証は
// 組み立て地点のテストが通す。
type stubTokens map[string]*support.AccessToken

func (s stubTokens) IntrospectAccessToken(_ context.Context, raw string) (*support.AccessToken, error) {
	return s[raw], nil
}

func (stubTokens) VerifyDPoPProof(context.Context, support.DPoPProof) (string, error) {
	return "", errors.New("no proof")
}

func (s *exampleStack) clientScopes(_ context.Context, tenantID, clientID string) ([]string, error) {
	if tenantID != tenancydomain.DefaultTenantID {
		return nil, nil
	}
	return s.scopes[clientID], nil
}

// allowClient は、clientID にスコープを許可し、client_credentials で得たのと同じ主体と audience の
// アクセストークンを返す。
func (s *exampleStack) allowClient(clientID string, scopes ...string) string {
	s.scopes[clientID] = scopes
	token := "token-" + clientID
	s.tokens[token] = &support.AccessToken{Subject: clientID, ClientID: clientID, Scope: strings.Join(scopes, " "), Audience: []string{realmIssuer}}
	return token
}

func (s *exampleStack) client(t *testing.T, token, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	payload := []byte{}
	switch b := body.(type) {
	case nil:
	case string:
		payload = []byte(b)
	default:
		var err error
		if payload, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, "/realms/default"+path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)
	return rec
}

func createBody(extra map[string]any) map[string]any {
	body := map[string]any{
		"events_requested": []string{sessionRevokedURI},
		"delivery":         map[string]any{"method": "urn:ietf:rfc:8935", "endpoint_url": receiverEndpoint},
	}
	for k, v := range extra {
		if v == nil {
			delete(body, k)
			continue
		}
		body[k] = v
	}
	return body
}

func decodeObject(t *testing.T, rec *httptest.ResponseRecorder, wantStatus int) map[string]any {
	t.Helper()
	var body map[string]any
	if rec.Code != wantStatus || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
		t.Fatalf("status=%d body=%s, want %d with a JSON object", rec.Code, rec.Body.String(), wantStatus)
	}
	return body
}

func assertClientProblem(t *testing.T, rec *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if rec.Code != status || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/problem+json") || !strings.Contains(rec.Body.String(), code) {
		t.Fatalf("status=%d type=%s body=%s, want %d %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), status, code)
	}
}

func (s *exampleStack) createClientStream(t *testing.T, token string) string {
	t.Helper()
	return decodeObject(t, s.client(t, token, http.MethodPost, "/ssf/stream", createBody(nil)), http.StatusCreated)["stream_id"].(string)
}

func (s *exampleStack) streamRow(t *testing.T, id string) *ssdomain.SsfStream {
	t.Helper()
	stream, err := s.streams.FindByID(t.Context(), tenancydomain.DefaultTenantID, id)
	if err != nil {
		t.Fatal(err)
	}
	return stream
}

func setPayload(t *testing.T, compact string) map[string]any {
	t.Helper()
	raw, err := base64.RawURLEncoding.DecodeString(strings.Split(compact, ".")[1])
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

//spec:covers REQ-SHAREDSIGNALS-021, EX-SHAREDSIGNALS-021-01, SSF10-METADATA: デフォルト以外のテナントの設定メタデータが、二つの URL で認証なしに同じ内容になり、issuer がそのテナントの発行者である。
//verify:operation GetSsfTransmitterConfiguration: 200 JSON は発行者と各エンドポイントと送信側の能力を返す。
//verify:operation GetSsfTransmitterPathConfiguration: 発行者のホストとパスの間に挟む URL の 200 JSON は、後に続ける URL と同じ内容を返す。
func TestTransmitterMetadataIsTheSameAtBothLocations(t *testing.T) {
	s := newExampleStack(t)
	issuer := exampleIssuer + "/realms/" + exampleOtherRealm
	want := map[string]any{
		"spec_version": "1_0", "issuer": issuer, "jwks_uri": issuer + "/jwks",
		"delivery_methods_supported": []any{"urn:ietf:rfc:8935"},
		"configuration_endpoint":     issuer + "/ssf/stream", "status_endpoint": issuer + "/ssf/status", "verification_endpoint": issuer + "/ssf/verify",
		"authorization_schemes": []any{map[string]any{"spec_urn": "urn:ietf:rfc:6749"}}, "default_subjects": "ALL",
	}
	for _, path := range []string{
		"/.well-known/ssf-configuration/realms/" + exampleOtherRealm, "/realms/" + exampleOtherRealm + "/.well-known/ssf-configuration",
	} {
		rec := httptest.NewRecorder()
		s.e.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, http.NoBody))
		if got := decodeObject(t, rec, http.StatusOK); !reflect.DeepEqual(got, want) {
			t.Fatalf("%s = %v\nwant %v", path, got, want)
		}
	}
}

type clientOperation struct {
	name, method, path string
	body               func(streamID string) any
	read               bool
}

func clientOperations() []clientOperation {
	named := func(extra map[string]any) func(string) any {
		return func(id string) any {
			body := map[string]any{"stream_id": id}
			maps.Copy(body, extra)
			return body
		}
	}
	return []clientOperation{
		{"create", http.MethodPost, "/ssf/stream", func(string) any { return createBody(nil) }, false},
		{"read", http.MethodGet, "/ssf/stream?stream_id=%s", nil, true},
		{"list", http.MethodGet, "/ssf/stream", nil, true},
		{"update", http.MethodPatch, "/ssf/stream", named(map[string]any{"description": "changed"}), false},
		{"replace", http.MethodPut, "/ssf/stream", named(createBody(nil)), false},
		{"delete", http.MethodDelete, "/ssf/stream?stream_id=%s", nil, false},
		{"read status", http.MethodGet, "/ssf/status?stream_id=%s", nil, true},
		{"update status", http.MethodPost, "/ssf/status", named(map[string]any{"status": "paused"}), false},
		{"verify", http.MethodPost, "/ssf/verify", named(nil), false},
	}
}

func (s *exampleStack) operate(t *testing.T, token, streamID string, op clientOperation) *httptest.ResponseRecorder {
	t.Helper()
	var body any
	if op.body != nil {
		body = op.body(streamID)
	}
	return s.client(t, token, op.method, strings.Replace(op.path, "%s", streamID, 1), body)
}

// 拒否された要求がストリームも配送も変えないことを、行の全体の比較で見る。
//
//spec:covers REQ-SHAREDSIGNALS-022, EX-SHAREDSIGNALS-022-02, CAEPINTEROP-SCOPES: 資格情報のない要求と、利用者のトークンや audience の違うトークンを 401、スコープの足りないトークンと許可を外したクライアントを 403 で拒否し、参照だけの許可では参照だけを受け付け、何も変えない。
//verify:operation CreateSsfStreamConfiguration: 401 と 403 の Problem Details と Bearer のチャレンジ
//verify:operation ReadSsfStreamConfiguration: 401 と 403 の Problem Details と Bearer のチャレンジ
//verify:operation UpdateSsfStreamConfiguration: 401 と 403 の Problem Details と Bearer のチャレンジ
//verify:operation ReplaceSsfStreamConfiguration: 401 と 403 の Problem Details と Bearer のチャレンジ
//verify:operation DeleteSsfStreamConfiguration: 401 と 403 の Problem Details と Bearer のチャレンジ
//verify:operation ReadSsfStreamStatus: 401 と 403 の Problem Details と Bearer のチャレンジ
//verify:operation UpdateSsfStreamStatus: 401 と 403 の Problem Details と Bearer のチャレンジ
//verify:operation VerifySsfStream: 401 と 403 の Problem Details と Bearer のチャレンジ
func TestClientStreamAuthorization(t *testing.T) {
	for _, op := range clientOperations() {
		t.Run(op.name, func(t *testing.T) {
			s := newExampleStack(t)
			streamID := s.createClientStream(t, s.allowClient("C1", ssdomain.ScopeManage))
			before := *s.streamRow(t, streamID)
			token := func(name string, change func(*support.AccessToken)) string {
				granted := *s.tokens["token-C1"]
				change(&granted)
				s.tokens[name] = &granted
				return name
			}
			for name, tc := range map[string]struct {
				token, code, challenge string
				status                 int
			}{
				"no credentials":      {"", "authentication_required", `Bearer resource_metadata=`, 401},
				"unknown token":       {"nope", "invalid_token", `error="invalid_token"`, 401},
				"user token":          {token("alice", func(a *support.AccessToken) { a.Subject = rows.ID("alice") }), "invalid_token", `error="invalid_token"`, 401},
				"admin console token": {token("managed", func(a *support.AccessToken) { a.Managed = true }), "invalid_token", `error="invalid_token"`, 401},
				"other audience":      {token("aud", func(a *support.AccessToken) { a.Audience = []string{"C1", exampleIssuer + "/realms/acme"} }), "invalid_token", `error="invalid_token"`, 401},
				"unproven dpop":       {token("dpop", func(a *support.AccessToken) { a.DPoPBound, a.DPoPJKT = true, "jkt" }), "invalid_token", `error="invalid_token"`, 401},
				"missing scope":       {token("openid", func(a *support.AccessToken) { a.Scope = "openid ssf.managed" }), "insufficient_scope", `error="insufficient_scope"`, 403},
			} {
				rec := s.operate(t, tc.token, streamID, op)
				assertClientProblem(t, rec, tc.status, tc.code)
				if challenge := rec.Header().Get("WWW-Authenticate"); !strings.Contains(challenge, tc.challenge) {
					t.Fatalf("%s: challenge = %q", name, challenge)
				}
			}
			readOnly := token("read-only", func(a *support.AccessToken) { a.Scope = ssdomain.ScopeRead })
			if rec := s.operate(t, readOnly, streamID, op); op.read != (rec.Code == http.StatusOK) || (!op.read && rec.Code != http.StatusForbidden) {
				t.Fatalf("ssf.read: status=%d body=%s", rec.Code, rec.Body.String())
			}
			for name, scopes := range map[string][]string{"revoked": {"openid"}, "deleted client": nil} {
				s.scopes["C1"] = scopes
				rec := s.operate(t, "token-C1", streamID, op)
				if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "insufficient_scope") {
					t.Fatalf("%s: status=%d body=%s", name, rec.Code, rec.Body.String())
				}
			}
			if after := *s.streamRow(t, streamID); !reflect.DeepEqual(before, after) {
				t.Fatalf("the stream changed: %+v -> %+v", before, after)
			}
			if deliveries, _ := s.deliveries.ListByStream(t.Context(), tenancydomain.DefaultTenantID, streamID); len(deliveries) != 0 || s.streamUsage(t) != 1 {
				t.Fatalf("deliveries=%v usage=%d", deliveries, s.streamUsage(t))
			}
		})
	}
}

//spec:covers REQ-SHAREDSIGNALS-022, EX-SHAREDSIGNALS-022-01: 別のクライアントのストリームと管理者が登録したストリームは、どの操作でも 404 ssf_stream_not_found で、変わらない。
//verify:operation ReadSsfStreamConfiguration: 404 ssf_stream_not_found の Problem Details
//verify:operation UpdateSsfStreamConfiguration: 404 ssf_stream_not_found の Problem Details
//verify:operation ReplaceSsfStreamConfiguration: 404 ssf_stream_not_found の Problem Details
//verify:operation DeleteSsfStreamConfiguration: 404 ssf_stream_not_found の Problem Details
//verify:operation ReadSsfStreamStatus: 404 ssf_stream_not_found の Problem Details
//verify:operation UpdateSsfStreamStatus: 404 ssf_stream_not_found の Problem Details
//verify:operation VerifySsfStream: 404 ssf_stream_not_found の Problem Details
func TestClientCannotReachOtherStreams(t *testing.T) {
	s := newExampleStack(t)
	owned := s.createClientStream(t, s.allowClient("C1", ssdomain.ScopeManage))
	registered := s.registerTransmitter(t, receiverEndpoint)
	other := s.allowClient("C2", ssdomain.ScopeManage)
	for _, id := range []string{owned, registered, "00000000-0000-4000-8000-000000000000"} {
		before := s.streamRow(t, id)
		for _, op := range clientOperations() {
			if op.name == "create" || op.name == "list" {
				continue
			}
			assertClientProblem(t, s.operate(t, other, id, op), http.StatusNotFound, "ssf_stream_not_found")
		}
		if after := s.streamRow(t, id); !reflect.DeepEqual(before, after) {
			t.Fatalf("stream changed: %+v -> %+v", before, after)
		}
	}
	if rec := s.client(t, other, http.MethodGet, "/ssf/stream", nil); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("list status=%d body=%s, want an empty array", rec.Code, rec.Body.String())
	}
}

//spec:covers REQ-SHAREDSIGNALS-023, EX-SHAREDSIGNALS-023-01, SSF10-STREAM-CONFIG: 知らない種類を無視して作成し、要求した種類をそのまま、送る種類を絞って返し、aud を client_id にし、配送の資格情報を返さない。
//verify:operation CreateSsfStreamConfiguration: 201 JSON は iss、aud、events_supported、events_requested、events_delivered、delivery、min_verification_interval、description を返す。
//verify:operation ReadSsfStreamConfiguration: 200 JSON は stream_id を指定すれば設定を、省けば配列を返す。
func TestClientCreatesAStream(t *testing.T) {
	s := newExampleStack(t)
	token := s.allowClient("C1", ssdomain.ScopeManage)
	rec := s.client(t, token, http.MethodPost, "/ssf/stream", createBody(map[string]any{
		"events_requested": []string{sessionRevokedURI, unknownEventURI}, "description": "receiver",
		"delivery": map[string]any{"method": "urn:ietf:rfc:8935", "endpoint_url": receiverEndpoint, "authorization_header": "Bearer s3cret"},
	}))
	created := decodeObject(t, rec, http.StatusCreated)
	id, _ := created["stream_id"].(string)
	want := map[string]any{
		"stream_id": id, "iss": realmIssuer, "aud": "C1", "description": "receiver", "min_verification_interval": float64(60),
		"events_supported": []any{
			sessionRevokedURI, accountDisabledURI,
			"https://schemas.openid.net/secevent/risc/event-type/account-enabled", "https://schemas.openid.net/secevent/risc/event-type/account-purged",
		},
		"events_requested": []any{sessionRevokedURI, unknownEventURI}, "events_delivered": []any{sessionRevokedURI},
		"delivery": map[string]any{"method": "urn:ietf:rfc:8935", "endpoint_url": receiverEndpoint},
	}
	if id == "" || !reflect.DeepEqual(created, want) {
		t.Fatalf("created = %v\nwant %v", created, want)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	if got := decodeObject(t, s.client(t, token, http.MethodGet, "/ssf/stream?stream_id="+id, nil), http.StatusOK); !reflect.DeepEqual(got, want) {
		t.Fatalf("read = %v", got)
	}
	var list []map[string]any
	if rec := s.client(t, token, http.MethodGet, "/ssf/stream", nil); rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &list) != nil || len(list) != 1 || !reflect.DeepEqual(list[0], want) {
		t.Fatalf("list status=%d body=%s", rec.Code, rec.Body.String())
	}
	config, err := s.transmitterConfigs.FindByStream(t.Context(), tenancydomain.DefaultTenantID, id)
	if err != nil || config.DeliveryAuthorization == nil || *config.DeliveryAuthorization != "Bearer s3cret" {
		t.Fatalf("config = %+v err=%v", config, err)
	}
	if s.events.count("SsfStreamRegistered") != 1 || s.streamUsage(t) != 1 || s.streamRow(t, id).Status != ssdomain.SsfStreamStatusEnabled {
		t.Fatalf("events=%v usage=%d", s.events.Types(), s.streamUsage(t))
	}
}

//spec:covers EX-SHAREDSIGNALS-023-02, SSF10-STREAM-CONFIG: 二つ目の作成は 409 で拒否し、前のストリームと使用量を変えない。
//verify:operation CreateSsfStreamConfiguration: 409 ssf_stream_already_exists の Problem Details
func TestClientCannotCreateASecondStream(t *testing.T) {
	s := newExampleStack(t)
	token := s.allowClient("C1", ssdomain.ScopeManage)
	id := s.createClientStream(t, token)
	before := *s.streamRow(t, id)
	assertClientProblem(t, s.client(t, token, http.MethodPost, "/ssf/stream", createBody(nil)), http.StatusConflict, "ssf_stream_already_exists")
	if after := *s.streamRow(t, id); !reflect.DeepEqual(before, after) || s.streamUsage(t) != 1 {
		t.Fatalf("stream=%+v usage=%d", after, s.streamUsage(t))
	}
}

//spec:covers REQ-SHAREDSIGNALS-023: 受信側のストリームも管理者のストリームと同じ上限を使い、届いていれば作らない。
//verify:operation CreateSsfStreamConfiguration: 上限に届いたテナントの 422 の Problem Details
func TestClientStreamsUseTheTenantQuota(t *testing.T) {
	s := newExampleStack(t)
	limit := 1
	if err := s.quotas.SetQuota(t.Context(), tenancydomain.DefaultTenantID, &tenancydomain.TenantQuota{SsfStreams: &limit}); err != nil {
		t.Fatal(err)
	}
	s.registerTransmitter(t, receiverEndpoint)
	rec := s.client(t, s.allowClient("C1", ssdomain.ScopeManage), http.MethodPost, "/ssf/stream", createBody(nil))
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status=%d body=%s, want 422", rec.Code, rec.Body.String())
	}
	if all, _ := s.streams.ListAll(t.Context(), tenancydomain.DefaultTenantID); len(all) != 1 || s.streamUsage(t) != 1 {
		t.Fatalf("streams=%d usage=%d", len(all), s.streamUsage(t))
	}
}

//spec:covers REQ-SHAREDSIGNALS-023, REQ-SHAREDSIGNALS-017: 設定できない作成、更新、置換を 400 invalid_request で拒否し、何も変えない。
//verify:operation CreateSsfStreamConfiguration: 400 invalid_request の Problem Details
//verify:operation UpdateSsfStreamConfiguration: 400 invalid_request の Problem Details
//verify:operation ReplaceSsfStreamConfiguration: 400 invalid_request の Problem Details
func TestClientStreamConfigurationIsValidated(t *testing.T) {
	invalid := map[string]map[string]any{
		"poll":             {"delivery": map[string]any{"method": "urn:ietf:rfc:8936"}},
		"plain http":       {"delivery": map[string]any{"method": "urn:ietf:rfc:8935", "endpoint_url": "http://receiver.example/events"}},
		"loopback":         {"delivery": map[string]any{"method": "urn:ietf:rfc:8935", "endpoint_url": "https://127.0.0.1/events"}},
		"header injection": {"delivery": map[string]any{"method": "urn:ietf:rfc:8935", "endpoint_url": receiverEndpoint, "authorization_header": "a\r\nX: b"}},
		"no known event":   {"events_requested": []string{unknownEventURI}},
		"no events":        {"events_requested": []string{}},
		"long description": {"description": strings.Repeat("あ", 1025)},
	}
	s := newExampleStack(t)
	token := s.allowClient("C1", ssdomain.ScopeManage)
	for name, extra := range invalid {
		t.Run("create "+name, func(t *testing.T) {
			assertClientProblem(t, s.client(t, token, http.MethodPost, "/ssf/stream", createBody(extra)), http.StatusBadRequest, "invalid_request")
		})
	}
	assertClientProblem(t, s.client(t, token, http.MethodPost, "/ssf/stream", createBody(map[string]any{"delivery": nil})), http.StatusBadRequest, "invalid_request")
	if all, _ := s.streams.ListAll(t.Context(), tenancydomain.DefaultTenantID); len(all) != 0 || s.streamUsage(t) != 0 {
		t.Fatalf("a refused creation left streams=%d usage=%d", len(all), s.streamUsage(t))
	}

	id := s.createClientStream(t, token)
	before := *s.streamRow(t, id)
	maps.Copy(invalid, map[string]map[string]any{
		"other iss":         {"iss": exampleIssuer},
		"other aud":         {"aud": "C2"},
		"extended aud":      {"aud": []string{"C1", "C2"}},
		"other supported":   {"events_supported": []string{sessionRevokedURI}},
		"other delivered":   {"events_delivered": []string{accountDisabledURI}},
		"other interval":    {"min_verification_interval": 1},
		"missing stream_id": {"stream_id": ""},
	})
	for name, extra := range invalid {
		for _, method := range []string{http.MethodPatch, http.MethodPut} {
			t.Run(method+" "+name, func(t *testing.T) {
				body := createBody(nil)
				body["stream_id"] = id
				maps.Copy(body, extra)
				assertClientProblem(t, s.client(t, token, method, "/ssf/stream", body), http.StatusBadRequest, "invalid_request")
			})
		}
	}
	for _, missing := range []string{"delivery", "events_requested"} {
		body := createBody(map[string]any{missing: nil})
		body["stream_id"] = id
		assertClientProblem(t, s.client(t, token, http.MethodPut, "/ssf/stream", body), http.StatusBadRequest, "invalid_request")
	}
	if after := *s.streamRow(t, id); !reflect.DeepEqual(before, after) || s.events.count("SsfStreamUpdated") != 0 {
		t.Fatalf("a refused change was applied: %+v -> %+v", before, after)
	}
}

//spec:covers REQ-SHAREDSIGNALS-023, SSF10-STREAM-CONFIG: PATCH は含まれる項目だけを変え、PUT は省かれた description を消し、削除は設定と使用量を片付ける。配送先を変えて資格情報を省けば、前の資格情報を新しい宛先へ送らない。
//verify:operation UpdateSsfStreamConfiguration: 200 JSON は変更後の設定を返す。
//verify:operation ReplaceSsfStreamConfiguration: 200 JSON は置換後の設定を返す。
//verify:operation DeleteSsfStreamConfiguration: 204 は本文を持たず、以後の参照は 404 になる。
func TestClientUpdatesReplacesAndDeletesItsStream(t *testing.T) {
	s := newExampleStack(t)
	token := s.allowClient("C1", ssdomain.ScopeManage)
	created := decodeObject(t, s.client(t, token, http.MethodPost, "/ssf/stream", createBody(map[string]any{
		"description": "before",
		"delivery":    map[string]any{"method": "urn:ietf:rfc:8935", "endpoint_url": receiverEndpoint, "authorization_header": "Bearer s3cret"},
	})), http.StatusCreated)
	id := created["stream_id"].(string)
	authorization := func() *string {
		config, err := s.transmitterConfigs.FindByStream(t.Context(), tenancydomain.DefaultTenantID, id)
		if err != nil {
			t.Fatal(err)
		}
		return config.DeliveryAuthorization
	}

	// 受け取った設定の全体を返す受信側を拒まない。
	created["events_requested"] = []string{accountDisabledURI}
	delete(created, "events_delivered")
	created["aud"] = []string{"C1"}
	updated := decodeObject(t, s.client(t, token, http.MethodPatch, "/ssf/stream", created), http.StatusOK)
	if !reflect.DeepEqual(updated["events_delivered"], []any{accountDisabledURI}) || updated["description"] != "before" {
		t.Fatalf("updated = %v", updated)
	}
	if got := authorization(); got == nil || *got != "Bearer s3cret" {
		t.Fatalf("authorization = %v, want it kept for the same endpoint", got)
	}

	replaced := decodeObject(t, s.client(t, token, http.MethodPut, "/ssf/stream", map[string]any{
		"stream_id": id, "events_requested": []string{sessionRevokedURI},
		"delivery": map[string]any{"method": "urn:ietf:rfc:8935", "endpoint_url": "https://other.example/events"},
	}), http.StatusOK)
	if _, ok := replaced["description"]; ok || !reflect.DeepEqual(replaced["events_delivered"], []any{sessionRevokedURI}) ||
		replaced["delivery"].(map[string]any)["endpoint_url"] != "https://other.example/events" {
		t.Fatalf("replaced = %v", replaced)
	}
	if got := authorization(); got != nil {
		t.Fatalf("the credential of the previous endpoint survived: %q", *got)
	}
	if s.events.count("SsfStreamUpdated") != 2 {
		t.Fatalf("events = %v", s.events.Types())
	}

	if rec := s.client(t, token, http.MethodDelete, "/ssf/stream?stream_id="+id, nil); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("delete status=%d body=%s", rec.Code, rec.Body.String())
	}
	assertClientProblem(t, s.client(t, token, http.MethodGet, "/ssf/stream?stream_id="+id, nil), http.StatusNotFound, "ssf_stream_not_found")
	if s.streamUsage(t) != 0 || s.events.count("SsfStreamDeleted") != 1 {
		t.Fatalf("usage=%d events=%v", s.streamUsage(t), s.events.Types())
	}
	s.createClientStream(t, token)
}

//spec:covers REQ-SHAREDSIGNALS-024: 受信側は自身のストリームを一時停止、無効化、再開でき、理由を参照でき、状態ごとのイベントを残し、自分が求めた変更の Stream Updated Event は受け取らない。
//verify:operation UpdateSsfStreamStatus: 200 JSON は stream_id、status、reason を返し、未知の状態には 400 を返す。
//verify:operation ReadSsfStreamStatus: 200 JSON は stream_id、status、最後の変更の reason を返す。
func TestClientChangesItsStreamStatus(t *testing.T) {
	s := newExampleStack(t)
	token := s.allowClient("C1", ssdomain.ScopeManage)
	id := s.createClientStream(t, token)
	for _, step := range []struct{ status, reason, event string }{
		{"paused", "maintenance", "SsfStreamPaused"}, {"disabled", "retired", "SsfStreamDisabled"}, {"enabled", "", "SsfStreamEnabled"},
	} {
		body := map[string]any{"stream_id": id, "status": step.status}
		if step.reason != "" {
			body["reason"] = step.reason
		}
		if got := decodeObject(t, s.client(t, token, http.MethodPost, "/ssf/status", body), http.StatusOK); !reflect.DeepEqual(got, body) {
			t.Fatalf("changed = %v, want %v", got, body)
		}
		if got := decodeObject(t, s.client(t, token, http.MethodGet, "/ssf/status?stream_id="+id, nil), http.StatusOK); !reflect.DeepEqual(got, body) {
			t.Fatalf("read = %v, want %v", got, body)
		}
		if s.events.count(step.event) != 1 {
			t.Fatalf("events = %v, want one %s", s.events.Types(), step.event)
		}
	}
	assertClientProblem(t, s.client(t, token, http.MethodPost, "/ssf/status", map[string]any{"stream_id": id, "status": "stopped"}), http.StatusBadRequest, "invalid_request")
	if deliveries, _ := s.deliveries.ListByStream(t.Context(), tenancydomain.DefaultTenantID, id); len(deliveries) != 0 || s.streamRow(t, id).Status != ssdomain.SsfStreamStatusEnabled {
		t.Fatalf("deliveries=%v stream=%+v", deliveries, s.streamRow(t, id))
	}
}

//spec:covers REQ-SHAREDSIGNALS-024, EX-SHAREDSIGNALS-024-01: 管理者が止めたストリームを、受信側は再開も削除もできない。
//spec:covers REQ-SHAREDSIGNALS-027: 管理者の停止と再開を Stream Updated Event で受信側へ知らせる。
//verify:operation UpdateSsfStreamStatus: 管理者が止めたストリームの 403 ssf_stream_held_by_administrator
//verify:operation DeleteSsfStreamConfiguration: 管理者が止めたストリームの 403 ssf_stream_held_by_administrator
func TestClientCannotMoveAStreamHeldByAnAdministrator(t *testing.T) {
	s := newExampleStack(t)
	token := s.allowClient("C1", ssdomain.ScopeManage)
	id := s.createClientStream(t, token)
	assertStreamNoContent(t, s.admin(t, http.MethodPost, "/api/admin/v1/shared-signals/streams/"+id+"/disable", nil))
	for _, status := range []string{"enabled", "paused"} {
		assertClientProblem(t, s.client(t, token, http.MethodPost, "/ssf/status", map[string]any{"stream_id": id, "status": status}), http.StatusForbidden, "ssf_stream_held_by_administrator")
	}
	assertClientProblem(t, s.client(t, token, http.MethodDelete, "/ssf/stream?stream_id="+id, nil), http.StatusForbidden, "ssf_stream_held_by_administrator")
	if row := s.streamRow(t, id); row == nil || row.Status != ssdomain.SsfStreamStatusDisabled || s.streamUsage(t) != 1 {
		t.Fatalf("stream = %+v", row)
	}
	pusher := &scriptedPusher{}
	s.deliverDue(t, pusher, time.Now().UTC().Add(time.Second))
	assertStreamNoContent(t, s.admin(t, http.MethodPost, "/api/admin/v1/shared-signals/streams/"+id+"/enable", nil))
	s.deliverDue(t, pusher, time.Now().UTC().Add(time.Second))
	statuses := []any{}
	for _, set := range pusher.received {
		event := setPayload(t, set)["events"].(map[string]any)["https://schemas.openid.net/secevent/ssf/event-type/stream-updated"].(map[string]any)
		statuses = append(statuses, event["status"])
	}
	if !reflect.DeepEqual(statuses, []any{"disabled", "enabled"}) {
		t.Fatalf("stream-updated events = %v", statuses)
	}
	if rec := s.client(t, token, http.MethodDelete, "/ssf/stream?stream_id="+id, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("after the administrator resumed: status=%d body=%s", rec.Code, rec.Body.String())
	}
}

//spec:covers REQ-SHAREDSIGNALS-025, EX-SHAREDSIGNALS-025-01, SSF10-VERIFICATION: 続けて二度要求しても、最初の state を持つ検証イベントが一つだけ届く。
//verify:operation VerifySsfStream: 204 は本文を持たず、60 秒以内の再要求には 429 rate_limited と Retry-After を返す。
func TestClientVerifiesItsStream(t *testing.T) {
	s := newExampleStack(t)
	token := s.allowClient("C1", ssdomain.ScopeManage)
	id := s.createClientStream(t, token)
	request := map[string]any{"stream_id": id, "state": "abc"}
	if rec := s.client(t, token, http.MethodPost, "/ssf/verify", request); rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	limited := s.client(t, token, http.MethodPost, "/ssf/verify", request)
	assertClientProblem(t, limited, http.StatusTooManyRequests, "rate_limited")
	if seconds, err := strconv.Atoi(limited.Header().Get("Retry-After")); err != nil || seconds < 1 || seconds > 60 {
		t.Fatalf("Retry-After = %q", limited.Header().Get("Retry-After"))
	}
	pusher := &scriptedPusher{}
	s.deliverDue(t, pusher, time.Now().UTC().Add(time.Second))
	if len(pusher.received) != 1 {
		t.Fatalf("received %d SETs, want one", len(pusher.received))
	}
	payload := setPayload(t, pusher.received[0])
	if payload["aud"] != "C1" || payload["iss"] != realmIssuer ||
		!reflect.DeepEqual(payload["sub_id"], map[string]any{"format": "opaque", "id": id}) ||
		!reflect.DeepEqual(payload["events"], map[string]any{"https://schemas.openid.net/secevent/ssf/event-type/verification": map[string]any{"state": "abc"}}) {
		t.Fatalf("payload = %v", payload)
	}
}

//spec:covers REQ-SHAREDSIGNALS-025: 一時停止中の検証は再有効化まで保持し、無効なストリームと長すぎる state の検証は 400 で拒否して配送を作らない。
//verify:operation VerifySsfStream: 無効なストリームと長すぎる state の 400 invalid_request
func TestVerificationOfStoppedStreams(t *testing.T) {
	s := newExampleStack(t)
	token := s.allowClient("C1", ssdomain.ScopeManage)
	id := s.createClientStream(t, token)
	setStatus := func(status string) {
		t.Helper()
		decodeObject(t, s.client(t, token, http.MethodPost, "/ssf/status", map[string]any{"stream_id": id, "status": status}), http.StatusOK)
	}
	assertClientProblem(t, s.client(t, token, http.MethodPost, "/ssf/verify", map[string]any{"stream_id": id, "state": strings.Repeat("あ", 1025)}), http.StatusBadRequest, "invalid_request")
	assertClientProblem(t, s.client(t, token, http.MethodPost, "/ssf/verify", map[string]any{"state": "abc"}), http.StatusBadRequest, "invalid_request")
	setStatus("disabled")
	assertClientProblem(t, s.client(t, token, http.MethodPost, "/ssf/verify", map[string]any{"stream_id": id}), http.StatusBadRequest, "invalid_request")
	if deliveries, _ := s.deliveries.ListByStream(t.Context(), tenancydomain.DefaultTenantID, id); len(deliveries) != 0 {
		t.Fatalf("deliveries = %v", deliveries)
	}
	setStatus("paused")
	if rec := s.client(t, token, http.MethodPost, "/ssf/verify", map[string]any{"stream_id": id}); rec.Code != http.StatusNoContent {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	pusher := &scriptedPusher{}
	now := time.Now().UTC().Add(time.Second)
	s.deliverDue(t, pusher, now)
	if len(pusher.received) != 0 {
		t.Fatal("a paused stream sent the verification event")
	}
	setStatus("enabled")
	s.deliverDue(t, pusher, now.Add(time.Second))
	if len(pusher.received) != 1 {
		t.Fatalf("received %d SETs after resuming", len(pusher.received))
	}
}

//verify:operation CreateSsfStreamConfiguration: JSON でない本文の 400 の Problem Details
//verify:operation UpdateSsfStreamStatus: JSON でない本文の 400 の Problem Details
func TestClientStreamRejectsMalformedJSON(t *testing.T) {
	s := newExampleStack(t)
	token := s.allowClient("C1", ssdomain.ScopeManage)
	for _, target := range []struct{ method, path string }{
		{http.MethodPost, "/ssf/stream"}, {http.MethodPatch, "/ssf/stream"}, {http.MethodPut, "/ssf/stream"}, {http.MethodPost, "/ssf/status"}, {http.MethodPost, "/ssf/verify"},
	} {
		for _, body := range []string{"{", `{"stream_id":1}x`} {
			if rec := s.client(t, token, target.method, target.path, body); rec.Code != http.StatusBadRequest {
				t.Fatalf("%s %s: status=%d body=%s", target.method, target.path, rec.Code, rec.Body.String())
			}
		}
	}
}
