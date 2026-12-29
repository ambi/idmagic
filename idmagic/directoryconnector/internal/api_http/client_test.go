package api_http_test

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/directoryconnector/internal/api_http"
	directoryconnectordomain "github.com/ambi/idmagic/idmagic/directoryconnector/internal/domain"
	directoryconnectorports "github.com/ambi/idmagic/idmagic/directoryconnector/internal/ports"
	"github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
)

type request struct {
	path, authorization, contentType string
	body                             map[string]any
}

func server(t *testing.T, status int, response string) (*httptest.Server, *[]request) {
	t.Helper()
	var mu sync.Mutex
	var seen []request
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		var body map[string]any
		_ = json.Unmarshal(raw, &body)
		mu.Lock()
		seen = append(seen, request{path: r.URL.Path, authorization: r.Header.Get("Authorization"), contentType: r.Header.Get("Content-Type"), body: body})
		mu.Unlock()
		w.WriteHeader(status)
		_, _ = io.WriteString(w, response)
	}))
	t.Cleanup(s.Close)
	return s, &seen
}

//spec:covers REQ-DIRECTORYCONNECTOR-005: 要求ごとに新しい jti と 2 分後の exp を持ち、登録の aud と Connector の ID を持つ ES256 の JWT を署名する。
func TestClientSignsAFreshJWTForEveryRequest(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, seen := server(t, http.StatusOK, `{"id":"run-7"}`)
	now := time.Now().Truncate(time.Second)
	enrollment := directoryconnectorports.Enrollment{ConnectorID: "c1", KeyID: "k1", Audience: s.URL + "/realms/acme/directory-connector/v1"}
	client := api_http.NewClient(s.URL+"/realms/acme/", s.Client(), key, enrollment, func() time.Time { return now })

	runID, err := client.StartRun(context.Background(), directoryconnectordomain.ModeFull)
	if err != nil || runID != "run-7" {
		t.Fatalf("run=%q err=%v", runID, err)
	}
	items := []directoryconnectordomain.Item{{ExternalID: "g1", Enabled: false, PreferredUsername: "alice"}}
	if err := client.SendBatch(context.Background(), "run-7", "run-7-1", items); err != nil {
		t.Fatal(err)
	}
	groups := []directoryconnectordomain.GroupItem{{ExternalID: "grp", Name: "Sales", Members: []string{}}}
	if err := client.SendGroupBatch(context.Background(), "run-7", "run-7-2", groups); err != nil {
		t.Fatal(err)
	}
	if err := client.CompleteRun(context.Background(), "run-7", 2); err != nil {
		t.Fatal(err)
	}

	wantPaths := []string{
		"/realms/acme/directory-connector/v1/ingestion-runs",
		"/realms/acme/directory-connector/v1/ingestion-runs/run-7/user-batches",
		"/realms/acme/directory-connector/v1/ingestion-runs/run-7/group-batches",
		"/realms/acme/directory-connector/v1/ingestion-runs/run-7/complete",
	}
	ids := map[string]bool{}
	for i, r := range *seen {
		if r.path != wantPaths[i] || r.contentType != "application/json" {
			t.Fatalf("request[%d] path=%s content-type=%q, want %s with json", i, r.path, r.contentType, wantPaths[i])
		}
		raw := strings.TrimPrefix(r.authorization, "Bearer ")
		var header map[string]any
		claims, err := tokens_jose.VerifyJWT(raw, "ES256", func(h map[string]any) (crypto.PublicKey, error) {
			header = h
			return &key.PublicKey, nil
		}, tokens_jose.JWTExpectation{Issuer: "c1", Audience: enrollment.Audience, Now: now})
		if err != nil {
			t.Fatalf("request %d jwt: %v", i, err)
		}
		if claims["sub"] != "c1" {
			t.Fatalf("request %d sub=%v", i, claims["sub"])
		}
		if header["kid"] != "k1" || claims["exp"] != float64(now.Add(2*time.Minute).Unix()) {
			t.Fatalf("request %d kid=%v exp=%v", i, header["kid"], claims["exp"])
		}
		jti, _ := claims["jti"].(string)
		if ids[jti] || jti == "" {
			t.Fatalf("request %d reused jti %q", i, jti)
		}
		ids[jti] = true
	}
	if body := (*seen)[0].body; body["mode"] != "full" {
		t.Fatalf("start body = %v", body)
	}
	batch := (*seen)[1].body
	item := batch["items"].([]any)[0].(map[string]any)
	if batch["batch_id"] != "run-7-1" || item["enabled"] != false || item["external_id"] != "g1" {
		t.Fatalf("batch body = %v", batch)
	}
	group := (*seen)[2].body
	groupItem := group["items"].([]any)[0].(map[string]any)
	if group["batch_id"] != "run-7-2" || groupItem["external_id"] != "grp" || groupItem["name"] != "Sales" || groupItem["members"] == nil {
		t.Fatalf("group batch body = %v", group)
	}
	if (*seen)[3].body["item_count"] != float64(2) {
		t.Fatalf("complete body = %v", (*seen)[3].body)
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-005: 2xx 以外の応答を、状態コードと Problem Details のエラーの種類として返す。
func TestClientReportsTheStatusAndErrorType(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	s, _ := server(t, http.StatusConflict, `{"type":"urn:idmagic:error:ingestion_run_closed","status":409}`)
	client := api_http.NewClient(s.URL, s.Client(), key, directoryconnectorports.Enrollment{ConnectorID: "c1"}, time.Now)
	err := client.SendBatch(context.Background(), "r", "r-1", []directoryconnectordomain.Item{{ExternalID: "g", PreferredUsername: "u"}})
	var api *directoryconnectorports.APIError
	if !errors.As(err, &api) || api.Status != 409 || api.Type != "ingestion_run_closed" {
		t.Fatalf("error = %v", err)
	}
}

//spec:covers REQ-DIRECTORYCONNECTOR-001: 登録は JWT を付けずに登録トークンと JWK を送り、応答の Connector の ID、鍵の ID、aud を返す。
func TestEnrollmentClientSendsTheTokenAndKey(t *testing.T) {
	s, seen := server(t, http.StatusOK, `{"connector_id":"c1","key_id":"k1","audience":"https://idp.test/realms/acme/directory-connector/v1"}`)
	got, err := api_http.NewEnrollmentClient(s.URL+"/realms/acme", s.Client()).Enroll(context.Background(), "idmagic_dce_t", map[string]any{"kty": "EC"})
	if err != nil {
		t.Fatal(err)
	}
	if got.ConnectorID != "c1" || got.KeyID != "k1" || !strings.HasSuffix(got.Audience, "/directory-connector/v1") {
		t.Fatalf("enrollment = %+v", got)
	}
	r := (*seen)[0]
	if r.path != "/realms/acme/directory-connector/v1/enrollment" || r.authorization != "" || r.body["enrollment_token"] != "idmagic_dce_t" {
		t.Fatalf("request = %+v", r)
	}
}

//spec:covers REQ-SYSTEM-043: IdMagic の URL が転送を返しても、署名した JWT と本文を転送先へ送らずに失敗する。
func TestClientDoesNotFollowRedirects(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	target, reached := server(t, http.StatusOK, `{"id":"run-7"}`)
	origin := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	defer origin.Close()
	enrollment := directoryconnectorports.Enrollment{ConnectorID: "c1", KeyID: "k1", Audience: origin.URL}

	client := api_http.NewClient(origin.URL, origin.Client(), key, enrollment, time.Now)
	if _, err := client.StartRun(t.Context(), directoryconnectordomain.ModeFull); err == nil {
		t.Error("StartRun succeeded on a redirect")
	}
	if len(*reached) != 0 {
		t.Errorf("the redirect target received %d requests", len(*reached))
	}
}
