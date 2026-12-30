package usecases

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"

	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
	"github.com/ambi/idmagic/idmagic/shared/security/actiontoken"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

const PasswordResetTokenTTLSeconds = 1800

type RequestPasswordResetDeps struct {
	UserRepo   userports.UserRepository
	TokenStore passwordports.PasswordResetTokenStore
	// Notifier は文面 (件名 / テキスト / HTML) と locale を通知テンプレートカタログから
	// 解決する。use case は文面を組み立てない。
	Notifier notificationports.Notifier
	Emit     func(spec.DomainEvent)
	Issuer   string
	TokenTTL time.Duration
	// Random はトークン素材と識別子の読み取り元である。nil なら crypto/rand.Reader を使う。
	Random io.Reader
}

type RequestPasswordResetInput struct {
	Email string
	Now   time.Time
}

func RequestPasswordReset(ctx context.Context, deps RequestPasswordResetDeps, in RequestPasswordResetInput) error {
	now := in.Now.UTC()
	if now.IsZero() {
		now = clock.Now()
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	if deps.Emit != nil {
		deps.Emit(&authdomain.PasswordResetRequested{At: now, TenantID: tenantports.TenantID(ctx), EmailHash: sha256Hex(email)})
	}
	if email == "" {
		return nil
	}

	user, err := deps.UserRepo.FindByEmail(ctx, tenantports.TenantID(ctx), email)
	if err != nil {
		return err
	}
	if user == nil || !user.EmailVerified || user.Email == nil {
		return nil
	}

	ttl := deps.TokenTTL
	if ttl == 0 {
		ttl = PasswordResetTokenTTLSeconds * time.Second
	}
	random := deps.Random
	if random == nil {
		random = rand.Reader
	}
	// 発行は共通核が行う。use case はトークンの組み立ても、ダイジェストの計算もしない。
	issued, err := actiontoken.Issue(actiontoken.IssueInput{
		Purpose: actiontoken.PurposePasswordReset,
		Subject: user.ID,
		Now:     now,
		TTL:     ttl,
		Random:  random,
	})
	if err != nil {
		return err
	}
	if err := deps.TokenStore.Create(ctx, issued.Envelope); err != nil {
		return err
	}

	// The link is assembled here, not inside the template, so a tenant editing the
	// template can never take over URL construction.
	resetURL := strings.TrimRight(deps.Issuer, "/") + "/reset_password?token=" + url.QueryEscape(issued.RawToken)
	minutes := int(ttl.Round(time.Minute) / time.Minute)
	// Send to the verified address stored on the account, not the raw request
	// input, so untrusted request data never reaches the email content (CWE-640).
	delivered := deps.Notifier.Notify(ctx, notificationports.Notification{
		TenantID:        tenantports.TenantID(ctx),
		To:              *user.Email,
		Key:             notificationports.TemplateKeyPasswordReset,
		RecipientLocale: user.LocaleAttribute(),
		Vars: map[string]string{
			"user_display_name":  user.DisplayName(),
			"reset_url":          resetURL,
			"expires_in_minutes": strconv.Itoa(minutes),
		},
	})
	if deps.Emit != nil {
		deps.Emit(&authdomain.EmailSent{
			At: now, ToHash: sha256Hex(email), Purpose: "password_reset", Delivered: delivered,
		})
	}
	return nil
}

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
