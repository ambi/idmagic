package server_http_test

// User と Agent のアクセスを止める操作で、失効エポックだけが残らないことを、製品と同じ組み立てで確かめる。
// 元の変更とエポックは別のモジュールが持つので、二つを一緒に確定する配線は、下位の境界では観測できない。

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	stack "github.com/ambi/idmagic/idmagic/shared/http/testing_stack"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// accessStop は、User か Agent のアクセスを止める要求である。
type accessStop struct {
	name string
	// stop は止める要求を送り、応答の状態コードを返す。
	stop func(t *testing.T) int
	// restart は、止めた主体を再び使えるようにする。nil なら、止める操作の後も主体は使えるままである。
	restart func(t *testing.T) int
}

func adminUserJSON(s *stack.Stack, token, path, body string) int {
	request := httptest.NewRequest(http.MethodPost, stack.Issuer+"/realms/default"+path, strings.NewReader(body))
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	s.Echo.ServeHTTP(recorder, request)
	return recorder.Code
}

func requireStatus(t *testing.T, what string, status, class int) {
	t.Helper()
	if status/100 != class {
		t.Fatalf("%s status=%d, want %dxx", what, status, class)
	}
}

// assertStopSurvivesEpochFailure は、エポックの書き込みに失敗した stop が 5xx を返し、やり直すと、主体を
// 再び使えるようにしても以前のトークンが使えないことを確かめる。
func assertStopSurvivesEpochFailure(t *testing.T, s *stack.Stack, epochs string, stop accessStop, usable func(t *testing.T) bool) {
	t.Helper()
	if !usable(t) {
		t.Fatal("前提が壊れている: 止める前からトークンを使えない")
	}
	restore := refuseWrites(t, s, "INSERT OR UPDATE", epochs)
	requireStatus(t, "エポックに失敗した "+stop.name, stop.stop(t), 5)
	restore()
	requireStatus(t, "やり直した "+stop.name, stop.stop(t), 2)
	if stop.restart != nil {
		requireStatus(t, "再開", stop.restart(t), 2)
	}
	if usable(t) {
		t.Fatal("止める前のトークンを使える")
	}
}

//spec:covers REQ-SHAREDSIGNALS-012: User を止める操作は、エポックを進められなければ 5xx を返し、やり直すと、User を再び有効にしても以前のトークンを使えないこと。
func TestStoppingAUserAlwaysAdvancesItsEpoch(t *testing.T) {
	t.Parallel()
	type fixture struct {
		s       *stack.Stack
		browser *stack.Browser
	}
	admin := func(f fixture, scope apitokendomain.Scope, method, path string) func(*testing.T) int {
		return func(t *testing.T) int {
			t.Helper()
			token, _ := f.s.IssueApiToken(t, "default", scope)
			return adminUserRequest(t, f.s, token, method, "/api/admin/v1/users/"+stack.UserID+path).Code
		}
	}
	for _, build := range []func(f fixture) accessStop{
		func(f fixture) accessStop {
			return accessStop{
				"無効化",
				admin(f, apitokendomain.ScopeUsersWrite, http.MethodPost, "/disable"),
				admin(f, apitokendomain.ScopeUsersWrite, http.MethodPost, "/enable"),
			}
		},
		func(f fixture) accessStop {
			return accessStop{
				"削除の予約",
				admin(f, apitokendomain.ScopeUsersWrite, http.MethodDelete, ""),
				admin(f, apitokendomain.ScopeUsersWrite, http.MethodPost, "/restore"),
			}
		},
		func(f fixture) accessStop {
			return accessStop{"全セッションの失効", admin(f, apitokendomain.ScopeSessionsWrite, http.MethodPost, "/sessions/revoke-all"), nil}
		},
		func(f fixture) accessStop {
			return accessStop{"認証器のリセット", func(t *testing.T) int {
				t.Helper()
				token, _ := f.s.IssueApiToken(t, "default", apitokendomain.ScopeUsersWrite)
				return adminUserJSON(f.s, token, "/api/admin/v1/users/"+stack.UserID+"/authenticator-reset", `{"targets":["totp"]}`)
			}, nil}
		},
		func(f fixture) accessStop {
			return accessStop{"パスワードの変更", func(t *testing.T) int {
				t.Helper()
				_, account := f.browser.Get(t, "/api/auth/account")
				status, _ := f.browser.PostRawJSON(t, "/api/auth/change-password", account["csrf_token"].(string),
					fmt.Sprintf(`{"current_password":%q,"new_password":"fresh-pass-9182-after-stop"}`, stack.UserPassword))
				return status
			}, nil}
		},
	} {
		s := newUserRevocationStack(t)
		f := fixture{s, signedInBrowser(t, s)}
		stop := build(f)
		t.Run(stop.name, func(t *testing.T) {
			token := userToken(t, s)
			assertStopSurvivesEpochFailure(t, s, "user_revocation_epochs", stop, func(t *testing.T) bool {
				t.Helper()
				return s.Introspect(t, "default", token)["active"] == true
			})
		})
	}
}

//spec:covers REQ-SHAREDSIGNALS-001: Agent を止める操作は、エポックを進められなければ 5xx を返し、やり直すと、Agent を再び有効にしても以前のトークンを使えないこと。
func TestStoppingAnAgentAlwaysAdvancesItsEpoch(t *testing.T) {
	t.Parallel()
	agentID := rows.ID("epoch-agent")
	for _, name := range []string{"Agent の無効化", "所有者の無効化", "束縛の解除"} {
		t.Run(name, func(t *testing.T) {
			s := newUserRevocationStack(t)
			token := issueClientCredentialsToken(t, s, seedOwnedAgent(t, s, agentID))
			request := func(scope apitokendomain.Scope, method, path string) func(*testing.T) int {
				return func(t *testing.T) int {
					t.Helper()
					apiToken, _ := s.IssueApiToken(t, "default", scope)
					return adminUserRequest(t, s, apiToken, method, path).Code
				}
			}
			enable := request(apitokendomain.ScopeAgentsWrite, http.MethodPost, "/api/admin/v1/agents/"+agentID+"/enable")
			stop := map[string]accessStop{
				"Agent の無効化": {name, request(apitokendomain.ScopeAgentsWrite, http.MethodPost, "/api/admin/v1/agents/"+agentID+"/disable"), enable},
				"所有者の無効化": {name, request(apitokendomain.ScopeUsersWrite, http.MethodPost, "/api/admin/v1/users/"+stack.UserID+"/disable"), func(t *testing.T) int {
					t.Helper()
					requireStatus(t, "所有者の再有効化", request(apitokendomain.ScopeUsersWrite, http.MethodPost, "/api/admin/v1/users/"+stack.UserID+"/enable")(t), 2)
					return enable(t)
				}},
				"束縛の解除": {name, request(apitokendomain.ScopeAgentsWrite, http.MethodDelete, "/api/admin/v1/agents/"+agentID+"/credentials/agent-client-"+agentID), nil},
			}[name]
			assertStopSurvivesEpochFailure(t, s, "agent_revocation_epochs", stop, func(t *testing.T) bool {
				t.Helper()
				return s.Introspect(t, "default", token)["active"] == true
			})
			agent, err := s.Agents.FindByID(s.RealmContext(t, "default"), tenancydomain.DefaultTenantID, agentID)
			if err != nil || agent == nil || agent.Status != idmdomain.AgentStatusActive {
				t.Fatalf("agent=%+v err=%v, want Active のまま失効を確かめたこと", agent, err)
			}
		})
	}
}

// 確定の後に反応できずに止まっても、やり直しが失効を外部へ一度だけ伝える。
//
//spec:covers REQ-SHAREDSIGNALS-012: 変更と一緒に進めたエポックは、まだ伝えていない間だけ UserAccessRevoked を発行すること。
func TestRetryingAStopAnnouncesTheRevocationOnce(t *testing.T) {
	t.Parallel()
	s := newUserRevocationStack(t)
	if _, err := s.Users.Update(s.RealmContext(t, "default"), stack.UserID, func(user *userdomain.User) (bool, error) {
		now := time.Now().UTC()
		user.Lifecycle.Status, user.Lifecycle.StatusChangedAt, user.UpdatedAt = idmdomain.UserStatusDisabled, &now, now
		return true, nil
	}); err != nil {
		t.Fatal(err)
	}
	token, _ := s.IssueApiToken(t, "default", apitokendomain.ScopeUsersWrite)
	for range 2 {
		recorder := adminUserRequest(t, s, token, http.MethodPost, "/api/admin/v1/users/"+stack.UserID+"/disable")
		requireStatus(t, "無効化のやり直し", recorder.Code, 2)
	}
	announced := 0
	for _, event := range s.Events.All() {
		if _, ok := event.(*ssdomain.UserAccessRevoked); ok {
			announced++
		}
	}
	if announced != 1 {
		t.Fatalf("UserAccessRevoked=%d, want 1", announced)
	}
}
