package usecases_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"

	totpusecases "github.com/ambi/idmagic/idmagic/authentication/internal/totp/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	mfausecases "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/usecases"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

func newMfaDeps(t *testing.T) (mfausecases.AccountMfaDeps, userports.UserRepository, *[]spec.DomainEvent) {
	t.Helper()
	ctx := testing_tenant.Default(context.Background())
	userRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	if err := testing_put.User(ctx, userRepo, &userdomain.User{
		ID: pgstore.ID("user-alice"), TenantID: pgstore.DefaultTenant, PreferredUsername: "alice", PasswordHash: "unused",
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	var events []spec.DomainEvent
	deps := mfausecases.AccountMfaDeps{
		TrustedDevices: trusteddeviceusecases.UserDeviceRevoker{Repo: pgstore.NewTrustedDeviceRepository(t)},
		UserRepo:       userRepo, MfaFactorRepo: pgstore.NewMfaFactorRepository(t),
		Emit:   func(e spec.DomainEvent) { events = append(events, e) },
		Issuer: "http://idp.test",
	}
	return deps, userRepo, &events
}

//spec:covers REQ-AUTHENTICATION-011, EX-AUTHENTICATION-011-01: 登録の開始がシークレットとアカウント名を返し、そのシークレットに対する正しいコードでの確定が認証要素を保存して MFA 状態を登録済みにし、MfaFactorEnrolled を発行することを固定する。
func TestTOTPEnrollmentConfirmPersistsFactorAndFlag(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, userRepo, events := newMfaDeps(t)
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)

	start, err := mfausecases.StartTOTPEnrollment(ctx, deps, pgstore.ID("user-alice"))
	if err != nil {
		t.Fatal(err)
	}
	if start.Secret == "" || start.OTPAuthURI == "" {
		t.Fatalf("incomplete enrollment start: %#v", start)
	}
	// アカウント名は認証器アプリに表示される識別で、URI にも入っていないと
	// 利用者は同じ発行者の複数アカウントを見分けられない。
	if start.AccountName != "alice" || !strings.Contains(start.OTPAuthURI, "alice") {
		t.Fatalf("account name=%q uri=%q", start.AccountName, start.OTPAuthURI)
	}

	code, err := totpusecases.GenerateTOTP(start.Secret, now.Unix())
	if err != nil {
		t.Fatal(err)
	}
	if err := mfausecases.ConfirmTOTPEnrollment(ctx, deps, mfausecases.ConfirmTOTPEnrollmentInput{
		Sub: pgstore.ID("user-alice"), Secret: start.Secret, Code: code, Now: now,
	}); err != nil {
		t.Fatal(err)
	}

	factor, _ := deps.MfaFactorRepo.Find(ctx, pgstore.ID("user-alice"), spec.MfaFactorTOTP)
	if factor == nil || factor.Secret == nil || *factor.Secret != start.Secret {
		t.Fatalf("factor not persisted: %#v", factor)
	}
	stored, _ := userRepo.FindBySub(ctx, pgstore.ID("user-alice"))
	if !stored.MfaEnrolled {
		t.Fatal("MfaEnrolled flag not set")
	}
	if len(*events) != 1 || (*events)[0].EventType() != "MfaFactorEnrolled" {
		t.Fatalf("unexpected events: %#v", *events)
	}
}

func TestTOTPEnrollmentConfirmRejectsWrongCode(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, _, _ := newMfaDeps(t)
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	start, err := mfausecases.StartTOTPEnrollment(ctx, deps, pgstore.ID("user-alice"))
	if err != nil {
		t.Fatal(err)
	}
	if err := mfausecases.ConfirmTOTPEnrollment(ctx, deps, mfausecases.ConfirmTOTPEnrollmentInput{
		Sub: pgstore.ID("user-alice"), Secret: start.Secret, Code: "000000", Now: now,
	}); !errors.Is(err, mfausecases.ErrInvalidTOTPCode) {
		t.Fatalf("error=%v, want ErrInvalidTOTPCode", err)
	}
	factor, _ := deps.MfaFactorRepo.Find(ctx, pgstore.ID("user-alice"), spec.MfaFactorTOTP)
	if factor != nil {
		t.Fatal("factor persisted despite invalid code")
	}
}

func TestTOTPEnrollmentStartRejectsWhenAlreadyEnrolled(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, _, _ := newMfaDeps(t)
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	start, _ := mfausecases.StartTOTPEnrollment(ctx, deps, pgstore.ID("user-alice"))
	code, _ := totpusecases.GenerateTOTP(start.Secret, now.Unix())
	if err := mfausecases.ConfirmTOTPEnrollment(ctx, deps, mfausecases.ConfirmTOTPEnrollmentInput{
		Sub: pgstore.ID("user-alice"), Secret: start.Secret, Code: code, Now: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := mfausecases.StartTOTPEnrollment(ctx, deps, pgstore.ID("user-alice")); !errors.Is(err, mfausecases.ErrMfaAlreadyEnrolled) {
		t.Fatalf("error=%v, want ErrMfaAlreadyEnrolled", err)
	}
}

//spec:covers REQ-AUTHENTICATION-012, EX-AUTHENTICATION-012-01: 現在の TOTP コードでの解除が認証要素を消し、MfaFactorRemoved を発行することを固定する。ステップアップの要求は HTTP の境界にあり、TestTotpRemovalWithoutStepUpKeepsTheFactor が持つ。
func TestRemoveTOTPFactorRequiresValidCode(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, userRepo, events := newMfaDeps(t)
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	start, _ := mfausecases.StartTOTPEnrollment(ctx, deps, pgstore.ID("user-alice"))
	code, _ := totpusecases.GenerateTOTP(start.Secret, now.Unix())
	if err := mfausecases.ConfirmTOTPEnrollment(ctx, deps, mfausecases.ConfirmTOTPEnrollmentInput{
		Sub: pgstore.ID("user-alice"), Secret: start.Secret, Code: code, Now: now,
	}); err != nil {
		t.Fatal(err)
	}

	// wrong code keeps the factor.
	if err := mfausecases.RemoveTOTPFactor(ctx, deps, mfausecases.RemoveTOTPFactorInput{
		Sub: pgstore.ID("user-alice"), Code: "000000", Now: now,
	}); !errors.Is(err, mfausecases.ErrInvalidTOTPCode) {
		t.Fatalf("error=%v, want ErrInvalidTOTPCode", err)
	}
	if factor, _ := deps.MfaFactorRepo.Find(ctx, pgstore.ID("user-alice"), spec.MfaFactorTOTP); factor == nil {
		t.Fatal("factor removed despite invalid code")
	}

	// valid code removes the factor and clears the flag.
	// 登録を確認したコードは使用済みなので、次のステップのコードを使う。
	removeCode, _ := totpusecases.GenerateTOTP(start.Secret, now.Unix()+totpusecases.TOTPStepSeconds)
	if err := mfausecases.RemoveTOTPFactor(ctx, deps, mfausecases.RemoveTOTPFactorInput{
		Sub: pgstore.ID("user-alice"), Code: removeCode, Now: now,
	}); err != nil {
		t.Fatal(err)
	}
	if factor, _ := deps.MfaFactorRepo.Find(ctx, pgstore.ID("user-alice"), spec.MfaFactorTOTP); factor != nil {
		t.Fatal("factor not removed")
	}
	stored, _ := userRepo.FindBySub(ctx, pgstore.ID("user-alice"))
	if stored.MfaEnrolled {
		t.Fatal("MfaEnrolled flag not cleared")
	}
	// 解除は本人以外にも知らせるべき出来事なので、記録が残ることまで読む。
	// 状態だけを読むテストは、消しはするが通知を出さない実装を通してしまう。
	removed := false
	for _, event := range *events {
		if event.EventType() == "MfaFactorRemoved" {
			removed = true
		}
	}
	if !removed {
		t.Fatalf("MfaFactorRemoved が発行されていない: %#v", *events)
	}
}

func TestRemoveTOTPFactorWhenNoneEnrolled(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, _, _ := newMfaDeps(t)
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	if err := mfausecases.RemoveTOTPFactor(ctx, deps, mfausecases.RemoveTOTPFactorInput{
		Sub: pgstore.ID("user-alice"), Code: "000000", Now: now,
	}); !errors.Is(err, mfausecases.ErrMfaNotEnrolled) {
		t.Fatalf("error=%v, want ErrMfaNotEnrolled", err)
	}
}

// disableBeforeNextWrite は、armed の間の最初の書き込みの直前に、別の書き手として User を
// 無効化する。MFA の状態の記録が、読んだ後に行われた無効化を書き戻さないことを観測する。
type disableBeforeNextWrite struct {
	userports.UserRepository
	armed bool
}

func (u *disableBeforeNextWrite) disableFirst(ctx context.Context, sub string) {
	if !u.armed {
		return
	}
	u.armed = false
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

// TOTP の登録と解除は、MFA の状態だけを記録する。登録は確定の処理が、解除は残る要素からの
// 計算し直しが User を書くので、両方の経路で無効化を書き戻さないことを読む。
//
//spec:covers REQ-IDMANAGEMENT-010: TOTP の登録と解除が MFA の状態を記録する直前に管理者が User を無効化しても、記録が無効化を書き戻さず、User が Disabled のまま MFA の状態だけが変わること。
func TestTOTPEnrollmentAndRemovalKeepADisableMadeWhileTheyRecordTheFlag(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, userRepo, _ := newMfaDeps(t)
	race := &disableBeforeNextWrite{UserRepository: userRepo}
	deps.UserRepo = race
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)

	start, err := mfausecases.StartTOTPEnrollment(ctx, deps, pgstore.ID("user-alice"))
	if err != nil {
		t.Fatal(err)
	}
	code, _ := totpusecases.GenerateTOTP(start.Secret, now.Unix())
	race.armed = true
	if err := mfausecases.ConfirmTOTPEnrollment(ctx, deps, mfausecases.ConfirmTOTPEnrollmentInput{
		Sub: pgstore.ID("user-alice"), Secret: start.Secret, Code: code, Now: now,
	}); err != nil {
		t.Fatal(err)
	}
	stored, _ := userRepo.FindBySub(ctx, pgstore.ID("user-alice"))
	if race.armed || stored.Lifecycle.Status != idmdomain.UserStatusDisabled || !stored.MfaEnrolled {
		t.Fatalf("after enrollment: armed=%v lifecycle=%+v mfa_enrolled=%v, want disabled and enrolled", race.armed, stored.Lifecycle, stored.MfaEnrolled)
	}

	// 解除の前に有効へ戻し、解除の確定の直前にもう一度無効化を差し込む。
	stored.Lifecycle.Status = idmdomain.UserStatusActive
	if err := testing_put.User(ctx, userRepo, stored); err != nil {
		t.Fatal(err)
	}
	// 登録を確認したコードは使用済みなので、次のステップのコードを使う。
	removeCode, _ := totpusecases.GenerateTOTP(start.Secret, now.Unix()+totpusecases.TOTPStepSeconds)
	race.armed = true
	if err := mfausecases.RemoveTOTPFactor(ctx, deps, mfausecases.RemoveTOTPFactorInput{
		Sub: pgstore.ID("user-alice"), Code: removeCode, Now: now,
	}); err != nil {
		t.Fatal(err)
	}
	stored, _ = userRepo.FindBySub(ctx, pgstore.ID("user-alice"))
	if race.armed || stored.Lifecycle.Status != idmdomain.UserStatusDisabled || stored.MfaEnrolled {
		t.Fatalf("after removal: armed=%v lifecycle=%+v mfa_enrolled=%v, want disabled and not enrolled", race.armed, stored.Lifecycle, stored.MfaEnrolled)
	}
}

// 一度受け付けたコードは、有効な時間のうちでもどの操作でも二度は通らない。登録の確認、
// ステップアップ認証、解除は別々の関数が受け付けるので、入口をまたいで提示する。
//
//spec:covers REQ-AUTHENTICATION-059: 登録を確認したコードとステップアップ認証で使ったコードを、別の操作が誤ったコードと同じ結果で拒否し、要素を残すこと。次のステップのコードは受け付けること。
func TestAcceptedTOTPCodeIsRejectedByEveryOtherOperation(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	deps, _, _ := newMfaDeps(t)
	sub := pgstore.ID("user-alice")
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	start, err := mfausecases.StartTOTPEnrollment(ctx, deps, sub)
	if err != nil {
		t.Fatal(err)
	}
	codeAt := func(at time.Time) string {
		t.Helper()
		code, err := totpusecases.GenerateTOTP(start.Secret, at.Unix())
		if err != nil {
			t.Fatal(err)
		}
		return code
	}
	if err := mfausecases.ConfirmTOTPEnrollment(ctx, deps, mfausecases.ConfirmTOTPEnrollmentInput{
		Sub: sub, Secret: start.Secret, Code: codeAt(now), Now: now,
	}); err != nil {
		t.Fatal(err)
	}
	stepUp := func(code string, at time.Time) error {
		return mfausecases.CompleteStepUp(ctx, mfausecases.StepUpDeps{UserRepo: deps.UserRepo, MfaFactorRepo: deps.MfaFactorRepo},
			mfausecases.CompleteStepUpInput{Sub: sub, Method: mfausecases.StepUpMethodTOTP, Code: code, Now: at})
	}
	remove := func(code string, at time.Time) error {
		return mfausecases.RemoveTOTPFactor(ctx, deps, mfausecases.RemoveTOTPFactorInput{Sub: sub, Code: code, Now: at})
	}

	if err := stepUp(codeAt(now), now); !errors.Is(err, mfausecases.ErrStepUpFailed) {
		t.Fatalf("登録を確認したコードでのステップアップ = %v, want ErrStepUpFailed", err)
	}
	if err := remove(codeAt(now), now); !errors.Is(err, mfausecases.ErrInvalidTOTPCode) {
		t.Fatalf("登録を確認したコードでの解除 = %v, want ErrInvalidTOTPCode", err)
	}

	next := now.Add(30 * time.Second)
	if err := stepUp(codeAt(next), next); err != nil {
		t.Fatalf("次のコードでのステップアップ: %v", err)
	}
	if err := remove(codeAt(next), next); !errors.Is(err, mfausecases.ErrInvalidTOTPCode) {
		t.Fatalf("ステップアップで使ったコードでの解除 = %v, want ErrInvalidTOTPCode", err)
	}
	// 許容する窓に残っている、受け付けたものより古いコードも通さない。
	if err := remove(codeAt(now), next); !errors.Is(err, mfausecases.ErrInvalidTOTPCode) {
		t.Fatalf("前のステップのコードでの解除 = %v, want ErrInvalidTOTPCode", err)
	}
	if factor, err := deps.MfaFactorRepo.Find(ctx, sub, spec.MfaFactorTOTP); err != nil || factor == nil {
		t.Fatalf("拒否した解除が要素を消した: (%+v, %v)", factor, err)
	}

	last := next.Add(30 * time.Second)
	if err := remove(codeAt(last), last); err != nil {
		t.Fatalf("未使用のコードでの解除: %v", err)
	}
}
