package usecases

// 上流との接続のライフサイクルを状態遷移表から予測し、連携、更新、解除、代理実行の結果と比べる。

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
	upstreamoauthdomain "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/domain"
	upstreamoauthports "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/ports"
)

//spec:covers REQ-UPSTREAMOAUTH-013: ConnectionLifecycle の表のすべてのセルと乱数の操作列で、連携、更新、解除、代理実行の結果、状態、イベントが表の予測と一致すること。
func TestConnectionLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../testdata/ConnectionLifecycle.statemachine.json", Seed: 11205,
		New: func(t *testing.T) testing_statematrix.Subject {
			t.Helper()
			f := newFixture(t, "access", "refresh", time.Hour)
			f.deps.Upstream = linkableUpstream{f.upstream}
			return &connectionSubject{fixture: f, last: f.connection(t)}
		},
	}.Check(t)
}

// linkableUpstream は、認可コードをいつでもトークンに換える上流である。
type linkableUpstream struct{ *fakeUpstream }

func (linkableUpstream) ExchangeCode(context.Context, upstreamoauthports.OAuthClient, string, string, string) (upstreamoauthports.TokenResponse, error) {
	hour := time.Hour
	return upstreamoauthports.TokenResponse{AccessToken: "linked", RefreshToken: "refresh", ExpiresIn: &hour}, nil
}

// removedState は、行が残らない終端の状態の表での名前である。
const removedState = "removed"

type connectionSubject struct {
	*fixture
	// last は、対象の接続が最後に active だったときの内容である。始まっていた更新が後から届く場合を起こすのに使う。
	last *upstreamoauthdomain.Connection
}

func (s *connectionSubject) Seed(t *testing.T, state string) {
	t.Helper()
	switch state {
	case string(upstreamoauthdomain.ConnectionActive):
	case string(upstreamoauthdomain.ConnectionReauthorizationRequired):
		if changed, err := s.deps.Connections.MarkReauthorizationRequired(t.Context(), testTenant, s.last.ID, s.last.TokenVersion, s.now); err != nil || !changed {
			t.Fatalf("MarkReauthorizationRequired = (%v, %v)", changed, err)
		}
	case removedState:
		if err := Unlink(t.Context(), s.deps, testTenant, s.connector.ID, testUser); err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
}

func (s *connectionSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	s.events = nil
	var err error
	switch cell.Operation {
	case "再連携":
		s.link(t)
		if cell.State == removedState {
			// 表の条件のとおり、解除した接続は戻らず、別の行ができる。新しい行は対象の接続ではないので除く。
			created := s.connection(t)
			if created == nil || created.ID == s.last.ID {
				t.Fatalf("解除の後の連携が作った接続 = %+v", created)
			}
			if _, err := s.deps.Connections.Delete(t.Context(), testTenant, s.connector.ID, testUser); err != nil {
				t.Fatal(err)
			}
			s.events = nil
		}
	case "更新の成功":
		s.refresh(t, cell.State, func(string) (upstreamoauthports.TokenResponse, error) {
			hour := time.Hour
			return upstreamoauthports.TokenResponse{AccessToken: "refreshed", ExpiresIn: &hour}, nil
		})
	case "再認可が必要な更新の失敗":
		s.refresh(t, cell.State, func(string) (upstreamoauthports.TokenResponse, error) {
			return upstreamoauthports.TokenResponse{}, &upstreamoauthports.TokenEndpointError{Status: 400, OAuthError: "invalid_grant"}
		})
	case "解除":
		err = Unlink(t.Context(), s.deps, testTenant, s.connector.ID, testUser)
	case "代理実行":
		_, err = s.execute()
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	refusal := ""
	switch {
	case err == nil:
	case errors.Is(err, ErrConnectionNotFound):
		refusal = "404 connection_not_found"
	case errors.Is(err, ErrReauthorizationRequired):
		refusal = "409 connection_reauthorization_required"
	default:
		t.Fatal(err)
	}
	state := removedState
	if stored := s.connection(t); stored != nil {
		state = string(stored.Status)
		if stored.Status == upstreamoauthdomain.ConnectionActive {
			s.last = stored
		}
	}
	return testing_statematrix.Observation{State: state, Refusal: refusal, Events: s.eventTypes()}
}

func (s *connectionSubject) link(t *testing.T) {
	t.Helper()
	const redirect = "https://gateway.example.com/callback"
	authorization, err := StartLink(t.Context(), s.deps, StartLinkInput{TenantID: testTenant, ConnectorID: s.connector.ID, UserID: testUser, RedirectURI: redirect})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(authorization)
	if err != nil {
		t.Fatal(err)
	}
	result, err := CompleteLink(t.Context(), s.deps, CompleteLinkInput{
		TenantID: testTenant, ConnectorID: s.connector.ID, UserID: testUser, State: parsed.Query().Get("state"), Code: "code", RedirectURI: redirect,
	})
	if err != nil || result != LinkResultLinked {
		t.Fatalf("CompleteLink = (%s, %v)", result, err)
	}
}

// refresh は、接続が active だったときに始まった更新を終わらせる。active でなければ、更新の間に
// 接続が変わった場合にあたるので、結果を保存せずに読み直しか一時的な失敗へ進むことも確かめる。
func (s *connectionSubject) refresh(t *testing.T, state string, respond func(string) (upstreamoauthports.TokenResponse, error)) {
	t.Helper()
	s.upstream.refresh = respond
	if state == string(upstreamoauthdomain.ConnectionActive) {
		if acquired, err := s.deps.Connections.AcquireRefreshLease(t.Context(), testTenant, s.last.ID, s.last.TokenVersion, s.now, s.now.Add(refreshLease)); err != nil || !acquired {
			t.Fatalf("AcquireRefreshLease = (%v, %v)", acquired, err)
		}
	}
	_, err := refreshConnection(t.Context(), s.deps, s.connector, s.last)
	if state != string(upstreamoauthdomain.ConnectionActive) && !errors.Is(err, errRefreshRaced) && !errors.Is(err, ErrTemporarilyUnavailable) {
		t.Fatalf("状態 %s の接続への更新 = %v", state, err)
	}
}
