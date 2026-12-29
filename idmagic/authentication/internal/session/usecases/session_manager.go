// Session manager: login session の生成・解決・破棄。
// Cookie 名と TTL を 1 箇所に集約する。
package usecases

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	mfadomain "github.com/ambi/idmagic/idmagic/authentication/mfa/domain"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/tenantcontext"
	policydomain "github.com/ambi/idmagic/idmagic/signinpolicy/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

const (
	SessionCookie     = sessiondomain.SessionCookie
	SessionTTLSeconds = 3600
)

type SessionManager struct {
	Store sessionports.SessionStore
	// QuotaRepo enforces the tenant's Hard Quota on active_sessions. nil skips enforcement (wiring gaps in tests/tools);
	// production bootstrap always sets it. Settable directly (not a
	// NewSessionManager param) so existing call sites are unaffected.
	QuotaRepo tenantports.QuotaRepository
	// Emit reports QuotaExceeded audit events (SCL objective QuotaAudit) when
	// QuotaRepo rejects a session create. nil is a valid no-op sink.
	Emit func(spec.DomainEvent)
	// Now は、時刻を引数に取らない入口がセッションの有効性を判定する時刻を返す。nil なら実時計を使う。
	Now func() time.Time
}

func (m *SessionManager) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return clock.Now()
}

func NewSessionManager(s sessionports.SessionStore) *SessionManager {
	return &SessionManager{Store: s}
}

// Create はリスクを算出していないセッションを作る。サインインポリシーはリスクの規則を
// 条件を満たしたものとして評価する (fail-closed)。一次認証の経路は CreateAssessed を使う。
func (m *SessionManager) Create(ctx context.Context, sub string, amr []string, now time.Time) (*authdomain.AuthenticationContext, error) {
	return m.CreateWithPending(ctx, sub, amr, now, false)
}

// CreateAssessed は一次認証の時点で算出したサインインのリスクを持つセッションを作る (REQ-AUTHENTICATION-046)。
func (m *SessionManager) CreateAssessed(
	ctx context.Context, sub string, amr []string, now time.Time, risk authdomain.SignInRisk,
) (*authdomain.AuthenticationContext, error) {
	return m.create(ctx, sub, amr, now, false, &risk)
}

func (m *SessionManager) CreateWithPending(
	ctx context.Context,
	sub string,
	amr []string,
	now time.Time,
	authenticationPending bool,
) (*authdomain.AuthenticationContext, error) {
	return m.create(ctx, sub, amr, now, authenticationPending, nil)
}

func (m *SessionManager) create(
	ctx context.Context,
	sub string,
	amr []string,
	now time.Time,
	authenticationPending bool,
	risk *authdomain.SignInRisk,
) (*authdomain.AuthenticationContext, error) {
	if now.IsZero() {
		now = clock.Now()
	}
	tenantID := tenantports.TenantID(ctx)
	if m.QuotaRepo != nil {
		err := m.QuotaRepo.CheckAndIncrement(ctx, tenantID, tenancydomain.ResourceActiveSessions, 1)
		if qErr, ok := errors.AsType[*tenancydomain.QuotaExceededError](err); ok && m.Emit != nil {
			m.Emit(&tenancydomain.QuotaExceeded{At: now, TenantID: tenantID, Resource: qErr.Resource, HardLimit: true})
		}
		if err != nil {
			return nil, err
		}
	}
	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	sess := &sessiondomain.LoginSession{
		ID:                    id,
		TenantID:              tenantID,
		UserID:                sub,
		AuthTime:              now.Unix(),
		AMR:                   amr,
		ACR:                   authdomain.DeriveACR(amr),
		AuthenticationPending: authenticationPending,
		PendingPurpose:        sessiondomain.LoginPendingNone,
		ExpiresAt:             now.Add(SessionTTLSeconds * time.Second),
	}
	if risk != nil {
		sess.SignInRiskLevel = string(risk.Level)
		sess.SignInRiskSignals = slices.Clone(risk.Signals)
	}
	// 語彙の検査は保存の直前に置く。amr は ID トークンとアクセストークンの amr クレームと
	// してリライングパーティーまで届くので、語彙を書き込みの側で閉じる
	// (RFC8176-AMR-VOCABULARY)。
	if err := sess.Validate(); err != nil {
		return nil, err
	}
	if err := m.Store.Save(ctx, sess); err != nil {
		return nil, err
	}
	return withSessionRisk(&authdomain.AuthenticationContext{
		UserID:                sub,
		AuthTime:              sess.AuthTime,
		AMR:                   amr,
		ACR:                   sess.ACR,
		SessionID:             id,
		AuthenticationPending: sess.AuthenticationPending,
		PendingPurpose:        sess.PendingPurpose,
	}, sess), nil
}

// withSessionRisk はセッションに記録したサインインのリスクを認証の文脈へ写す。
// セッションから文脈を組み立てるすべての箇所が通し、リスクを落とした文脈を作らない。
func withSessionRisk(authn *authdomain.AuthenticationContext, sess *sessiondomain.LoginSession) *authdomain.AuthenticationContext {
	if sess.SignInRiskLevel != "" {
		authn.SignInRiskLevel = policydomain.SignInRiskLevel(sess.SignInRiskLevel)
		authn.SignInRiskEvaluated = true
		authn.SignInRiskSignals = slices.Clone(sess.SignInRiskSignals)
	}
	return authn
}

func (m *SessionManager) CompleteFactor(
	ctx context.Context,
	sessionID string,
	additionalAMR []string,
) (*authdomain.AuthenticationContext, error) {
	sess, err := m.Store.Find(ctx, sessionID, m.now())
	if err != nil || sess == nil {
		return nil, err
	}
	if sess.TenantID != tenantports.TenantID(ctx) {
		return nil, nil //nolint:nilnil // A session from another tenant is intentionally treated as absent.
	}
	merged := slices.Clone(sess.AMR)
	for _, method := range additionalAMR {
		if !slices.Contains(merged, method) {
			merged = append(merged, method)
		}
	}
	// 読み込んだ session ではなく候補を組み立てて検証する。store が保持している値そのものを
	// 返す adapter があるので、先に書き換えてから検証すると、拒否したはずの値が保存済みの
	// session へ残る。候補を検証してから Save へ渡せば、拒否が何も動かさないことが adapter の
	// 作りに依存しなくなる。
	candidate := *sess
	candidate.AMR = merged
	candidate.ACR = authdomain.DeriveACR(merged)
	candidate.AuthenticationPending = false
	candidate.PendingPurpose = sessiondomain.LoginPendingNone
	candidate.EnrollmentDeadline = nil
	candidate.EnrollmentBypassID = ""
	// 作成時と同じく、併合した amr が語彙の内側であることを保存の前に確かめる
	// (RFC8176-AMR-VOCABULARY)。認証要素を足すときに配線し忘れる余地を残さないため、
	// amr を書く 2 か所の両方に置く。
	if err := candidate.Validate(); err != nil {
		return nil, err
	}
	if err := m.Store.Save(ctx, &candidate); err != nil {
		return nil, err
	}
	return withSessionRisk(&authdomain.AuthenticationContext{
		UserID:                candidate.UserID,
		AuthTime:              candidate.AuthTime,
		AMR:                   slices.Clone(candidate.AMR),
		ACR:                   candidate.ACR,
		SessionID:             candidate.ID,
		AuthenticationPending: candidate.AuthenticationPending,
		PendingPurpose:        candidate.PendingPurpose,
		StepUpAt:              candidate.StepUpAt,
	}, &candidate), nil
}

func (m *SessionManager) RequireFactor(
	ctx context.Context,
	sessionID string,
) (*authdomain.AuthenticationContext, error) {
	sess, err := m.Store.Find(ctx, sessionID, m.now())
	if err != nil || sess == nil {
		return nil, err
	}
	if sess.TenantID != tenantports.TenantID(ctx) {
		return nil, nil //nolint:nilnil // A session from another tenant is intentionally treated as absent.
	}
	sess.AuthenticationPending = true
	sess.PendingPurpose = sessiondomain.LoginPendingChallenge
	if err := m.Store.Save(ctx, sess); err != nil {
		return nil, err
	}
	return withSessionRisk(&authdomain.AuthenticationContext{
		UserID:                sess.UserID,
		AuthTime:              sess.AuthTime,
		AMR:                   slices.Clone(sess.AMR),
		ACR:                   sess.ACR,
		SessionID:             sess.ID,
		AuthenticationPending: sess.AuthenticationPending,
		StepUpAt:              sess.StepUpAt,
	}, sess), nil
}

func (m *SessionManager) RequireEnrollment(
	ctx context.Context,
	sessionID string,
	deadline time.Time,
	bypassID string,
) (*authdomain.AuthenticationContext, error) {
	if deadline.IsZero() || bypassID == "" {
		return nil, mfadomain.ErrInvalidMfaEnrollmentBypass
	}
	sess, err := m.Store.Find(ctx, sessionID, m.now())
	if err != nil || sess == nil {
		return nil, err
	}
	if sess.TenantID != tenantports.TenantID(ctx) {
		return nil, nil //nolint:nilnil // A session from another tenant is intentionally treated as absent.
	}
	sess.AuthenticationPending = true
	sess.PendingPurpose = sessiondomain.LoginPendingEnrollment
	sess.EnrollmentDeadline = &deadline
	sess.EnrollmentBypassID = bypassID
	if err := m.Store.Save(ctx, sess); err != nil {
		return nil, err
	}
	return authenticationContextFromSession(sess), nil
}

// RequirePasswordChange は session を必須のパスワードの変更の待ちにする (REQ-AUTHENTICATION-051)。
// 待ちの間はどの入口も未認証として扱う。失効しているか別テナントの session では nil を返す。
func (m *SessionManager) RequirePasswordChange(ctx context.Context, sessionID string) (*authdomain.AuthenticationContext, error) {
	sess, err := m.Store.Find(ctx, sessionID, m.now())
	if err != nil || sess == nil {
		return nil, err
	}
	if sess.TenantID != tenantports.TenantID(ctx) {
		return nil, nil //nolint:nilnil // A session from another tenant is intentionally treated as absent.
	}
	sess.AuthenticationPending = true
	sess.PendingPurpose = sessiondomain.LoginPendingPasswordChange
	if err := m.Store.Save(ctx, sess); err != nil {
		return nil, err
	}
	return authenticationContextFromSession(sess), nil
}

// CompletePasswordChange は、必須のパスワードの変更を待つ session を、認証の要素を変えずに完了させる。
// ほかの待ちの session には作用させず nil を返す。
func (m *SessionManager) CompletePasswordChange(ctx context.Context, sessionID string) (*authdomain.AuthenticationContext, error) {
	sess, err := m.Store.Find(ctx, sessionID, m.now())
	if err != nil || sess == nil {
		return nil, err
	}
	if sess.TenantID != tenantports.TenantID(ctx) || sess.PendingPurpose != sessiondomain.LoginPendingPasswordChange {
		return nil, nil //nolint:nilnil // Ineligible sessions are intentionally treated as absent.
	}
	sess.AuthenticationPending = false
	sess.PendingPurpose = sessiondomain.LoginPendingNone
	if err := m.Store.Save(ctx, sess); err != nil {
		return nil, err
	}
	return authenticationContextFromSession(sess), nil
}

func authenticationContextFromSession(sess *sessiondomain.LoginSession) *authdomain.AuthenticationContext {
	return withSessionRisk(&authdomain.AuthenticationContext{
		UserID: sess.UserID, AuthTime: sess.AuthTime, AMR: slices.Clone(sess.AMR), ACR: sess.ACR,
		SessionID: sess.ID, AuthenticationPending: sess.AuthenticationPending,
		PendingPurpose: sess.PendingPurpose, EnrollmentDeadline: sess.EnrollmentDeadline,
		EnrollmentBypassID: sess.EnrollmentBypassID, StepUpAt: sess.StepUpAt,
	}, sess)
}

// RecordStepUp は session に step-up 再認証の成立時刻を刻む。pending な
// session や別テナントの session には作用させない。成立後の AuthenticationContext を返す。
func (m *SessionManager) RecordStepUp(
	ctx context.Context,
	sessionID string,
	now time.Time,
) (*authdomain.AuthenticationContext, error) {
	if now.IsZero() {
		now = clock.Now()
	}
	sess, err := m.Store.Find(ctx, sessionID, now)
	if err != nil || sess == nil {
		return nil, err
	}
	if sess.TenantID != tenantports.TenantID(ctx) || sess.AuthenticationPending {
		return nil, nil //nolint:nilnil // Ineligible sessions are intentionally treated as absent.
	}
	sess.StepUpAt = now.Unix()
	if err := m.Store.Save(ctx, sess); err != nil {
		return nil, err
	}
	return withSessionRisk(&authdomain.AuthenticationContext{
		UserID:                sess.UserID,
		AuthTime:              sess.AuthTime,
		AMR:                   slices.Clone(sess.AMR),
		ACR:                   sess.ACR,
		SessionID:             sess.ID,
		AuthenticationPending: sess.AuthenticationPending,
		StepUpAt:              sess.StepUpAt,
	}, sess), nil
}

func (m *SessionManager) Resolve(ctx context.Context, headers authdomain.Headers) (*authdomain.AuthenticationContext, error) {
	sid := sessionIDFromCookieHeader(ctx, headers.Get("Cookie"))
	if sid == "" {
		return nil, nil //nolint:nilnil // A missing session cookie is an anonymous request, not an error.
	}
	sess, err := m.Store.Find(ctx, sid, m.now())
	if err != nil {
		return nil, err
	}
	if sess == nil {
		return nil, nil //nolint:nilnil // An unknown session is an anonymous request, not an error.
	}
	if sess.TenantID != tenantports.TenantID(ctx) {
		return nil, nil //nolint:nilnil // A session from another tenant is intentionally treated as absent.
	}
	// last_seen_at の書き込みはここで一括して行い、oauth2/account/admin 等の呼び出し側に
	// touch 契機を分散配線しない。実際の書き込み量は adapter 側の粗粒度ガード
	// (LoginSessionTouchInterval) が抑える。best-effort であり
	// 失敗しても認証解決自体は妨げない。
	_ = m.Store.Touch(ctx, sess.ID, clock.Now())
	return authenticationContextFromSession(sess), nil
}

// Revoke は、SAML のシングルログアウトと WS-Federation のサインアウトで、Cookie が指すセッションを
// logout として終える。
func (m *SessionManager) Revoke(ctx context.Context, cookieHeader string) error {
	return m.End(ctx, sessionIDFromCookieHeader(ctx, cookieHeader), spec.SessionEndLogout, clock.Now())
}

// End は、要求のテナントの有効なセッション sid を reason で終え、使用量の減算と SessionEnded を
// 本人や管理者の失効と同じ終了に通す (REQ-AUTHENTICATION-045)。有効なセッションがなければ何もしない。
func (m *SessionManager) End(ctx context.Context, sid string, reason spec.SessionEndReason, now time.Time) error {
	return endActiveSession(ctx, SessionDeps{Store: m.Store, Emit: m.Emit, QuotaRepo: m.QuotaRepo}, sid, reason, now)
}

// SessionIDFromCookie extracts the session id from a Cookie header without
// revoking it. RP-Initiated Logout (/end_session) uses this as the fallback
// session resolution when no id_token_hint was given (decision 4).
func (m *SessionManager) SessionIDFromCookie(ctx context.Context, cookieHeader string) string {
	return sessionIDFromCookieHeader(ctx, cookieHeader)
}

// sessionIDFromCookieHeader は Cookie ヘッダからセッション ID を選ぶ唯一の場所である。
//
// 要求のテナントに発行する名前だけを読み、接頭辞の違う同名の Cookie は無視する。無視しないと、平文の
// HTTP から書き込まれた Cookie を受け入れる。解決・失効・参照でこの選択が食い違うと、片方だけが
// セッションを見つける状態になる (REQ-AUTHENTICATION-035)。
func sessionIDFromCookieHeader(ctx context.Context, cookieHeader string) string {
	return parseCookies(cookieHeader)[tenantcontext.CookieName(ctx, SessionCookie)]
}

func parseCookies(header string) map[string]string {
	out := map[string]string{}
	if header == "" {
		return out
	}
	for part := range strings.SplitSeq(header, ";") {
		part = strings.TrimSpace(part)
		name, value, ok := strings.Cut(part, "=")
		if !ok || name == "" {
			continue
		}
		if dec, err := url.QueryUnescape(value); err == nil {
			out[name] = dec
		} else {
			out[name] = value
		}
	}
	return out
}
