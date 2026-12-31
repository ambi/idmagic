package usecases

// self-service の MFA (現状 TOTP) 登録・解除。actor.sub == target.sub
// に固定し、登録は確認コードによる所持証明、解除は有効な TOTP コードによる所持証明を
// 要求する。WebAuthn / SMS OTP は別 WI。step-up auth は本ステージでは未導入で、
// 所持証明 + CSRF + 認証済みセッションで保護する。
//
// 登録フローは stateless: StartTOTPEnrollment が返した secret をクライアントが保持し、
// ConfirmTOTPEnrollment で secret + コードを送り返す。secret は本人自身の factor なので
// セッションに束縛しなくても他者を害さない (QR に元々露出する値と同じ)。

import (
	"context"
	"encoding/base32"
	"errors"
	"net/url"
	"strings"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	mfaports "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/ports"
	totpusecases "github.com/ambi/idmagic/idmagic/authentication/internal/totp/usecases"
	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	totpdomain "github.com/ambi/idmagic/idmagic/authentication/totp/domain"
	totpports "github.com/ambi/idmagic/idmagic/authentication/totp/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

var (
	// ErrMfaAlreadyEnrolled は対象種別の factor が既に存在する状態で登録しようとした場合。
	ErrMfaAlreadyEnrolled = errors.New("mfa factor already enrolled")
	// ErrMfaNotEnrolled は解除対象の factor が存在しない場合。
	ErrMfaNotEnrolled = errors.New("mfa factor not enrolled")
	// ErrInvalidTOTPCode は確認コード / 解除時コードが secret に対して無効な場合。
	ErrInvalidTOTPCode = errors.New("totp code is invalid")
	// ErrInvalidTOTPSecret は confirm に渡された secret が base32 として復号できない場合。
	ErrInvalidTOTPSecret = errors.New("totp secret is invalid")
)

const totpFactorLabel = "Authenticator app"

// AccountMfaDeps は self-service MFA use case の依存。Issuer は otpauth URI の issuer
// ラベル導出に使う (authenticator アプリの表示名)。
type AccountMfaDeps struct {
	UserRepo      userports.UserRepository
	MfaFactorRepo totpports.MfaFactorRepository
	// FactorChanges は、要素の登録と解除を、mfa_enrolled と記憶済みの端末の失効と一緒に確定する。
	// 登録の開始は使わない。
	FactorChanges mfaports.FactorChangeStore
	Emit          func(spec.DomainEvent)
	Issuer        string
}

// TOTPEnrollmentStart は StartTOTPEnrollment の戻り値。secret はクライアントが confirm まで
// 保持し、otpauth_uri は QR / 手動登録のために提示する。
type TOTPEnrollmentStart struct {
	Secret      string
	OTPAuthURI  string
	AccountName string
	Issuer      string
}

// StartTOTPEnrollment は新しい TOTP secret を発行し、登録用の otpauth URI を組み立てる。
// 既に TOTP factor がある場合は ErrMfaAlreadyEnrolled。永続化はまだ行わない。
func StartTOTPEnrollment(ctx context.Context, deps AccountMfaDeps, sub string) (*TOTPEnrollmentStart, error) {
	user, err := authusecases.LoadSelfUser(ctx, deps.UserRepo, sub)
	if err != nil {
		return nil, err
	}
	existing, err := deps.MfaFactorRepo.Find(ctx, sub, spec.MfaFactorTOTP)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return nil, ErrMfaAlreadyEnrolled
	}
	secret, err := totpusecases.GenerateTOTPSecret()
	if err != nil {
		return nil, err
	}
	issuerLabel := otpauthIssuerLabel(deps.Issuer)
	accountName := user.PreferredUsername
	return &TOTPEnrollmentStart{
		Secret:      secret,
		OTPAuthURI:  totpusecases.BuildOTPAuthURI(secret, accountName, issuerLabel),
		AccountName: accountName,
		Issuer:      issuerLabel,
	}, nil
}

// ConfirmTOTPEnrollmentInput は確認リクエスト。Secret は Start が返した値、Code は
// その secret から生成された現在の TOTP。
type ConfirmTOTPEnrollmentInput struct {
	Sub    string
	Secret string
	Code   string
	Now    time.Time
}

// ConfirmTOTPEnrollment は secret に対するコードの所持証明を検証し、TOTP factor を
// 永続化する。
func ConfirmTOTPEnrollment(ctx context.Context, deps AccountMfaDeps, in ConfirmTOTPEnrollmentInput) error {
	now := authusecases.NormalizedNow(in.Now)
	user, err := authusecases.LoadSelfUser(ctx, deps.UserRepo, in.Sub)
	if err != nil {
		return err
	}
	existing, err := deps.MfaFactorRepo.Find(ctx, in.Sub, spec.MfaFactorTOTP)
	if err != nil {
		return err
	}
	if existing != nil {
		return ErrMfaAlreadyEnrolled
	}
	secret := strings.TrimSpace(in.Secret)
	if _, decodeErr := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret); decodeErr != nil {
		return ErrInvalidTOTPSecret
	}
	step, ok := totpusecases.VerifyTOTP(secret, strings.TrimSpace(in.Code), now.Unix(), totpusecases.TOTPWindow)
	if !ok {
		return ErrInvalidTOTPCode
	}
	label := totpFactorLabel
	factor := &totpdomain.MfaFactor{
		UserID: user.ID, Type: spec.MfaFactorTOTP, Secret: &secret, Label: &label, CreatedAt: now,
		// 登録を確認したコードも受け付けたコードなので、続くログインでは使わせない。
		LastUsedStep: &step,
	}
	return enrollTOTP(ctx, deps, user, factor, now)
}

// SeedTOTP は運用者が渡した初期資格情報を受け付け、登録後の作用を本人の操作と共有する。
func SeedTOTP(ctx context.Context, deps AccountMfaDeps, factor *totpdomain.MfaFactor) error {
	user, err := authusecases.LoadSelfUser(ctx, deps.UserRepo, factor.UserID)
	if err != nil {
		return err
	}
	if factor.Type != spec.MfaFactorTOTP || factor.Secret == nil || *factor.Secret == "" {
		return ErrInvalidTOTPSecret
	}
	if _, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(*factor.Secret); err != nil {
		return ErrInvalidTOTPSecret
	}
	existing, err := deps.MfaFactorRepo.Find(ctx, factor.UserID, spec.MfaFactorTOTP)
	if err != nil {
		return err
	}
	if existing != nil {
		return ErrMfaAlreadyEnrolled
	}
	return enrollTOTP(ctx, deps, user, factor, factor.CreatedAt)
}

func enrollTOTP(ctx context.Context, deps AccountMfaDeps, user *userdomain.User, factor *totpdomain.MfaFactor, now time.Time) error {
	if err := factor.Validate(); err != nil {
		return err
	}
	err := changeTOTP(ctx, deps, user, mfaports.EnrollTOTP{Factor: factor}, now, &authdomain.MfaFactorEnrolled{
		At: now, TenantID: user.TenantID, UserID: user.ID, FactorType: spec.MfaFactorTOTP,
	})
	if errors.Is(err, totpports.ErrMfaFactorExists) {
		return ErrMfaAlreadyEnrolled
	}
	return err
}

// changeTOTP は write を確定してから、event と、一緒に失効した端末のイベントを発行する。
func changeTOTP(
	ctx context.Context, deps AccountMfaDeps, user *userdomain.User, write mfaports.FactorWrite, now time.Time, event spec.DomainEvent,
) error {
	result, err := deps.FactorChanges.ApplyFactorChange(ctx, mfaports.FactorChange{
		UserID: user.ID, Write: write, Reason: spec.TrustedDeviceMfaChange, Now: now,
	})
	if err != nil {
		return err
	}
	if result == nil {
		return authusecases.ErrUserNotFound
	}
	if deps.Emit != nil {
		deps.Emit(event)
	}
	return trusteddeviceusecases.EmitRevoked(trusteddeviceusecases.EmitWithoutError(deps.Emit), result.RevokedDevices, now)
}

// RemoveTOTPFactorInput は TOTP 解除リクエスト。Code は所持証明としての現在の TOTP。
type RemoveTOTPFactorInput struct {
	Sub  string
	Code string
	Now  time.Time
}

// RemoveTOTPFactor は所持証明 (有効な TOTP コード) を検証してから factor を削除し、
// 残った要素に mfa_enrolled を合わせる。factor が無ければ ErrMfaNotEnrolled。
func RemoveTOTPFactor(ctx context.Context, deps AccountMfaDeps, in RemoveTOTPFactorInput) error {
	now := authusecases.NormalizedNow(in.Now)
	user, err := authusecases.LoadSelfUser(ctx, deps.UserRepo, in.Sub)
	if err != nil {
		return err
	}
	step, result, err := totpusecases.MatchTOTPFactor(ctx, deps.MfaFactorRepo, in.Sub, strings.TrimSpace(in.Code), now)
	if err != nil {
		return err
	}
	if result.Reason == totpusecases.ReasonNoFactor {
		return ErrMfaNotEnrolled
	}
	if !result.OK {
		return ErrInvalidTOTPCode
	}
	err = changeTOTP(ctx, deps, user, mfaports.RemoveTOTP{AcceptedStep: step}, now, &authdomain.MfaFactorRemoved{
		At: now, TenantID: user.TenantID, UserID: user.ID, FactorType: spec.MfaFactorTOTP,
	})
	if errors.Is(err, totpports.ErrTOTPStepConsumed) {
		return ErrInvalidTOTPCode
	}
	return err
}

// otpauthIssuerLabel は issuer URL から authenticator 表示用の簡潔なラベルを導く。
// 解析できない場合は "idmagic" を使う。
func otpauthIssuerLabel(issuer string) string {
	issuer = strings.TrimSpace(issuer)
	if issuer == "" {
		return "idmagic"
	}
	if parsed, err := url.Parse(issuer); err == nil && parsed.Host != "" {
		return parsed.Host
	}
	return issuer
}
