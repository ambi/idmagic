package handlers_http_test

// Directory Connector の状態遷移表から予測し、登録、接続の報告、再発行、無効化の結果と比べる。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
	directorydomain "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/domain"
)

//spec:covers REQ-SOURCING-008, REQ-SOURCING-009, REQ-SOURCING-011, REQ-SOURCING-012: DirectoryConnectorLifecycle の表のすべてのセルと乱数の操作列で、応答と状態が表の予測と一致すること。
func TestDirectoryConnectorLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../../testdata/DirectoryConnectorLifecycle.statemachine.json", Seed: 11222, Labels: true,
		New: func(t *testing.T) testing_statematrix.Subject {
			t.Helper()
			s := &connectorSubject{server: newServer(t)}
			grant := s.create("東京の AD")
			s.id, s.token, s.key = grant.Connector.ID, grant.EnrollmentToken, newKey(t)
			return s
		},
	}.Check(t)
}

type connectorSubject struct {
	*server
	id, token string
	key       connectorKey
	// enrollment は最後に成功した登録の応答である。登録の前は、鍵を登録していない Connector の JWT を作る値を持つ。
	enrollment enrollmentJSON
}

// problemRefusal は、エラーの応答を表の書式で返す。
func problemRefusal(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	if rec.Code < http.StatusBadRequest {
		return ""
	}
	var problem struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &problem); err != nil {
		t.Fatalf("%d %s: %v", rec.Code, rec.Body.String(), err)
	}
	return strconv.Itoa(rec.Code) + " " + strings.TrimPrefix(problem.Type, "urn:idmagic:error:")
}

func (s *connectorSubject) enrollWith(t *testing.T, token string, key connectorKey) string {
	t.Helper()
	rec := s.enroll(token, key, "")
	refusal := problemRefusal(t, rec)
	if refusal == "" {
		s.key, s.enrollment = key, decode[enrollmentJSON](t, rec)
	}
	return refusal
}

func (s *connectorSubject) admin(t *testing.T, action string) *httptest.ResponseRecorder {
	t.Helper()
	return s.do(call{method: http.MethodPost, path: "/api/admin/v1/directory-connectors/" + s.id + "/" + action, user: "admin"})
}

func (s *connectorSubject) Seed(t *testing.T, state string) {
	t.Helper()
	refusal := ""
	switch state {
	case "AwaitingEnrollment":
	case "Active":
		refusal = s.enrollWith(t, s.token, s.key)
	case "Disabled":
		refusal = problemRefusal(t, s.admin(t, "disable"))
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
	if refusal != "" {
		t.Fatalf("%s を置けない: %s", state, refusal)
	}
}

func (s *connectorSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	refusal := ""
	switch cell.Operation {
	case "Connector による登録":
		switch cell.Outcome.Condition {
		case "", "登録トークンが一致し、有効期限内であり、公開鍵が条件を満たす":
			refusal = s.enrollWith(t, s.token, newKey(t))
		case "登録トークンが一致しないか、有効期限を過ぎている":
			refusal = s.enrollWith(t, s.token+"x", newKey(t))
			now := s.now
			s.now = now.Add(directorydomain.EnrollmentLifetime + 1)
			if expired := s.enrollWith(t, s.token, newKey(t)); expired != refusal {
				t.Fatalf("期限切れの応答 = %q、一致しないトークンの応答 = %q", expired, refusal)
			}
			s.now = now
		case "公開鍵が条件を満たさない":
			refusal = s.enrollWith(t, s.token, connectorKey{jwk: map[string]any{"kty": "oct", "k": "c2VjcmV0"}})
		default:
			t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
		}
	case "Connector による接続の報告":
		enrollment := s.enrollment
		if enrollment.ConnectorID == "" {
			enrollment = enrollmentJSON{ConnectorID: s.id, KeyID: "unregistered", Audience: issuer + "/realms/default/directory-connector/v1"}
		}
		refusal = problemRefusal(t, s.do(call{method: http.MethodPost, path: "/directory-connector/v1/heartbeat", bearer: s.sign(s.key, enrollment, nil)}))
	case "管理者による登録トークンの再発行":
		rec := s.admin(t, "enrollment-tokens")
		if refusal = problemRefusal(t, rec); refusal == "" {
			s.token = decode[grantJSON](t, rec).EnrollmentToken
		}
	case "管理者による Connector の無効化":
		refusal = problemRefusal(t, s.admin(t, "disable"))
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	return testing_statematrix.Observation{State: testing_statematrix.StateName(s.get(s.id).Status), Refusal: refusal}
}
