package usecases

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	idmusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/usecases"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
	"github.com/ambi/idmagic/idmagic/shared/security/actiontoken"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

const EmailChangeTokenTTLSeconds = 1800

var (
	ErrInvalidEmail   = errors.New("email is not a valid address")
	ErrEmailUnchanged = errors.New("email is unchanged")
	ErrEmailTaken     = errors.New("email is already in use")
	// ErrEmailDeliveryUnavailable は確認メールを送信できなかったことを表す。
	ErrEmailDeliveryUnavailable = errors.New("confirmation email delivery unavailable")
)

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// RequestEmailChangeDeps / Input は primary email 変更の起票 (self-service)。
// 新アドレスへワンタイムリンクを送り、確定は ConfirmEmailChange で行う。実際の
// User.Email 更新は確定時まで起きない (新アドレスの所有確認を経るまで反映しない)。
type RequestEmailChangeDeps struct {
	UserRepo   userports.UserRepository
	TokenStore userports.EmailChangeTokenStore
	// Notifier は文面 (件名 / テキスト / HTML) と locale を通知テンプレートカタログから
	// 解決する。use case は文面を組み立てない。
	Notifier notificationports.Notifier
	Emit     func(spec.DomainEvent)
	Issuer   string
	TokenTTL time.Duration
	// Random はトークン素材と識別子の読み取り元である。nil なら crypto/rand.Reader を使う。
	Random io.Reader
}

type RequestEmailChangeInput struct {
	Sub      string
	NewEmail string
	Now      time.Time
}

func RequestEmailChange(ctx context.Context, deps RequestEmailChangeDeps, in RequestEmailChangeInput) error {
	now := in.Now.UTC()
	if now.IsZero() {
		now = clock.Now()
	}
	addr, err := mail.ParseAddress(strings.TrimSpace(in.NewEmail))
	if err != nil {
		return ErrInvalidEmail
	}
	newEmail := strings.ToLower(addr.Address)

	user, err := deps.UserRepo.FindBySub(ctx, in.Sub)
	if err != nil {
		return err
	}
	if user == nil || user.TenantID != tenantports.TenantID(ctx) {
		return idmusecases.ErrUserNotFound
	}
	if user.Email != nil && user.EmailVerified && strings.EqualFold(*user.Email, newEmail) {
		return ErrEmailUnchanged
	}
	// tenant 内で他ユーザが使っているアドレスは拒否する。
	existing, err := deps.UserRepo.FindByEmail(ctx, user.TenantID, newEmail)
	if err != nil {
		return err
	}
	if existing != nil && existing.ID != user.ID {
		return ErrEmailTaken
	}

	ttl := deps.TokenTTL
	if ttl == 0 {
		ttl = EmailChangeTokenTTLSeconds * time.Second
	}
	random := deps.Random
	if random == nil {
		random = rand.Reader
	}
	// 新アドレスは用途別ペイロードとして運ぶ。共通核はその中身を解釈しない。
	payload, err := actiontoken.EncodePayload(
		userports.EmailChangePayloadCodec{}, userports.EmailChangePayload{NewEmail: newEmail},
	)
	if err != nil {
		return err
	}
	issued, err := actiontoken.Issue(actiontoken.IssueInput{
		Purpose: actiontoken.PurposeEmailChange,
		Subject: user.ID,
		Payload: payload,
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

	// リンクはここで組み立てる。テナントがテンプレートを編集しても URL の構築を
	// 奪えないようにする。
	verifyURL := strings.TrimRight(deps.Issuer, "/") + "/account/email/verify?token=" + url.QueryEscape(issued.RawToken)
	minutes := int(ttl.Round(time.Minute) / time.Minute)
	delivered := deps.Notifier.Notify(ctx, notificationports.Notification{
		TenantID:        user.TenantID,
		To:              newEmail,
		Key:             notificationports.TemplateKeyEmailChangeConfirmation,
		RecipientLocale: user.LocaleAttribute(),
		Vars: map[string]string{
			"user_display_name":  user.DisplayName(),
			"confirmation_url":   verifyURL,
			"expires_in_minutes": strconv.Itoa(minutes),
			"new_email":          newEmail,
		},
	})
	if deps.Emit != nil {
		deps.Emit(&idmdomain.EmailChangeRequested{
			At: now, TenantID: user.TenantID, UserID: user.ID, NewEmailHash: sha256Hex(newEmail),
		})
		deps.Emit(&idmdomain.EmailSent{
			At: now, ToHash: sha256Hex(newEmail), Purpose: "email_change", Delivered: delivered,
		})
	}
	if !delivered {
		return ErrEmailDeliveryUnavailable
	}
	return nil
}
