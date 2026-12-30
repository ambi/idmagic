package handlers_http_test

// 管理者によるリスクのあるサインインの一覧と確認を、本物のログインの経路から確かめる。
// 確認が次のサインインの判定を変えることが目的なので、記録を直接置かずにログインで作る。
// 端末と送信元の組み立ては sign_in_risk_login_test.go が持つ。

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	trusteddevicedomain "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/domain"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

const riskySignInsPath = "/realms/default/api/admin/v1/risky-sign-ins"

type riskySignInBody struct {
	ID                string   `json:"id"`
	UserID            string   `json:"user_id"`
	PreferredUsername string   `json:"preferred_username"`
	RiskLevel         string   `json:"risk_level"`
	RiskSignals       []string `json:"risk_signals"`
	IP                string   `json:"ip"`
	CountryCode       string   `json:"country_code"`
	State             string   `json:"state"`
	ReviewedByUserID  string   `json:"reviewed_by_user_id"`
	ReviewedAt        string   `json:"reviewed_at"`
}

// list は一覧の応答の状態コード、記録、生の本文、ヘッダーを返す。
func (b *riskBrowser) list(t *testing.T, target string) (int, []riskySignInBody, string, http.Header) {
	t.Helper()
	response, err := b.client.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		RiskySignIns []riskySignInBody `json:"risky_sign_ins"`
	}
	_ = json.Unmarshal(raw, &body)
	return response.StatusCode, body.RiskySignIns, string(raw), response.Header
}

// onlyRiskySignIn は、記録が一件であることを確かめて返す。
func (b *riskBrowser) onlyRiskySignIn(t *testing.T) riskySignInBody {
	t.Helper()
	status, rows, raw, _ := b.list(t, b.server.url+riskySignInsPath)
	if status != http.StatusOK || len(rows) != 1 {
		t.Fatalf("list = %d %s, want one risky sign-in", status, raw)
	}
	return rows[0]
}

// adminBrowser は、管理者としてログインした端末を返す。
func (s *riskServer) adminBrowser(t *testing.T) *riskBrowser {
	t.Helper()
	admin := s.browserAt(t, "192.0.2.10")
	if _, _, got := admin.loginAs(t, riskTestAdminUsername, riskTestAdminPassword); got["redirect_to"] != riskTestReturnTo {
		t.Fatalf("admin sign-in = %v, want completion", got)
	}
	return admin
}

// withToken は、Cookie を持たず API アクセストークンで要求を送り、状態コードと problem の code を返す。
func (s *riskServer) withToken(t *testing.T, method, path, token string) (int, string) {
	t.Helper()
	request, err := http.NewRequest(method, s.url+path, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := (&http.Client{Transport: s.transport}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var body struct {
		Type string `json:"type"`
	}
	_ = json.NewDecoder(response.Body).Decode(&body)
	_, code, _ := strings.Cut(body.Type, "error:")
	return response.StatusCode, code
}

func (b *riskBrowser) mustComplete(t *testing.T) {
	t.Helper()
	if _, _, got := b.login(t, riskTestPassword); got["redirect_to"] != riskTestReturnTo {
		t.Fatalf("sign-in = %v, want completion", got)
	}
}

func (s *riskServer) detections() int { return len(riskEvents[*authdomain.SignInRiskDetected](s)) }

//spec:covers REQ-AUTHENTICATION-047: 第二要素を求められて完了していないサインインも、確認の対象として記録する。
//spec:covers REQ-AUTHENTICATION-048: 一覧はユーザー名、水準、信号、IP、確認の状態を返し、ログインセッションの ID とハッシュを返さない。
//spec:covers REQ-AUTHENTICATION-049: 安全の確認の後、同じ端末とネットワークからのサインインはリスクなしになり、再び確認してもイベントを発行しない。
//verify:operation ListRiskySignIns: 一覧の JSON 応答
//verify:operation ConfirmRiskySignInSafe: 確認した記録の JSON 応答と次のサインインの判定
func TestConfirmingARiskySignInSafeMakesTheNextOneUnremarkable(t *testing.T) {
	server := newRiskServer(t, riskServerOptions{
		totpSecret: riskTestSecret,
		rules:      []policydomain.SignInRule{mediumRiskRule()},
	})
	server.browserAt(t, "203.0.113.10").mustComplete(t)
	elsewhere := server.browserAt(t, "198.51.100.7")
	if _, _, got := elsewhere.login(t, riskTestPassword); !strings.HasPrefix(got["next"], "/realms/default/totp") {
		t.Fatalf("risky sign-in = %v, want the TOTP step", got)
	}
	sessionID := riskEvents[*authdomain.SignInRiskDetected](server)[0].SessionID

	admin := server.adminBrowser(t)
	record := admin.onlyRiskySignIn(t)
	if record.UserID != riskTestUserID || record.PreferredUsername != riskTestUsername || record.RiskLevel != "medium" ||
		!slices.Equal(record.RiskSignals, []string{authdomain.SignalUnfamiliarDevice, authdomain.SignalUnfamiliarNetwork}) ||
		record.IP != "198.51.100.7" || record.State != "unreviewed" || record.ReviewedAt != "" {
		t.Fatalf("record = %+v", record)
	}
	if _, _, raw, _ := admin.list(t, server.url+riskySignInsPath); strings.Contains(raw, sessionID) || strings.Contains(raw, "hash") {
		t.Fatalf("list exposes the session id or a hash: %s", raw)
	}

	for range 2 {
		status, _, body := admin.post(t, riskySignInsPath+"/"+record.ID+"/confirm-safe", nil)
		if status != http.StatusOK || body["state"] != "confirmed_safe" || body["reviewed_by_user_id"] != riskTestAdminID || body["reviewed_at"] == "" {
			t.Fatalf("confirm-safe = %d %v", status, body)
		}
	}
	confirmed := riskEvents[*authdomain.RiskySignInConfirmedSafe](server)
	if len(confirmed) != 1 || confirmed[0].RiskySignInID != record.ID || confirmed[0].UserID != riskTestUserID || confirmed[0].ActorUserID != riskTestAdminID {
		t.Fatalf("RiskySignInConfirmedSafe = %+v, want one", confirmed)
	}

	elsewhere.mustComplete(t)
	if got := server.detections(); got != 1 {
		t.Fatalf("detections = %d, want no new one after confirming safe", got)
	}
}

//spec:covers REQ-AUTHENTICATION-050: 侵害の確認は、すべてのセッション、トークン、信頼済みデバイスを失効させ、完了したサインインの端末を見慣れないものに戻す。sessions:write の API アクセストークンでも行える。
//verify:operation ConfirmRiskySignInCompromised: 確認した記録の応答とセッションの失効
func TestConfirmingARiskySignInCompromisedEndsAccessAndForgetsTheDevice(t *testing.T) {
	server := newRiskServer(t, riskServerOptions{})
	ctx := testing_tenant.Default(context.Background())
	now := time.Now().UTC()
	if err := server.module.TrustedDeviceRepo.Create(ctx, &trusteddevicedomain.TrustedDevice{
		ID: pgstore.ID("device-1"), TenantID: tenancydomain.DefaultTenantID, UserID: riskTestUserID, Selector: "selector", VerifierHash: "hash",
		CreatedAt: now, LastUsedAt: now, ExpiresAt: now.Add(time.Hour),
	}); err != nil {
		t.Fatal(err)
	}
	server.browserAt(t, "203.0.113.10").mustComplete(t)
	attacker := server.browserAt(t, "198.51.100.7")
	attacker.mustComplete(t)
	// 対照: 完了したサインインの端末は見慣れたものになり、確認しなければ次は検出されない。
	attacker.mustComplete(t)
	if got := server.detections(); got != 1 {
		t.Fatalf("detections = %d, want only the first sign-in", got)
	}
	sessions, err := server.module.SessionStore.ListBySub(ctx, riskTestUserID, now)
	if err != nil || len(sessions) == 0 {
		t.Fatalf("sessions = %d, %v", len(sessions), err)
	}

	record := server.adminBrowser(t).onlyRiskySignIn(t)
	token := server.identities.IssueApiToken(riskTestAdminID, "sessions:write")
	for range 2 {
		if status, code := server.withToken(t, http.MethodPost, riskySignInsPath+"/"+record.ID+"/confirm-compromised", token); status != http.StatusOK {
			t.Fatalf("confirm-compromised = %d %q", status, code)
		}
	}
	if left, err := server.module.SessionStore.ListBySub(ctx, riskTestUserID, now); err != nil || len(left) != 0 {
		t.Fatalf("sessions left = %d, %v", len(left), err)
	}
	for _, session := range sessions {
		if !slices.Contains(server.tokens.Revoked(), session.ID) {
			t.Fatalf("tokens of session %s were not revoked", session.ID)
		}
	}
	if left, err := server.module.TrustedDeviceRepo.ListActiveByUser(ctx, tenancydomain.DefaultTenantID, riskTestUserID, now); err != nil || len(left) != 0 {
		t.Fatalf("trusted devices left = %d, %v", len(left), err)
	}
	confirmed := riskEvents[*authdomain.RiskySignInConfirmedCompromised](server)
	if len(confirmed) != 1 || confirmed[0].RiskySignInID != record.ID || confirmed[0].ActorUserID != riskTestAdminID {
		t.Fatalf("RiskySignInConfirmedCompromised = %+v, want one", confirmed)
	}

	attacker.mustComplete(t)
	if got := server.detections(); got != 2 {
		t.Fatalf("detections = %d, want the same device to be detected again", got)
	}
}

//spec:covers REQ-AUTHENTICATION-050: 第二要素を待つサインインの侵害を確認すると、そのセッションは第二要素を提示しても完了しない。
func TestConfirmingAPendingSignInCompromisedStopsIt(t *testing.T) {
	server := newRiskServer(t, riskServerOptions{
		totpSecret: riskTestSecret,
		rules:      []policydomain.SignInRule{mediumRiskRule()},
	})
	server.browserAt(t, "203.0.113.10").mustComplete(t)
	attacker := server.browserAt(t, "198.51.100.7")
	attacker.login(t, riskTestPassword)

	admin := server.adminBrowser(t)
	if status, code, _ := admin.post(t, riskySignInsPath+"/"+admin.onlyRiskySignIn(t).ID+"/confirm-compromised", nil); status != http.StatusOK {
		t.Fatalf("confirm-compromised = %d %q", status, code)
	}
	code, err := authentication.GenerateTOTP(riskTestSecret, time.Now().UTC().Unix())
	if err != nil {
		t.Fatal(err)
	}
	if status, _, got := attacker.post(t, "/realms/default/api/auth/totp", map[string]string{
		"code": code, "return_to": riskTestReturnTo,
	}); status == http.StatusOK || got["redirect_to"] != "" {
		t.Fatalf("TOTP after confirming compromised = %d %v, want a refusal", status, got)
	}
}

//spec:covers REQ-AUTHENTICATION-048: admin でない利用者と未知の状態の指定を拒否する。
//spec:covers REQ-AUTHENTICATION-049: API アクセストークンの安全の確認と、存在しない記録を拒否し、状態を変えない。
//spec:covers REQ-AUTHENTICATION-050: 存在しない記録を 404 で拒否する。
//verify:operation ListRiskySignIns: 権限と状態の指定の拒否
//verify:operation ConfirmRiskySignInSafe: スコープ、CSRF、不在の拒否
//verify:operation ConfirmRiskySignInCompromised: スコープ、CSRF、不在の拒否
func TestRiskySignInReviewRefusals(t *testing.T) {
	server := newRiskServer(t, riskServerOptions{})
	server.browserAt(t, "203.0.113.10").mustComplete(t)
	user := server.browserAt(t, "198.51.100.7")
	user.mustComplete(t)
	admin := server.adminBrowser(t)
	record := admin.onlyRiskySignIn(t)
	safe, compromised := riskySignInsPath+"/"+record.ID+"/confirm-safe", riskySignInsPath+"/"+record.ID+"/confirm-compromised"

	write := server.identities.IssueApiToken(riskTestAdminID, "sessions:read", "sessions:write")
	read := server.identities.IssueApiToken(riskTestAdminID, "sessions:read")
	if status, code := server.withToken(t, http.MethodGet, riskySignInsPath, read); status != http.StatusOK {
		t.Fatalf("list with sessions:read = %d %q", status, code)
	}
	for name, c := range map[string]struct{ path, token string }{
		"safe with sessions:write":       {safe, write},
		"compromised with sessions:read": {compromised, read},
	} {
		if status, code := server.withToken(t, http.MethodPost, c.path, c.token); status != http.StatusForbidden || code != "insufficient_scope" {
			t.Errorf("%s = %d %q, want 403 insufficient_scope", name, status, code)
		}
	}
	for _, path := range []string{safe, compromised} {
		if status, code, _ := user.post(t, path, nil); status != http.StatusForbidden || code != "access_denied" {
			t.Errorf("non-admin %s = %d %q, want 403 access_denied", path, status, code)
		}
		missing := strings.Replace(path, record.ID, "00000000-0000-4000-8000-000000000000", 1)
		if status, code, _ := admin.post(t, missing, nil); status != http.StatusNotFound || code != "risky_sign_in_not_found" {
			t.Errorf("missing %s = %d %q, want 404 risky_sign_in_not_found", missing, status, code)
		}
		response, err := admin.client.Post(server.url+path, "application/json", bytes.NewReader(nil))
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusForbidden {
			t.Errorf("%s without a CSRF token = %d, want 403", path, response.StatusCode)
		}
	}
	if status, _, _, _ := user.list(t, server.url+riskySignInsPath); status != http.StatusForbidden {
		t.Errorf("non-admin list = %d, want 403", status)
	}
	if status, _, _, _ := admin.list(t, server.url+riskySignInsPath+"?state=dismissed"); status != http.StatusBadRequest {
		t.Errorf("unknown state = %d, want 400", status)
	}
	if got := admin.onlyRiskySignIn(t); got.State != "unreviewed" {
		t.Fatalf("state after refusals = %q, want unreviewed", got.State)
	}
}

// pageLink は Link ヘッダーの rel の URL を、テストのサーバーへ向けて返す。
func (s *riskServer) pageLink(t *testing.T, header http.Header, rel string) string {
	t.Helper()
	for link := range strings.SplitSeq(header.Get("Link"), ",") {
		target, params, _ := strings.Cut(strings.TrimSpace(link), ">")
		if !strings.Contains(params, `rel="`+rel+`"`) {
			continue
		}
		parsed, err := url.Parse(strings.TrimPrefix(target, "<"))
		if err != nil {
			t.Fatal(err)
		}
		return s.url + riskySignInsPath + "?" + parsed.RawQuery
	}
	t.Fatalf("Link = %q, want rel=%s", header.Get("Link"), rel)
	return ""
}

//spec:covers REQ-AUTHENTICATION-048: 新しい順にページングし、確認の状態で絞り込む。
func TestRiskySignInsArePagedNewestFirstAndFiltered(t *testing.T) {
	server := newRiskServer(t, riskServerOptions{})
	server.browserAt(t, "203.0.113.10").mustComplete(t)
	for _, ip := range []string{"198.51.100.1", "192.0.2.1", "100.64.0.1"} {
		server.browserAt(t, ip).mustComplete(t)
	}
	admin := server.adminBrowser(t)

	var seen []string
	target := server.url + riskySignInsPath + "?limit=1"
	var header http.Header
	for page := range 3 {
		var rows []riskySignInBody
		_, rows, _, header = admin.list(t, target)
		if len(rows) != 1 || header.Get("Pagination-Total-Items") != "3" {
			t.Fatalf("page %d = %+v, total %q", page+1, rows, header.Get("Pagination-Total-Items"))
		}
		seen = append(seen, rows[0].IP)
		if page < 2 {
			target = server.pageLink(t, header, "next")
		}
	}
	if !slices.Equal(seen, []string{"100.64.0.1", "192.0.2.1", "198.51.100.1"}) {
		t.Fatalf("order = %v, want newest first", seen)
	}
	_, previous, _, middle := admin.list(t, server.pageLink(t, header, "prev"))
	if len(previous) != 1 || previous[0].IP != "192.0.2.1" {
		t.Fatalf("previous page = %+v", previous)
	}
	_, last, _, _ := admin.list(t, server.pageLink(t, middle, "last"))
	if len(last) != 1 || last[0].IP != "198.51.100.1" {
		t.Fatalf("last page = %+v", last)
	}

	admin.post(t, riskySignInsPath+"/"+previous[0].ID+"/confirm-safe", nil)
	_, unreviewed, _, _ := admin.list(t, server.url+riskySignInsPath+"?state=unreviewed")
	_, safe, _, _ := admin.list(t, server.url+riskySignInsPath+"?state=confirmed_safe")
	if len(unreviewed) != 2 || len(safe) != 1 || safe[0].ID != previous[0].ID {
		t.Fatalf("unreviewed = %+v, safe = %+v", unreviewed, safe)
	}
}
