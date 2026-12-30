package handlers_http_test

// 外部 IdP の接続の状態遷移表から予測し、管理の操作とログインの結果と比べる。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	federationdomain "github.com/ambi/idmagic/idmagic/authentication/internal/federation/domain"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/labstack/echo/v5"
)

//spec:covers REQ-AUTHENTICATION-025: IdentityProviderConnectionLifecycle の表のすべてのセルと乱数の操作列で、応答と状態が表の予測と一致すること。
func TestIdentityProviderConnectionLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../../testdata/IdentityProviderConnectionLifecycle.statemachine.json", Seed: 11221, Labels: true,
		Event: func(cell testing_statematrix.Cell) string {
			return map[string]string{"接続の無効化": "IdentityProviderConnectionDisabled", "接続の更新": "信頼の根拠の更新"}[cell.Operation]
		},
		Known: map[string]string{
			// ログインの開始は、接続がないときだけ invalid_request を返し、止めた接続には federation_failed を返す。
			"Disabled × 外部 IdP のログイン（）": "400 federation_failed",
			// 検証を通らない設定は保存も復元も拒むので、有効化の判定まで届かない。保存先を直接壊すと、読み出しが失敗する。
			"Disabled × 接続の有効化（設定が検証を通らない）": "500 ",
		},
		New: func(t *testing.T) testing_statematrix.Subject {
			t.Helper()
			e, repos := newAdminServer(t, nil)
			pgstore.SeedUsers(t, pgstore.DefaultTenant, pgstore.ID("user-1"))
			return &connectionSubject{e: e, repos: repos}
		},
	}.Check(t)
}

type connectionSubject struct {
	e     *echo.Echo
	repos pgstore.FederationRepositories
	id    string
	// issuer は、信頼の根拠を変えるたびに進める発行者の番号である。
	issuer int
}

// send は要求を送り、拒否を表の応答の書式で返す。
func (s *connectionSubject) send(t *testing.T, request *http.Request) (string, *httptest.ResponseRecorder) {
	t.Helper()
	response := httptest.NewRecorder()
	s.e.ServeHTTP(response, request)
	if response.Code < http.StatusBadRequest {
		return "", response
	}
	var problem struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &problem); err != nil {
		t.Fatalf("%d %s: %v", response.Code, response.Body.String(), err)
	}
	return strconv.Itoa(response.Code) + " " + strings.TrimPrefix(problem.Type, "urn:idmagic:error:"), response
}

func (s *connectionSubject) admin(t *testing.T, method, suffix string, body any) string {
	t.Helper()
	refusal, _ := s.send(t, adminRequest(t, method, "/api/admin/v1/identity-providers/"+s.id+suffix, body))
	return refusal
}

func (s *connectionSubject) body(name string) map[string]any {
	issuer := "https://idp" + strconv.Itoa(s.issuer) + ".example"
	return map[string]any{
		"display_name": name, "protocol": "oidc", "issuer": issuer, "client_id": "client-1",
		"authorization_endpoint": issuer + "/authorize", "token_endpoint": issuer + "/token", "jwks_uri": issuer + "/jwks",
		"claim_mapping": map[string]string{"subject": "sub", "username": "email"}, "linking_policy": "none",
	}
}

func (s *connectionSubject) Seed(t *testing.T, state string) {
	t.Helper()
	refusal, response := s.send(t, adminRequest(t, http.MethodPost, "/api/admin/v1/identity-providers", s.body("Workforce")))
	var created struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &created); err != nil || refusal != "" || created.ID == "" {
		t.Fatalf("create = %q %s", refusal, response.Body.String())
	}
	s.id = created.ID
	switch state {
	case "Disabled":
	case "Active":
		refusal = s.admin(t, http.MethodPost, "/activate", nil)
	case "Deleted":
		refusal = s.admin(t, http.MethodDelete, "", nil)
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
	if refusal != "" {
		t.Fatalf("%s を置けない: %s", state, refusal)
	}
}

func (s *connectionSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	ctx, db := testing_tenant.Default(t.Context()), pgstore.DB(t)
	setIssuer := func(issuer string) {
		if _, err := db.Exec(ctx, "UPDATE identity_provider_connections SET issuer=$1 WHERE id=$2", issuer, s.id); err != nil {
			t.Fatal(err)
		}
	}
	switch cell.Outcome.Condition {
	case "", "設定が検証を通る", "信頼の根拠を変えない", "連携が残っていない":
	case "信頼の根拠を変える":
		s.issuer++
	case "設定が検証を通らない":
		setIssuer("http://plain.example")
		defer setIssuer("https://idp" + strconv.Itoa(s.issuer) + ".example")
	case "連携が残っている":
		if err := s.repos.Identities.Create(ctx, &federationdomain.FederatedIdentity{
			TenantID: tenancydomain.DefaultTenantID, ProviderID: s.id, ExternalSubject: "external-1", LocalUserID: pgstore.ID("user-1"), LinkedAt: time.Now().UTC(),
		}); err != nil {
			t.Fatal(err)
		}
		defer func() {
			if err := s.repos.Identities.Delete(ctx, tenancydomain.DefaultTenantID, s.id, pgstore.ID("user-1")); err != nil {
				t.Fatal(err)
			}
		}()
	default:
		t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
	}
	refusal := ""
	switch cell.Operation {
	case "外部 IdP のログイン":
		refusal, _ = s.send(t, httptest.NewRequest(http.MethodGet, "/api/auth/federation/start?provider_id="+s.id, http.NoBody))
	case "接続の有効化":
		refusal = s.admin(t, http.MethodPost, "/activate", nil)
	case "接続の無効化":
		refusal = s.admin(t, http.MethodPost, "/disable", nil)
	case "接続の更新":
		refusal = s.admin(t, http.MethodPut, "", s.body("Renamed"))
	case "接続の削除":
		refusal = s.admin(t, http.MethodDelete, "", nil)
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	var status string
	if err := pgstore.DB(t).QueryRow(ctx, "SELECT COALESCE((SELECT status FROM identity_provider_connections WHERE id=$1),'deleted')", s.id).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return testing_statematrix.Observation{State: testing_statematrix.StateName(status), Refusal: refusal}
}
