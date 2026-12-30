package usecases

// 認可コードとリフレッシュトークンの状態遷移表から予測し、交換、更新、失効、期限切れの結果と比べる。

import (
	"errors"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/testing_statematrix"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// tokenRefusal は、OAuth のエラーを表の応答の書式で返す。
func tokenRefusal(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		return ""
	}
	oauthErr, ok := errors.AsType[*OAuthError](err)
	if !ok {
		t.Fatal(err)
	}
	return "400 " + oauthErr.Code
}

//spec:covers REQ-OAUTH2-005: AuthorizationCodeRecordLifecycle の表のすべてのセルと乱数の操作列で、交換の結果と状態が表の予測と一致すること。
func TestAuthorizationCodeRecordFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../../testdata/AuthorizationCodeRecordLifecycle.statemachine.json", Seed: 11211, Labels: true,
		New: func(t *testing.T) testing_statematrix.Subject {
			t.Helper()
			return &codeSubject{newExchangeFixture(t, []string{"openid"})}
		},
	}.Check(t)
}

type codeSubject struct{ exchangeFixture }

func (s *codeSubject) exchange(t *testing.T) error {
	t.Helper()
	_, err := ExchangeCodeForToken(testing_tenant.Default(t.Context()), s.deps, ExchangeCodeInput{
		ClientID: "client", Code: s.code.Code, RedirectURI: s.code.RedirectURI,
		CodeVerifier: "verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ",
	})
	return err
}

func (s *codeSubject) expire(t *testing.T) {
	t.Helper()
	expired := *s.code
	expired.IssuedAt, expired.ExpiresAt = time.Now().UTC().Add(-2*time.Minute), time.Now().UTC().Add(-time.Minute)
	if err := s.replaceCode(testing_tenant.Default(t.Context()), &expired); err != nil {
		t.Fatal(err)
	}
}

func (s *codeSubject) Seed(t *testing.T, state string) {
	t.Helper()
	switch state {
	case "Issued":
	case "Redeemed":
		if err := s.exchange(t); err != nil {
			t.Fatal(err)
		}
	case "Expired":
		s.expire(t)
		if err := s.exchange(t); err == nil {
			t.Fatal("期限切れのコードを交換した")
		}
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
}

func (s *codeSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	if cell.Operation != "認可コードの交換" {
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	refusal := ""
	switch cell.Outcome.Condition {
	case "", "期限内":
		refusal = tokenRefusal(t, s.exchange(t))
	case "期限切れ。400 invalid_grant を返す":
		s.expire(t)
		// 遷移のセルが条件の中で述べる応答は、ここで確かめる。
		if got := tokenRefusal(t, s.exchange(t)); got != "400 invalid_grant" {
			t.Fatalf("期限切れのコードの応答 = %q", got)
		}
	default:
		t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
	}
	stored, err := s.codeStore.Find(testing_tenant.Default(t.Context()), s.code.Code)
	if err != nil || stored == nil {
		t.Fatalf("Find = (%v, %v)", stored, err)
	}
	return testing_statematrix.Observation{State: testing_statematrix.StateName(stored.State), Refusal: refusal}
}

//spec:covers REQ-OAUTH2-006: RefreshTokenLifecycle の表のすべてのセルと乱数の操作列で、更新、失効、期限切れの結果と状態が表の予測と一致すること。
func TestRefreshTokenLifecycleFollowsTheStateMatrix(t *testing.T) {
	testing_statematrix.Model{
		Source: "../../../testdata/RefreshTokenLifecycle.statemachine.json", Seed: 11212, Labels: true,
		New: func(t *testing.T) testing_statematrix.Subject {
			t.Helper()
			now := time.Now().UTC()
			return &refreshSubject{refreshFixture: newRefreshFixture(t, nil, now, time.Hour), now: now}
		},
	}.Check(t)
}

type refreshSubject struct {
	refreshFixture
	now time.Time
	// expired は、失効より先に絶対期限が過ぎたことを表す。期限切れは保存せずに判定するので、
	// 先に達した終端の状態をテストが覚える。
	expired bool
}

func (s *refreshSubject) rotate(t *testing.T, now time.Time) error {
	t.Helper()
	_, err := RefreshTokens(testing_tenant.Default(t.Context()), s.deps, RefreshInput{ClientID: "client", RefreshToken: s.token}, now)
	return err
}

func (s *refreshSubject) revoke(t *testing.T) error {
	t.Helper()
	return RevokeToken(testing_tenant.Default(t.Context()), RevokeDeps{RefreshStore: s.deps.RefreshStore}, "client", s.token, s.now)
}

func (s *refreshSubject) Seed(t *testing.T, state string) {
	t.Helper()
	var err error
	switch state {
	case "Active":
	case "Rotated":
		err = s.rotate(t, s.now)
	case "Revoked":
		err = s.revoke(t)
	case "Expired":
		s.expire(t)
	default:
		t.Fatalf("表の状態 %q を置く方法をテストが知らない", state)
	}
	if err != nil {
		t.Fatal(err)
	}
}

func (s *refreshSubject) expire(t *testing.T) {
	t.Helper()
	s.expired = s.state(t) != "Revoked"
	s.now = s.now.Add(time.Hour)
}

func (s *refreshSubject) Apply(t *testing.T, cell testing_statematrix.Cell) testing_statematrix.Observation {
	t.Helper()
	refusal := ""
	switch cell.Operation {
	case "リフレッシュトークンのローテーション":
		switch cell.Outcome.Condition {
		case "", "絶対期限内":
			refusal = tokenRefusal(t, s.rotate(t, s.now))
		case "絶対期限切れ":
			// 期限の後に届いた要求だけを起こし、記録の時刻は進めない。
			refusal = tokenRefusal(t, s.rotate(t, s.record.AbsoluteExpiresAt))
		case "再利用としてファミリー全体を失効させ、400 invalid_grant を返す":
			if got := tokenRefusal(t, s.rotate(t, s.now)); got != "400 invalid_grant" {
				t.Fatalf("再利用の応答 = %q", got)
			}
		default:
			t.Fatalf("表の条件 %q を作る方法をテストが知らない", cell.Outcome.Condition)
		}
	case "トークンの失効":
		refusal = tokenRefusal(t, s.revoke(t))
	case "有効期間の経過":
		if !s.expired {
			s.expire(t)
		}
	default:
		t.Fatalf("表の操作 %q を起こす方法をテストが知らない", cell.Operation)
	}
	return testing_statematrix.Observation{State: s.state(t), Refusal: refusal}
}

func (s *refreshSubject) state(t *testing.T) string {
	t.Helper()
	stored, err := s.deps.RefreshStore.FindByHash(testing_tenant.Default(t.Context()), oauthdomain.HashRefreshToken(s.token))
	if err != nil || stored == nil {
		t.Fatalf("FindByHash = (%v, %v)", stored, err)
	}
	switch {
	case s.expired:
		return "Expired"
	case stored.Revoked:
		return "Revoked"
	case stored.Rotated:
		return "Rotated"
	}
	return "Active"
}
