package usecases

// backup recovery code の生成・消費・失効。平文は生成時に一度だけ返し、
// DB には Argon2id のハッシュだけを保存する。1 コードは single-use、再生成は既存 set を全置換する。
// recovery code は TOTP / WebAuthn 喪失時の backup で、単独では第二要素にしない。

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"
	recoverydomain "github.com/ambi/idmagic/idmagic/authentication/recovery/domain"
	recoveryports "github.com/ambi/idmagic/idmagic/authentication/recovery/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

const (
	// RecoveryCodePolicy (SCL) に対応: 10 桁 x 10 コード、曖昧文字を除いた 32 文字集合。
	recoveryCodeCount    = 10
	recoveryCodeLength   = 10
	recoveryCodeAlphabet = "23456789abcdefghijkmnpqrstuvwxyz" // len=32 (256%32==0 でモジュロバイアス無し)
)

// ErrRecoveryCodeInvalid は未知 / 使用済み / 形式不正な recovery code を消費しようとした場合。
var ErrRecoveryCodeInvalid = errors.New("recovery code is invalid")

// RecoveryCodesDeps は recovery code use case の依存。
type RecoveryCodesDeps struct {
	UserRepo         userports.UserRepository
	RecoveryCodeRepo recoveryports.RecoveryCodeRepository
	// Hasher は生成と消費で必須で、失効は使わない。
	Hasher passwordports.PasswordHasher
	Emit   func(spec.DomainEvent)
}

// RecoveryCodesResult は GenerateRecoveryCodes の戻り値。Codes は平文で、呼び出し側は一度だけ
// ユーザーに提示し保存しない。
type RecoveryCodesResult struct {
	Codes       []string
	GeneratedAt time.Time
}

// RecoveryCodeStatusResult は残数表示用の状態。
type RecoveryCodeStatusResult struct {
	GeneratedAt *time.Time
	Total       int
	Remaining   int
}

// GenerateRecoveryCodes は新しい recovery code set を生成し、既存 set を全置換する。
func GenerateRecoveryCodes(
	ctx context.Context,
	deps RecoveryCodesDeps,
	sub string,
	now time.Time,
) (*RecoveryCodesResult, error) {
	now = authusecases.NormalizedNow(now)
	user, err := authusecases.LoadSelfUser(ctx, deps.UserRepo, sub)
	if err != nil {
		return nil, err
	}
	plain := make([]string, 0, recoveryCodeCount)
	stored := make([]*recoverydomain.RecoveryCode, 0, recoveryCodeCount)
	for range recoveryCodeCount {
		code, err := generateRecoveryCode()
		if err != nil {
			return nil, err
		}
		// 一式は最初のコードの salt を共有する。消費のときの計算を一度で済ませるためである。
		var codeHash string
		if len(stored) == 0 {
			codeHash, err = deps.Hasher.Hash(code)
		} else {
			codeHash, err = deps.Hasher.HashWithSaltOf(code, stored[0].CodeHash)
		}
		if err != nil {
			return nil, err
		}
		plain = append(plain, code)
		stored = append(stored, &recoverydomain.RecoveryCode{
			UserID: sub, CodeHash: codeHash, GeneratedAt: now,
		})
	}
	if err := deps.RecoveryCodeRepo.ReplaceAll(ctx, sub, stored); err != nil {
		return nil, err
	}
	if deps.Emit != nil {
		deps.Emit(&authdomain.RecoveryCodesGenerated{
			At: now, TenantID: user.TenantID, UserID: user.ID, Count: len(plain),
		})
	}
	return &RecoveryCodesResult{Codes: plain, GeneratedAt: now}, nil
}

// RevokeRecoveryCodes は有効な recovery code をすべて失効する。
func RevokeRecoveryCodes(
	ctx context.Context,
	deps RecoveryCodesDeps,
	sub string,
	now time.Time,
) error {
	now = authusecases.NormalizedNow(now)
	user, err := authusecases.LoadSelfUser(ctx, deps.UserRepo, sub)
	if err != nil {
		return err
	}
	if err := deps.RecoveryCodeRepo.DeleteAllForSub(ctx, sub); err != nil {
		return err
	}
	if deps.Emit != nil {
		deps.Emit(&authdomain.RecoveryCodesRevoked{At: now, TenantID: user.TenantID, UserID: user.ID})
	}
	return nil
}

// ConsumeRecoveryCode は第二要素として recovery code を 1 つ消費する。単一の MarkConsumed で
// single-use を保証し、消費後の残数を返す。未知 / 使用済みは ErrRecoveryCodeInvalid。
func ConsumeRecoveryCode(
	ctx context.Context,
	deps RecoveryCodesDeps,
	sub string,
	code string,
	now time.Time,
) (int, error) {
	now = authusecases.NormalizedNow(now)
	user, err := authusecases.LoadSelfUser(ctx, deps.UserRepo, sub)
	if err != nil {
		return 0, err
	}
	normalized := normalizeRecoveryCode(code)
	if normalized == "" {
		return 0, ErrRecoveryCodeInvalid
	}
	stored, err := deps.RecoveryCodeRepo.ListBySub(ctx, sub)
	if err != nil {
		return 0, err
	}
	if len(stored) == 0 {
		return 0, ErrRecoveryCodeInvalid
	}
	codeHash, err := deps.Hasher.HashWithSaltOf(normalized, stored[0].CodeHash)
	if err != nil {
		// Argon2id の形式でない一式は、どのコードとも一致しない。
		return 0, ErrRecoveryCodeInvalid
	}
	ok, err := deps.RecoveryCodeRepo.MarkConsumed(ctx, sub, codeHash, now)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, ErrRecoveryCodeInvalid
	}
	remaining, err := remainingRecoveryCodes(ctx, deps.RecoveryCodeRepo, sub)
	if err != nil {
		return 0, err
	}
	if deps.Emit != nil {
		count := remaining
		deps.Emit(&authdomain.BackupCodeConsumed{
			At: now, TenantID: user.TenantID, UserID: user.ID, RemainingCount: &count,
		})
	}
	return remaining, nil
}

// RecoveryCodeStatusFor は残数表示用の状態を返す。
func RecoveryCodeStatusFor(
	ctx context.Context,
	repo recoveryports.RecoveryCodeRepository,
	sub string,
) (*RecoveryCodeStatusResult, error) {
	codes, err := repo.ListBySub(ctx, sub)
	if err != nil {
		return nil, err
	}
	result := &RecoveryCodeStatusResult{Total: len(codes)}
	var generatedAt *time.Time
	for _, c := range codes {
		if c.ConsumedAt == nil {
			result.Remaining++
		}
		if generatedAt == nil || c.GeneratedAt.Before(*generatedAt) {
			at := c.GeneratedAt
			generatedAt = &at
		}
	}
	result.GeneratedAt = generatedAt
	return result, nil
}

func remainingRecoveryCodes(
	ctx context.Context,
	repo recoveryports.RecoveryCodeRepository,
	sub string,
) (int, error) {
	codes, err := repo.ListBySub(ctx, sub)
	if err != nil {
		return 0, err
	}
	remaining := 0
	for _, c := range codes {
		if c.ConsumedAt == nil {
			remaining++
		}
	}
	return remaining, nil
}

// generateRecoveryCode は曖昧文字を除いた 32 文字集合から crypto/rand で 1 コード生成する。
func generateRecoveryCode() (string, error) {
	buf := make([]byte, recoveryCodeLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	out := make([]byte, recoveryCodeLength)
	for i, b := range buf {
		out[i] = recoveryCodeAlphabet[int(b)%len(recoveryCodeAlphabet)]
	}
	return string(out), nil
}

// normalizeRecoveryCode は表示上の空白 / ハイフンを除き小文字化する。
func normalizeRecoveryCode(code string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(code)) {
		if r == ' ' || r == '-' {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
