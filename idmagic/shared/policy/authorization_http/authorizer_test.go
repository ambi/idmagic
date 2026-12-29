package authorization_http

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_httprecord"
)

//spec:covers AUTHZEN-REMOTE-REQUEST: 空の resource.id を省略せず、主体とリソースの属性と判定 context をそのまま送る。
func TestRemoteAuthorizerPreservesEmptyIDAndPolicyFacts(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/access/v1/evaluation" {
			http.NotFound(w, r)
			return
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
			return
		}
		want := []byte(`{
			"subject":{"type":"Client","id":"client","properties":{"roles":["admin"],"tenantId":"acme"}},
			"action":{"name":"token:introspect"},
			"resource":{"type":"AccessToken","id":"","properties":{"issuedToClientId":"client","tenantId":"acme","scopes":["openid"]}},
			"context":{"authenticated":true,"relationship":{"evaluated":true,"subjectPermitted":true,"actorChainPermitted":true}}
		}`)
		for _, diff := range testing_httprecord.CompareJSON(want, body) {
			t.Error(diff)
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"decision": true}); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	remote := NewRemote(server.URL)
	result, err := remote.Authorize(t.Context(), spec.AuthZRequest{
		Subject: spec.AuthZSubject{Type: "Client", ID: "client", Properties: spec.AuthZSubjectProps{
			Roles: []string{"admin"}, TenantID: "acme",
		}},
		Action: spec.ActionTokenIntrospect,
		Resource: spec.AuthZResource{Type: "AccessToken", Properties: spec.AuthZResourceProps{
			IssuedToClientID: "client", TenantID: "acme", Scopes: []string{"openid"},
		}},
		Context: spec.AuthZContext{Authenticated: true, Relationship: &spec.AuthZRelationshipFacts{
			Evaluated: true, SubjectPermitted: true, ActorChainPermitted: true,
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Permit {
		t.Fatal("remote permit was not returned")
	}
}

//spec:covers AUTHZEN-REMOTE-REQUEST, AUTHZEN-REMOTE-DECISION: 標準の要求例を送信本文と比較し、許可と context を持つ拒否の応答例を解釈する。
func TestRemoteAuthorizerReplaysAuthZENExamples(t *testing.T) {
	data, err := os.ReadFile("testdata/authzen-1.0.json")
	if err != nil {
		t.Fatal(err)
	}
	recording, err := testing_httprecord.Decode(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		permit bool
	}{
		{name: "allow", permit: true},
		{name: "deny-with-context", permit: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exchange := recording.Exchange(t, tc.name)
			// 図28の任意の context.time は内部ポートが持たない欄なので、
			// 記録を保ったまま要求の比較から省く。内部 context の保持は別に観測する。
			var request map[string]json.RawMessage
			if err := json.Unmarshal(exchange.Request.Body, &request); err != nil {
				t.Fatal(err)
			}
			delete(request, "context")
			requestBody, err := json.Marshal(request)
			if err != nil {
				t.Fatal(err)
			}
			exchange.Request.Body = requestBody
			server := (testing_httprecord.Replay{CheckBody: testing_httprecord.CompareJSON}).Serve(t, exchange)
			result, err := NewRemote(server.URL).Authorize(t.Context(), spec.AuthZRequest{
				Subject:  spec.AuthZSubject{Type: "user", ID: "alice@example.com"},
				Action:   "can_read",
				Resource: spec.AuthZResource{Type: "todo", ID: "1"},
			})
			if err != nil {
				t.Fatal(err)
			}
			if result.Permit != tc.permit {
				t.Fatalf("Permit = %v, want %v", result.Permit, tc.permit)
			}
			var reasons []string
			if !tc.permit {
				reasons = []string{"remote_policy_denied"}
			}
			if !slices.Equal(result.Reasons, reasons) {
				t.Fatalf("Reasons = %v, want %v", result.Reasons, reasons)
			}
		})
	}
}

//spec:covers AUTHZEN-REMOTE-IGNORED-MEMBERS, AUTHZEN-REMOTE-FAIL-CLOSED, AUTHZEN-FGA-FAIL-CLOSED: decision の欠落と型不正、HTTP 障害では許可せず、permit と reasons は判定に使わない。
func TestRemoteAuthorizerRejectsInvalidDecisions(t *testing.T) {
	for _, tc := range []struct {
		name    string
		body    string
		status  int
		wantErr bool
		permit  bool
	}{
		{name: "false", body: `{"decision":false}`},
		{name: "permit-cannot-override-deny", body: `{"decision":false,"permit":true}`},
		{name: "private-denial-reasons", body: `{"decision":false,"reasons":["private"]}`},
		{name: "permit-cannot-override-allow", body: `{"decision":true,"permit":false,"reasons":["private"]}`, permit: true},
		{name: "unknown-fields", body: `{"decision":true,"context":{"reason_admin":{"403":"private"}},"extension":1}`, permit: true},
		{name: "missing", body: `{}`, wantErr: true},
		{name: "permit-only", body: `{"permit":true}`, wantErr: true},
		{name: "null", body: `{"decision":null}`, wantErr: true},
		{name: "string", body: `{"decision":"true"}`, wantErr: true},
		{name: "number", body: `{"decision":1}`, wantErr: true},
		{name: "malformed-json", body: `{"decision":`, wantErr: true},
		{name: "http-error", status: http.StatusInternalServerError, body: `{"decision":true}`, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.status != 0 {
					w.WriteHeader(tc.status)
				}
				_, _ = io.WriteString(w, tc.body)
			}))
			defer server.Close()
			result, err := NewRemote(server.URL).Authorize(t.Context(), spec.AuthZRequest{})
			if (err != nil) != tc.wantErr || result.Permit != tc.permit {
				t.Fatalf("Authorize = %+v, %v; want permit %v, error %v", result, err, tc.permit, tc.wantErr)
			}
			var reasons []string
			if !tc.wantErr && !tc.permit {
				reasons = []string{"remote_policy_denied"}
			}
			if !slices.Equal(result.Reasons, reasons) {
				t.Fatalf("Reasons = %v, want %v", result.Reasons, reasons)
			}
		})
	}
	t.Run("unreachable", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		server.Close()
		result, err := NewRemote(server.URL).Authorize(t.Context(), spec.AuthZRequest{})
		if err == nil || result.Permit {
			t.Fatalf("Authorize = %+v, %v, want failure without permit", result, err)
		}
	})
}

//spec:covers REQ-SYSTEM-043: PDP が転送を返しても、判定の要求を転送先へ送らず、許可もしない。
func TestRemoteAuthorizerDoesNotFollowRedirects(t *testing.T) {
	var reached atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached.Store(true)
		_, _ = w.Write([]byte(`{"decision":true}`))
	}))
	defer target.Close()
	origin := httptest.NewServer(http.RedirectHandler(target.URL, http.StatusTemporaryRedirect))
	defer origin.Close()

	result, err := NewRemote(origin.URL).Authorize(t.Context(), spec.AuthZRequest{Action: spec.ActionTokenIntrospect})
	if err == nil || result.Permit {
		t.Errorf("result = %+v, err = %v, want an error and no permit", result, err)
	}
	if reached.Load() {
		t.Error("the redirect target received the request")
	}
}
