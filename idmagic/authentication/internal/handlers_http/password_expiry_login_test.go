package handlers_http_test

// テナントの max_age_days がブラウザーのログインへ届き、期限切れのパスワードのログインを
// パスワードの変更へ誘導すること (REQ-AUTHENTICATION-024) と、ログインとパスワードの変更が
// User の一部の値だけを記録するとき、その直前に管理者が行った無効化を書き戻さないことを、
// Authentication の経路だけで確かめる。期限の判定そのものは password/usecases が確かめる。
//
// ログインは return_to を指定した直接のログインで行い、認可要求を続けない。認可要求を続ける
// ログインは組み立て地点のテストが確かめる。

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	"github.com/ambi/idmagic/idmagic/authentication"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/authentication/internal/testing_server"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

const (
	expiryTestIssuer   = "http://test"
	expiryTestUsername = "alice"
	expiryTestPassword = "demo-password-1234"
	expiryTestReturnTo = "/realms/default/admin"
	expiryGatePath     = "/realms/default/change_password?return_to=%2Frealms%2Fdefault%2Fadmin"
)

// passwordExpiryOptions は有効期限の判定に効く条件である。宣言済みの具体例は
// このどれか 1 つだけを崩した形で書かれている。
type passwordExpiryOptions struct {
	maxAgeDays             int
	passwordChangedDaysAgo int
	// policyUpdatedDaysAgo はポリシーの更新から何日経っているか。0 のときは
	// maxAgeDays + 100 日前、つまり猶予を十分に過ぎた状態にする。
	policyUpdatedDaysAgo int
	// wrapUsers は、組み立てに渡す User の保存先を包む。nil なら包まない。
	wrapUsers func(userports.UserRepository) userports.UserRepository
}

// passwordExpiryServer は、ブラウザーと同じく Cookie を持ち回るクライアントで Authentication の
// 経路を呼ぶ。
type passwordExpiryServer struct {
	url    string
	client *http.Client
	users  userports.UserRepository
	events *[]spec.DomainEvent
}

func newPasswordExpiryServer(t *testing.T, opts passwordExpiryOptions) *passwordExpiryServer {
	t.Helper()
	now := time.Now().UTC()

	tenants := tenancy.NewPostgresModule(pgstore.DB(t)).TenantRepo
	policyUpdatedDaysAgo := opts.policyUpdatedDaysAgo
	if policyUpdatedDaysAgo == 0 {
		policyUpdatedDaysAgo = opts.maxAgeDays + 100
	}
	policyUpdatedAt := now.AddDate(0, 0, -policyUpdatedDaysAgo)
	tenant := &tenancydomain.Tenant{
		ID: tenancydomain.DefaultTenantID, Realm: tenancydomain.DefaultRealm,
		DisplayName: "Default", Status: tenancydomain.TenantStatusActive,
		PasswordPolicyUpdatedAt: &policyUpdatedAt,
		CreatedAt:               policyUpdatedAt, UpdatedAt: policyUpdatedAt,
	}
	if opts.maxAgeDays > 0 {
		maxAgeDays := opts.maxAgeDays
		tenant.PasswordPolicyOverride = &tenancydomain.PasswordPolicyOverride{MaxAgeDays: &maxAgeDays}
	}
	if err := testing_tenant.Put(t.Context(), tenants, tenant); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}

	hasher := testing_passwords.NewHasher()
	hash, err := hasher.Hash(expiryTestPassword)
	if err != nil {
		t.Fatalf("seed password: %v", err)
	}
	users := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	passwordChangedAt := now.AddDate(0, 0, -opts.passwordChangedDaysAgo)
	if err := testing_put.User(context.Background(), users, &userdomain.User{
		ID: pgstore.ID("user_alice"), PreferredUsername: expiryTestUsername, PasswordHash: hash,
		TenantID:  tenancydomain.DefaultTenantID,
		Lifecycle: userdomain.UserLifecycle{PasswordChangedAt: &passwordChangedAt},
		CreatedAt: passwordChangedAt, UpdatedAt: passwordChangedAt,
	}); err != nil {
		t.Fatal(err)
	}
	wiredUsers := users
	postgres := newPostgresAuthentication(t)
	if opts.wrapUsers != nil {
		wiredUsers = opts.wrapUsers(users)
		if race, ok := wiredUsers.(*disableBeforeNextWrite); ok {
			postgres.PasswordChanges = disableBeforePasswordChange{postgres.PasswordChanges, race}
		}
	}

	events := &[]spec.DomainEvent{}
	e := newModuleServer(&testing_server.Server{
		Issuer:     expiryTestIssuer,
		Emit:       func(event spec.DomainEvent) { *events = append(*events, event) },
		TenantRepo: tenants,
		Module: authentication.Module{
			SessionStore:        postgres.SessionStore,
			TrustedDeviceRepo:   postgres.TrustedDeviceRepo,
			PasswordHistoryRepo: postgres.PasswordHistoryRepo,
			PasswordChanges:     postgres.PasswordChanges,
			PasswordHasher:      hasher,
		},
		Routes: authentication.RouteDeps{UserRepo: wiredUsers},
	})
	server := httptest.NewServer(e)
	t.Cleanup(server.Close)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := &http.Client{
		Jar: jar,
		// http.DefaultTransport は、並行するほかのテストの httptest.Server.Close が接続を閉じる。
		Transport:     server.Client().Transport,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return &passwordExpiryServer{url: server.URL, client: client, users: users, events: events}
}

// csrf は path の応答が返す CSRF トークンを受け取る。Cookie はクライアントが持ち回る。
func (s *passwordExpiryServer) csrf(t *testing.T, path string) string {
	t.Helper()
	response, err := s.client.Get(s.url + path)
	if err != nil {
		t.Fatalf("GET %s: %v", path, err)
	}
	defer response.Body.Close()
	var body struct {
		CSRFToken string `json:"csrf_token"`
	}
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil || response.StatusCode != http.StatusOK || body.CSRFToken == "" {
		t.Fatalf("GET %s status=%d csrf=%q err=%v", path, response.StatusCode, body.CSRFToken, err)
	}
	return body.CSRFToken
}

func (s *passwordExpiryServer) post(t *testing.T, path, csrf string, payload any) *http.Response {
	t.Helper()
	body, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, s.url+path, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Csrf-Token", csrf)
	request.Header.Set("Origin", expiryTestIssuer)
	response, err := s.client.Do(request)
	if err != nil {
		t.Fatalf("POST %s: %v", path, err)
	}
	return response
}

// login は return_to を指定した直接のログインを行い、応答の next と redirect_to を返す。
func (s *passwordExpiryServer) login(t *testing.T) map[string]string {
	t.Helper()
	csrf := s.csrf(t, "/realms/default/api/auth/password-reset-context")
	response := s.post(t, "/realms/default/api/auth/login", csrf, map[string]string{
		"username": expiryTestUsername, "password": expiryTestPassword, "return_to": expiryTestReturnTo,
	})
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("login status=%d body=%s", response.StatusCode, body)
	}
	var result map[string]string
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	return result
}

// requiredChange は、変更を待つセッションで必須のパスワードの変更を送り、状態コードと本文を返す。
func (s *passwordExpiryServer) requiredChange(t *testing.T, current, replacement string) (int, map[string]any) {
	t.Helper()
	csrf := s.csrf(t, "/realms/default/api/auth/password-reset-context")
	response := s.post(t, "/realms/default/api/auth/required-password-change", csrf, map[string]string{
		"current_password": current, "new_password": replacement, "return_to": expiryTestReturnTo,
	})
	defer response.Body.Close()
	var body map[string]any
	if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
		t.Fatalf("decode the required change (status=%d): %v", response.StatusCode, err)
	}
	return response.StatusCode, body
}

// accountStatus は、本人の API がこのセッションに返す状態コードを返す。
func (s *passwordExpiryServer) accountStatus(t *testing.T) int {
	t.Helper()
	response, err := s.client.Get(s.url + "/realms/default/api/auth/account")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	return response.StatusCode
}

func (s *passwordExpiryServer) alice(t *testing.T) *userdomain.User {
	t.Helper()
	stored, err := s.users.FindBySub(t.Context(), pgstore.ID("user_alice"))
	if err != nil || stored == nil {
		t.Fatalf("load user: %+v %v", stored, err)
	}
	return stored
}

//spec:covers REQ-AUTHENTICATION-024, EX-AUTHENTICATION-024-01: 期限切れのパスワードでもログイン自体は成立し、update_password が付与されて変更画面へ誘導されること、変更を終えると必須操作が解除されて PasswordChanged が残ることを固定する。
func TestLoginWithExpiredPasswordIsGatedToChangePassword(t *testing.T) {
	server := newPasswordExpiryServer(t, passwordExpiryOptions{maxAgeDays: 90, passwordChangedDaysAgo: 91})

	// 資格情報そのものは受理され、続く画面だけが変わる。
	if result := server.login(t); result["next"] != expiryGatePath || result["redirect_to"] != "" {
		t.Fatalf("login result=%+v, want a change_password gate", result)
	}
	if actions := server.alice(t).Lifecycle.RequiredActions; len(actions) != 1 || actions[0] != "update_password" {
		t.Fatalf("required actions=%v, want [update_password]", actions)
	}

	// ポリシーを満たす新しいパスワードへ変更すると必須操作が解ける。ここまで読まないと、
	// 立てるだけで外さない実装を通してしまい、利用者は変更後も同じ画面へ戻され続ける。
	if status, body := server.requiredChange(t, expiryTestPassword, "fresh-expiry-password-9182"); status != http.StatusOK || body["redirect_to"] != expiryTestReturnTo {
		t.Fatalf("required change status=%d body=%v, want 200 and the original destination", status, body)
	}
	if actions := server.alice(t).Lifecycle.RequiredActions; len(actions) != 0 {
		t.Fatalf("変更後も required actions=%v が残っている", actions)
	}
	if !slices.ContainsFunc(*server.events, func(event spec.DomainEvent) bool { return event.EventType() == "PasswordChanged" }) {
		t.Fatal("PasswordChanged が発行されていない")
	}
}

//spec:covers REQ-AUTHENTICATION-024, EX-AUTHENTICATION-024-04: ポリシーの更新から max_age_days が経過していない間は猶予期間として扱われ、期限切れのパスワードでも update_password が付与されないことを固定する。
func TestLoginWithinThePolicyGracePeriodIsNotGated(t *testing.T) {
	// パスワードは 91 日前、ポリシーの更新は 10 日前。パスワードの側だけを見る実装は
	// ここで必須操作を立ててしまう。
	server := newPasswordExpiryServer(t, passwordExpiryOptions{
		maxAgeDays: 90, passwordChangedDaysAgo: 91, policyUpdatedDaysAgo: 10,
	})
	if result := server.login(t); result["next"] != "" || result["redirect_to"] != expiryTestReturnTo {
		t.Fatalf("login result=%+v, want the normal redirect", result)
	}
	if actions := server.alice(t).Lifecycle.RequiredActions; len(actions) != 0 {
		t.Fatalf("猶予期間内なのに required actions=%v", actions)
	}
}

//spec:covers REQ-AUTHENTICATION-024, EX-AUTHENTICATION-024-02: password_changed_at が 89 日前のログインはそのまま完了し、update_password が付与されないことを固定する。
func TestLoginWithinPasswordMaxAgeIsNotGated(t *testing.T) {
	server := newPasswordExpiryServer(t, passwordExpiryOptions{maxAgeDays: 90, passwordChangedDaysAgo: 89})
	if result := server.login(t); result["next"] != "" || result["redirect_to"] != expiryTestReturnTo {
		t.Fatalf("login result=%+v, want the normal redirect", result)
	}
	if actions := server.alice(t).Lifecycle.RequiredActions; len(actions) != 0 {
		t.Fatalf("required actions=%v, want none", actions)
	}
}

// テナントが期限を設定していなければ、パスワードがどれほど古くても何も変わらない。
//
//spec:covers REQ-AUTHENTICATION-024, EX-AUTHENTICATION-024-03: max_age_days が未設定なら、経過日数によらず update_password が付与されないことを固定する。
func TestLoginWithoutExpiryPolicyIsNeverGated(t *testing.T) {
	server := newPasswordExpiryServer(t, passwordExpiryOptions{passwordChangedDaysAgo: 4000})
	if result := server.login(t); result["next"] != "" || result["redirect_to"] != expiryTestReturnTo {
		t.Fatalf("login result=%+v, want the normal redirect", result)
	}
}

// disableBeforeNextWrite は、armed の間の最初の書き込みの直前に、別の書き手として User を
// 無効化する。無効化は包む前の保存先へ直接書くので、書き込みを行う側からは見えない。
// 競合の窓を、Authentication の次の書き込みの直前に決定的に作る。
type disableBeforeNextWrite struct {
	userports.UserRepository
	armed atomic.Bool
}

func (u *disableBeforeNextWrite) disableFirst(ctx context.Context, sub string) {
	if !u.armed.CompareAndSwap(true, false) {
		return
	}
	user, err := u.FindBySub(ctx, sub)
	if err != nil || user == nil {
		panic("concurrent disable: user not found")
	}
	user.Lifecycle.Status = idmdomain.UserStatusDisabled
	if err := testing_put.User(ctx, u.UserRepository, user); err != nil {
		panic(err)
	}
}

func (u *disableBeforeNextWrite) Create(ctx context.Context, user *userdomain.User) error {
	u.disableFirst(ctx, user.ID)
	return u.UserRepository.Create(ctx, user)
}

func (u *disableBeforeNextWrite) Update(ctx context.Context, sub string, change userports.UserChange) (*userdomain.User, error) {
	u.disableFirst(ctx, sub)
	return u.UserRepository.Update(ctx, sub, change)
}

// disableBeforePasswordChange は、User を直接更新しないパスワードの変更にも、同じ競合の窓を作る。
type disableBeforePasswordChange struct {
	passwordports.PasswordChangeStore
	race *disableBeforeNextWrite
}

func (c disableBeforePasswordChange) ApplyChange(ctx context.Context, change passwordports.PasswordChange) (*passwordports.PasswordChangeResult, error) {
	c.race.disableFirst(ctx, change.UserID)
	return c.PasswordChangeStore.ApplyChange(ctx, change)
}

func wrapWith(race *disableBeforeNextWrite) func(userports.UserRepository) userports.UserRepository {
	return func(inner userports.UserRepository) userports.UserRepository {
		race.UserRepository = inner
		return race
	}
}

//spec:covers REQ-IDMANAGEMENT-010: ログインが最終ログインを記録する直前に管理者が User を無効化しても、ログインの記録が無効化を書き戻さず、User が Disabled のまま残ること。
func TestLoginKeepsADisableMadeWhileItRecordsTheLogin(t *testing.T) {
	race := &disableBeforeNextWrite{}
	server := newPasswordExpiryServer(t, passwordExpiryOptions{wrapUsers: wrapWith(race)})

	csrf := server.csrf(t, "/realms/default/api/auth/password-reset-context")
	race.armed.Store(true)
	response := server.post(t, "/realms/default/api/auth/login", csrf, map[string]string{
		"username": expiryTestUsername, "password": expiryTestPassword, "return_to": expiryTestReturnTo,
	})
	response.Body.Close()

	if race.armed.Load() {
		t.Fatal("前提が壊れている: ログインが User を書かなかった")
	}
	stored := server.alice(t)
	if stored.Lifecycle.Status != idmdomain.UserStatusDisabled {
		t.Fatalf("status=%q, want disabled: the login reverted the concurrent disable", stored.Lifecycle.Status)
	}
	if stored.Lifecycle.LastLoginAt == nil {
		t.Fatal("last_login_at was not recorded")
	}
}

//spec:covers REQ-AUTHENTICATION-024: パスワードの変更が新しいハッシュを保存する直前に管理者が User を無効化しても、変更が無効化を書き戻さず、新しいパスワードと update_password の解除だけが残ること。
func TestPasswordChangeKeepsADisableMadeWhileItSavesTheHash(t *testing.T) {
	race := &disableBeforeNextWrite{}
	server := newPasswordExpiryServer(t, passwordExpiryOptions{
		maxAgeDays: 90, passwordChangedDaysAgo: 91, wrapUsers: wrapWith(race),
	})
	server.login(t)

	const replacement = "fresh-race-password-5524"
	race.armed.Store(true)
	if status, body := server.requiredChange(t, expiryTestPassword, replacement); status != http.StatusOK {
		t.Fatalf("required change status=%d body=%v, want 200", status, body)
	}

	if race.armed.Load() {
		t.Fatal("前提が壊れている: パスワードの変更が User を書かなかった")
	}
	stored := server.alice(t)
	if stored.Lifecycle.Status != idmdomain.UserStatusDisabled {
		t.Fatalf("status=%q, want disabled: the password change reverted the concurrent disable", stored.Lifecycle.Status)
	}
	if ok, err := testing_passwords.NewHasher().Verify(replacement, stored.PasswordHash); err != nil || !ok {
		t.Fatalf("the new password was not stored: ok=%v err=%v", ok, err)
	}
	if len(stored.Lifecycle.RequiredActions) != 0 {
		t.Fatalf("required actions=%v, want update_password cleared", stored.Lifecycle.RequiredActions)
	}
}
