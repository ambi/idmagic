package handlers_http_test

// アカウント API とメールアドレス確認が宣言する拒否について、応答と
// 「拒否が変えなかった状態」の両方を確かめる。組み立てとヘルパーは
// refusal_effects_test.go が持つ。
//
// ここで守られているのはスコープと二重送信 CSRF である。いずれも use case を直接呼ぶ
// テストでは 1 つも通らない。トークンのテナント束縛と主体の照合は ApiTokens が持つので、
// 組み立て地点のテストが確かめる。

import (
	"net/http"
	"regexp"
	"testing"

	apitokendomain "github.com/ambi/idmagic/idmagic/apitoken/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// emailChangeTokenPattern はメール本文の確認リンクからトークンを取り出す。
var emailChangeTokenPattern = regexp.MustCompile(`token=([A-Za-z0-9_-]+)`)

// 拒否され、プロフィールもメールアドレスの変更申請も残らない。
//
// 変更申請は 204 で終わるので、応答からは拒否と成功を見分けられない。申請が
// 生む副作用 (確認メールの送信) を数えて、拒否が何も起こしていないことを読む。
//
//spec:covers EX-IDMANAGEMENT-002-02: `account:read` だけの API アクセストークンによる変更操作は
func TestAccountReadScopeChangesNoProfileAndRequestsNoEmailChange(t *testing.T) {
	fixture := newIdmRefusalServer(t)
	readOnly := fixture.issueApiToken(
		t, idmRefusalAlice, apitokendomain.ScopeAccountRead,
	)
	before := *fixture.user(t, idmRefusalAlice)

	renamed := fixture.send(t, idmRefusalRequest{
		method: http.MethodPatch, path: "/api/account/v1/profile", bearer: readOnly,
		body: map[string]any{"name": "renamed-by-account-read"},
	})
	if renamed.Code != http.StatusForbidden {
		t.Fatalf("account:read の変更が status=%d body=%s, want 403", renamed.Code, renamed.Body.String())
	}
	if code := idmProblemCode(t, renamed); code != "insufficient_scope" {
		t.Fatalf("error code=%q, want insufficient_scope", code)
	}
	// 拒否が何も変えていないこと。表示名も更新時刻も動いていない。
	after := fixture.user(t, idmRefusalAlice)
	if after.Name == nil || *after.Name != *before.Name || !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Fatalf("拒否されたのにプロフィールが変わった: name=%v updated_at=%s", after.Name, after.UpdatedAt)
	}

	changed := fixture.send(t, idmRefusalRequest{
		method: http.MethodPost, path: "/api/account/v1/email/change-request", bearer: readOnly,
		body: map[string]any{"new_email": "moved@example.test"},
	})
	if changed.Code != http.StatusForbidden {
		t.Fatalf("account:read の変更申請が status=%d body=%s, want 403", changed.Code, changed.Body.String())
	}
	// 拒否が申請を残していないこと。確認メールが 1 通も送られていない。
	if sent := len(fixture.emails.Sent); sent != 0 {
		t.Fatalf("拒否されたのに確認メールが %d 通送られた", sent)
	}

	// 対照: account:write を持つトークンなら同じ 2 つが通る。
	writable := fixture.issueApiToken(
		t, idmRefusalAlice, apitokendomain.ScopeAccountWrite,
	)
	if accepted := fixture.send(t, idmRefusalRequest{
		method: http.MethodPatch, path: "/api/account/v1/profile", bearer: writable,
		body: map[string]any{"name": "renamed-by-account-write"},
	}); accepted.Code != http.StatusOK {
		t.Fatalf("前提が壊れている: account:write の変更が status=%d body=%s", accepted.Code, accepted.Body.String())
	}
	if accepted := fixture.send(t, idmRefusalRequest{
		method: http.MethodPost, path: "/api/account/v1/email/change-request", bearer: writable,
		body: map[string]any{"new_email": "moved@example.test"},
	}); accepted.Code != http.StatusNoContent {
		t.Fatalf("前提が壊れている: account:write の変更申請が status=%d body=%s", accepted.Code, accepted.Body.String())
	}
	if sent := len(fixture.emails.Sent); sent != 1 {
		t.Fatalf("前提が壊れている: account:write でも確認メールが %d 通", sent)
	}
}

// `InvalidRequestError` で拒否され、メールアドレスは確認済みにならない。
//
// 確認は一度きりのトークンを消費する。したがって「拒否が変えなかったもの」には、
// 対象のメールアドレスに加えて、そのトークンが今も使えることが含まれる。
// 拒否のついでにトークンを消費する実装は、状態だけを見ると成功と区別できない。
//
//spec:covers EX-IDMANAGEMENT-003-02: CSRF トークンと Cookie が一致しないメールアドレスの確認は
func TestEmailConfirmationWithMismatchedCSRFVerifiesNothing(t *testing.T) {
	fixture := newIdmRefusalServer(t)
	alice := fixture.seedSession(t, "sess-alice-email", tenancydomain.DefaultTenantID, idmRefusalAlice, withFreshStepUp)

	// 未認証でも開かれる確認画面が CSRF 境界を張る。ここは正常系の前提。
	verifyContext := fixture.send(t, idmRefusalRequest{
		method: http.MethodGet, path: "/api/account/v1/email/verify-context",
	})
	if verifyContext.Code != http.StatusOK {
		t.Fatalf("前提が壊れている: 確認の文脈が status=%d body=%s", verifyContext.Code, verifyContext.Body.String())
	}

	requested := fixture.send(t, idmRefusalRequest{
		method: http.MethodPost, path: "/api/account/v1/email/change-request",
		sessionID: alice, csrf: idmRefusalCSRF, body: map[string]any{"new_email": "moved@example.test"},
	})
	if requested.Code != http.StatusNoContent {
		t.Fatalf("前提が壊れている: 変更申請が status=%d body=%s", requested.Code, requested.Body.String())
	}
	if len(fixture.emails.Sent) != 1 {
		t.Fatalf("前提が壊れている: 確認メールが %d 通", len(fixture.emails.Sent))
	}
	match := emailChangeTokenPattern.FindStringSubmatch(fixture.emails.Sent[0].Text)
	if match == nil {
		t.Fatalf("確認メールにトークンが無い: %s", fixture.emails.Sent[0].Text)
	}
	token := match[1]

	refused := fixture.send(t, idmRefusalRequest{
		method: http.MethodPost, path: "/api/account/v1/email/verify",
		csrf: idmRefusalCSRF, csrfCookie: idmRefusalCSRF + "-other",
		body: map[string]any{"token": token},
	})
	if refused.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s, want 403", refused.Code, refused.Body.String())
	}
	if code := idmProblemCode(t, refused); code != "csrf_failed" {
		t.Fatalf("error code=%q, want csrf_failed", code)
	}
	// 拒否が何も変えていないこと。プライマリメールアドレスは元のままである。
	if email := fixture.user(t, idmRefusalAlice).Email; email == nil || *email != idmRefusalAlice+"@example.test" {
		t.Fatalf("CSRF を拒否したのにメールアドレスが変わった: %v", email)
	}

	// 対照: 同じトークンを一致した CSRF で送ると確認は通る。拒否がトークンを
	// 消費していれば、ここで通らない。
	accepted := fixture.send(t, idmRefusalRequest{
		method: http.MethodPost, path: "/api/account/v1/email/verify",
		csrf: idmRefusalCSRF, body: map[string]any{"token": token},
	})
	if accepted.Code != http.StatusOK {
		t.Fatalf("前提が壊れている: 一致した CSRF の確認が status=%d body=%s", accepted.Code, accepted.Body.String())
	}
	if email := fixture.user(t, idmRefusalAlice).Email; email == nil || *email != "moved@example.test" {
		t.Fatalf("前提が壊れている: 一致した CSRF でもメールアドレスが変わらない: %v", email)
	}
}
