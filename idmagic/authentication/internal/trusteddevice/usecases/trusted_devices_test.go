package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	trusteddevicedomain "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/domain"
	trusteddeviceports "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

var (
	testTenant = pgstore.ID("tenant-a")
	testUser   = pgstore.ID("user")
)

const (
	testMaxAge = 30 * 24 * time.Hour
)

func testDeps(t *testing.T) (Deps, *[]spec.DomainEvent) {
	t.Helper()
	pgstore.SeedUsers(t, testTenant, testUser)
	events := &[]spec.DomainEvent{}
	return Deps{
		Repo: pgstore.NewTrustedDeviceRepository(t),
		Emit: func(event spec.DomainEvent) { *events = append(*events, event) },
	}, events
}

func issue(t *testing.T, deps Deps, factor string, now time.Time) string {
	t.Helper()
	cookie, err := Issue(context.Background(), deps, testTenant, testUser, factor, "", testMaxAge, now)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	return cookie
}

// verifier が回転する。
//
//spec:covers REQ-AUTHENTICATION-026: 記憶した端末は次のログインで第二要素を省略でき、利用のたびに
func TestEvaluateTrustsTheIssuedCookieAndRotatesIt(t *testing.T) {
	deps, events := testDeps(t)
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	cookie := issue(t, deps, "otp", now)
	if cookie == "" {
		t.Fatal("Issue returned no cookie for a genuine second factor")
	}

	result, err := Evaluate(context.Background(), deps, testTenant, testUser, cookie, testMaxAge, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if !result.Trusted {
		t.Fatal("a freshly issued cookie must be trusted")
	}
	if result.RotatedCookie == "" || result.RotatedCookie == cookie {
		t.Fatalf("RotatedCookie = %q, want a rotated value", result.RotatedCookie)
	}
	if len(*events) != 1 {
		t.Fatalf("events = %d, want exactly one TrustedDeviceRegistered", len(*events))
	}
	if got := (*events)[0].EventType(); got != "TrustedDeviceRegistered" {
		t.Fatalf("event = %s, want TrustedDeviceRegistered", got)
	}
}

// 記憶しない。
//
//spec:covers REQ-AUTHENTICATION-026, EX-AUTHENTICATION-026-03, EX-AUTHENTICATION-026-04: 第二要素として復旧コードを消費した場合と、パスワードだけで認証が完了した場合のどちらでも、同意があっても端末を記憶しないことを固定する。
func TestIssueRefusesRecoveryCodeAndDisabledTenants(t *testing.T) {
	deps, _ := testDeps(t)
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)

	if cookie := issue(t, deps, "rc", now); cookie != "" {
		t.Fatal("a recovery-code login must never remember the device")
	}
	if cookie := issue(t, deps, "pwd", now); cookie != "" {
		t.Fatal("a password-only login must never remember the device")
	}
	cookie, err := Issue(context.Background(), deps, testTenant, testUser, "otp", "", 0, now)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if cookie != "" {
		t.Fatal("a tenant with the feature disabled must never remember the device")
	}
}

//spec:covers REQ-AUTHENTICATION-027: 回転前の古い cookie は次の正規利用で無効になる。
func TestEvaluateRejectsTheCookieFromBeforeRotation(t *testing.T) {
	deps, _ := testDeps(t)
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	stolen := issue(t, deps, "otp", now)

	if _, err := Evaluate(context.Background(), deps, testTenant, testUser, stolen, testMaxAge, now.Add(time.Hour)); err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	result, err := Evaluate(context.Background(), deps, testTenant, testUser, stolen, testMaxAge, now.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if result.Trusted {
		t.Fatal("the pre-rotation cookie must stop working after a legitimate use")
	}
}

// いずれも第二要素を省略できない。
//
//spec:covers REQ-AUTHENTICATION-027, EX-AUTHENTICATION-027-02, EX-AUTHENTICATION-027-04: 直近利用から idle 期限を過ぎた cookie と、別テナントの realm で発行された cookie のどちらも信頼されないことを固定する。絶対期限と改竄は同じ表で併せて見る。
func TestEvaluateFailsClosedOnEveryMismatch(t *testing.T) {
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	otherTenant := pgstore.ID("tenant-b")
	otherUser := pgstore.ID("other-user")

	cases := []struct {
		name             string
		tenantID, userID string
		mutate           func(cookie string) string
		at               time.Time
	}{
		{"absolute expiry", testTenant, testUser, nil, now.Add(testMaxAge + time.Hour)},
		{"idle expiry", testTenant, testUser, nil, now.Add(31 * 24 * time.Hour)},
		{"other tenant", otherTenant, testUser, nil, now.Add(time.Hour)},
		{"other user", testTenant, otherUser, nil, now.Add(time.Hour)},
		{"tampered verifier", testTenant, testUser, func(cookie string) string {
			selector, _, _ := trusteddevicedomain.ParseCookie(cookie)
			return trusteddevicedomain.FormatCookie(selector, "forged-verifier")
		}, now.Add(time.Hour)},
		{"malformed cookie", testTenant, testUser, func(string) string { return "not-a-cookie" }, now.Add(time.Hour)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			deps, _ := testDeps(t)
			cookie := issue(t, deps, "otp", now)
			if tc.mutate != nil {
				cookie = tc.mutate(cookie)
			}
			result, err := Evaluate(context.Background(), deps, tc.tenantID, tc.userID, cookie, testMaxAge, tc.at)
			if err != nil {
				t.Fatalf("Evaluate: %v", err)
			}
			if result.Trusted {
				t.Fatal("the device must not be trusted")
			}
		})
	}
}

// idle 期限は絶対期限より短いテナントでも絶対期限を追い越さない (30 日の既定より
// 短い有効期間を設定したテナントでは絶対期限の側が先に効く)。
func TestEvaluateHonorsAShortTenantLifetime(t *testing.T) {
	deps, _ := testDeps(t)
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	shortMaxAge := 24 * time.Hour
	cookie, err := Issue(context.Background(), deps, testTenant, testUser, "otp", "", shortMaxAge, now)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	result, err := Evaluate(context.Background(), deps, testTenant, testUser, cookie, shortMaxAge, now.Add(25*time.Hour))
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if result.Trusted {
		t.Fatal("a device past the tenant's short absolute lifetime must not be trusted")
	}
}

//spec:covers REQ-AUTHENTICATION-028: 資格情報が変わると全デバイスが失効し、以後は第二要素が要る。
func TestRevokeAllForUserRevokesEveryDevice(t *testing.T) {
	deps, events := testDeps(t)
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	first := issue(t, deps, "otp", now)
	second := issue(t, deps, "webauthn", now)

	if err := RevokeAllForUser(
		context.Background(), deps, testTenant, testUser, spec.TrustedDevicePasswordChange, now.Add(time.Hour),
	); err != nil {
		t.Fatalf("RevokeAllForUser: %v", err)
	}

	for _, cookie := range []string{first, second} {
		result, err := Evaluate(context.Background(), deps, testTenant, testUser, cookie, testMaxAge, now.Add(2*time.Hour))
		if err != nil {
			t.Fatalf("Evaluate: %v", err)
		}
		if result.Trusted {
			t.Fatal("a revoked device must never be trusted again")
		}
	}
	devices, err := ListActive(context.Background(), deps, testTenant, testUser, now.Add(2*time.Hour))
	if err != nil {
		t.Fatalf("ListActive: %v", err)
	}
	if len(devices) != 0 {
		t.Fatalf("active devices = %d, want 0", len(devices))
	}
	revoked := 0
	for _, event := range *events {
		if event.EventType() == "TrustedDeviceRevoked" {
			revoked++
		}
	}
	if revoked != 2 {
		t.Fatalf("TrustedDeviceRevoked events = %d, want 2", revoked)
	}
}

// 一括失効の再送は idempotent で、二重のイベントを出さない。
func TestRevokeAllForUserIsIdempotent(t *testing.T) {
	deps, events := testDeps(t)
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	issue(t, deps, "otp", now)

	for range 2 {
		if err := RevokeAllForUser(
			context.Background(), deps, testTenant, testUser, spec.TrustedDeviceMfaChange, now.Add(time.Hour),
		); err != nil {
			t.Fatalf("RevokeAllForUser: %v", err)
		}
	}
	revoked := 0
	for _, event := range *events {
		if event.EventType() == "TrustedDeviceRevoked" {
			revoked++
		}
	}
	if revoked != 1 {
		t.Fatalf("TrustedDeviceRevoked events = %d, want 1", revoked)
	}
}

//spec:covers REQ-AUTHENTICATION-029, EX-AUTHENTICATION-029-03: 失効済みの端末へ同じ失効を再送しても成功し、最初の失効時刻が保たれることを固定する。他人の端末は見つからない。
func TestRevokeOneScopesToTheOwnerAndIsIdempotent(t *testing.T) {
	deps, _ := testDeps(t)
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	issue(t, deps, "otp", now)
	devices, err := ListActive(context.Background(), deps, testTenant, testUser, now)
	if err != nil || len(devices) != 1 {
		t.Fatalf("ListActive = %v (err %v), want exactly one device", devices, err)
	}
	deviceID := devices[0].ID

	ctx := context.Background()
	if err := RevokeOne(ctx, deps, testTenant, testUser, deviceID, spec.TrustedDeviceSelfRevoke, now.Add(time.Hour)); err != nil {
		t.Fatalf("RevokeOne: %v", err)
	}
	revoked, err := deps.Repo.FindByID(ctx, testTenant, testUser, deviceID)
	if err != nil || revoked == nil || revoked.RevokedAt == nil {
		t.Fatalf("device=%+v err=%v", revoked, err)
	}
	firstRevokedAt := *revoked.RevokedAt

	if err := RevokeOne(ctx, deps, testTenant, testUser, deviceID, spec.TrustedDeviceSelfRevoke, now.Add(2*time.Hour)); err != nil {
		t.Fatalf("re-revoking must be idempotent: %v", err)
	}
	// 「成功として扱われる」だけを戻り値で読むと、2 度目に時刻を上書きする実装を通す。
	again, err := deps.Repo.FindByID(ctx, testTenant, testUser, deviceID)
	if err != nil || again == nil || again.RevokedAt == nil {
		t.Fatalf("device=%+v err=%v", again, err)
	}
	if !again.RevokedAt.Equal(firstRevokedAt) {
		t.Fatalf("revoked_at=%s, want %s (初回の値)", again.RevokedAt, firstRevokedAt)
	}
	other := pgstore.ID("other-user")
	if err := RevokeOne(ctx, deps, testTenant, other, deviceID, spec.TrustedDeviceSelfRevoke, now); !errors.Is(err, ErrTrustedDeviceNotFound) {
		t.Fatalf("err = %v, want ErrTrustedDeviceNotFound for another user's device", err)
	}
}

// Repo が未配線の環境では、発行も評価も静かに no-op になり MFA を弱めない。
func TestUnwiredRepositoryNeverTrustsADevice(t *testing.T) {
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)

	cookie, err := Issue(context.Background(), Deps{}, testTenant, testUser, "otp", "", testMaxAge, now)
	if err != nil || cookie != "" {
		t.Fatalf("Issue = %q (err %v), want no cookie", cookie, err)
	}
	result, err := Evaluate(context.Background(), Deps{}, testTenant, testUser, "a.b", testMaxAge, now)
	if err != nil || result.Trusted {
		t.Fatalf("Evaluate = %+v (err %v), want an untrusted result", result, err)
	}
}

// 無効化の呼び出し側が自分の発行先で発行できるよう、失効した端末ごとのイベントを返し、自分では発行しない。
func TestUserDeviceRevokerReturnsOneRevokedEventPerDevice(t *testing.T) {
	deps, events := testDeps(t)
	now := time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	issue(t, deps, "otp", now)
	issue(t, deps, "otp", now)
	*events = nil

	revoked, err := UserDeviceRevoker{Repo: deps.Repo}.RevokeAllForUser(
		context.Background(), testTenant, testUser, spec.TrustedDeviceAccountDisabled, now.Add(time.Hour))
	if err != nil {
		t.Fatalf("RevokeAllForUser: %v", err)
	}
	if len(*events) != 0 {
		t.Fatalf("revoker emitted %d event(s) itself, want none", len(*events))
	}
	if len(revoked) != 2 {
		t.Fatalf("revoked events = %d, want 2", len(revoked))
	}
	for _, event := range revoked {
		got, ok := event.(*trusteddevicedomain.TrustedDeviceRevoked)
		if !ok || got.UserID != testUser || got.Reason != spec.TrustedDeviceAccountDisabled || !got.At.Equal(now.Add(time.Hour)) {
			t.Fatalf("event = %+v, want TrustedDeviceRevoked for %s with account_disabled", event, testUser)
		}
	}
}

// revokedDuringEvaluation は、照合が端末を読んだ直後に、別の要求による一括の失効を確定させる。
type revokedDuringEvaluation struct {
	trusteddeviceports.TrustedDeviceRepository
	revoke func()
}

func (r revokedDuringEvaluation) FindBySelector(ctx context.Context, tenantID, selector string) (*trusteddevicedomain.TrustedDevice, error) {
	device, err := r.TrustedDeviceRepository.FindBySelector(ctx, tenantID, selector)
	r.revoke()
	return device, err
}

//spec:covers EX-AUTHENTICATION-027-06, REQ-AUTHENTICATION-028: 照合の途中で確定した失効が残り、その照合も、同じ端末の次の照合も信頼せず、新しい cookie を返さないこと。
func TestEvaluateKeepsARevocationCommittedDuringTheEvaluation(t *testing.T) {
	deps, _ := testDeps(t)
	ctx, now := context.Background(), time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	cookie := issue(t, deps, "otp", now)
	revokedAt := now.Add(time.Hour)
	racing := deps
	racing.Repo = revokedDuringEvaluation{deps.Repo, func() {
		revoked, err := deps.Repo.RevokeAllForUser(ctx, testTenant, testUser, spec.TrustedDeviceAdminRevoke, revokedAt)
		if err != nil || len(revoked) != 1 {
			t.Fatalf("RevokeAllForUser = (%d, %v)", len(revoked), err)
		}
	}}

	result, err := Evaluate(ctx, racing, testTenant, testUser, cookie, testMaxAge, revokedAt)
	if err != nil {
		t.Fatalf("Evaluate: %v", err)
	}
	if result.Trusted || result.RotatedCookie != "" {
		t.Errorf("result = %+v, want an untrusted device without a cookie", result)
	}
	selector, _, _ := trusteddevicedomain.ParseCookie(cookie)
	stored, err := deps.Repo.FindBySelector(ctx, testTenant, selector)
	if err != nil || stored == nil {
		t.Fatalf("FindBySelector = (%+v, %v)", stored, err)
	}
	if stored.RevokedAt == nil || !stored.RevokedAt.Equal(revokedAt) || stored.RevokeReason == nil || *stored.RevokeReason != spec.TrustedDeviceAdminRevoke {
		t.Errorf("stored revocation = (%v, %v), want the committed one", stored.RevokedAt, stored.RevokeReason)
	}
	for _, presented := range []string{cookie, result.RotatedCookie} {
		if again, err := Evaluate(ctx, deps, testTenant, testUser, presented, testMaxAge, revokedAt.Add(time.Minute)); err != nil || again.Trusted {
			t.Errorf("next Evaluate = (%+v, %v), want untrusted", again, err)
		}
	}
}

// revokedAfterLoad は、個別の失効が端末を読んだ直後に、別の要求による一括の失効を確定させる。
type revokedAfterLoad struct {
	trusteddeviceports.TrustedDeviceRepository
	revoke func()
}

func (r revokedAfterLoad) FindByID(ctx context.Context, tenantID, userID, deviceID string) (*trusteddevicedomain.TrustedDevice, error) {
	device, err := r.TrustedDeviceRepository.FindByID(ctx, tenantID, userID, deviceID)
	r.revoke()
	return device, err
}

//spec:covers REQ-AUTHENTICATION-029: 個別の失効の途中で確定した別の失効の時刻と理由が残り、重ねてイベントを発行しないこと。
func TestRevokeOneKeepsARevocationCommittedAfterTheLoad(t *testing.T) {
	deps, events := testDeps(t)
	ctx, now := context.Background(), time.Date(2026, 8, 15, 12, 0, 0, 0, time.UTC)
	selector, _, _ := trusteddevicedomain.ParseCookie(issue(t, deps, "otp", now))
	device, err := deps.Repo.FindBySelector(ctx, testTenant, selector)
	if err != nil || device == nil {
		t.Fatalf("FindBySelector = (%+v, %v)", device, err)
	}
	*events = (*events)[:0]
	first := now.Add(time.Hour)
	racing := deps
	racing.Repo = revokedAfterLoad{deps.Repo, func() {
		revoked, err := deps.Repo.RevokeAllForUser(ctx, testTenant, testUser, spec.TrustedDeviceAdminRevoke, first)
		if err != nil || len(revoked) != 1 {
			t.Fatalf("RevokeAllForUser = (%d, %v)", len(revoked), err)
		}
	}}

	if err := RevokeOne(ctx, racing, testTenant, testUser, device.ID, spec.TrustedDeviceSelfRevoke, first.Add(time.Minute)); err != nil {
		t.Fatalf("RevokeOne: %v", err)
	}
	stored, err := deps.Repo.FindByID(ctx, testTenant, testUser, device.ID)
	if err != nil || stored == nil {
		t.Fatalf("FindByID = (%+v, %v)", stored, err)
	}
	if stored.RevokedAt == nil || !stored.RevokedAt.Equal(first) || stored.RevokeReason == nil || *stored.RevokeReason != spec.TrustedDeviceAdminRevoke {
		t.Errorf("stored revocation = (%v, %v), want the first one", stored.RevokedAt, stored.RevokeReason)
	}
	if len(*events) != 0 {
		t.Errorf("events = %d, want none", len(*events))
	}
}
