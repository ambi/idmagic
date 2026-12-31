package usecases

// self-service のセッション一覧と失効。actor.sub == target.sub に固定し、
// 本人は自分の LoginSession のみ参照・失効できる。失効は、同じ sid のリフレッシュトークンの失効と
// 一緒に確定する (SessionStore.Revoke)。

import (
	"context"
	"sort"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	trusteddeviceports "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// ErrSessionNotFound は session/domain が定義する同じ値の別名である。errors.Is の判定は変わらない。
var ErrSessionNotFound = sessiondomain.ErrSessionNotFound

// SessionDeps はセッション use case の依存。
type SessionDeps struct {
	Store sessionports.SessionStore
	Emit  func(spec.DomainEvent)
	// QuotaRepo frees the tenant's active_sessions Hard Quota slot when a
	// session ends. The increment side lives in
	// SessionManager.CreateWithPending, which owns session creation. nil
	// skips enforcement (wiring gaps in tests/tools); production bootstrap
	// always sets it.
	QuotaRepo tenantports.QuotaRepository
	// TrustedDevices は全セッションの失効の後に記憶済みの端末をすべて失効させる
	// (REQ-AUTHENTICATION-028)。RevokeOtherSessions と AdminRevokeUserSessions では必須。
	TrustedDevices trusteddeviceports.UserDeviceRevoker
	// RevokeUserAccess は、管理者の全セッションの失効で、発行済みのトークンを先に失効させる
	// (REQ-SHAREDSIGNALS-012)。
	RevokeUserAccess sessionports.RevokeUserAccess
}

// revokeUserAccess は、管理者の全セッションの失効に伴う User の失効を、セッションに触れる前に確定させる。
func revokeUserAccess(ctx context.Context, deps SessionDeps, actorUserID, targetUserID string, now time.Time) error {
	return deps.RevokeUserAccess.Revoke(ctx, sessionports.UserAccessEnd{
		TenantID: tenantports.TenantID(ctx), UserID: targetUserID, ActorUserID: actorUserID,
		Reason: spec.SessionEndAdminRevoke, At: now,
	})
}

// revokeDevicesOnSessionRevoke は、全セッションの失効が「この利用者の既存の認証結果をすべて捨てる」
// 操作であることから、記憶済みの端末も残さない。
func revokeDevicesOnSessionRevoke(ctx context.Context, deps SessionDeps, userID string, now time.Time) error {
	return trusteddeviceusecases.RevokeOnCredentialChange(
		ctx, deps.TrustedDevices, trusteddeviceusecases.EmitWithoutError(deps.Emit),
		tenantports.TenantID(ctx), userID, spec.TrustedDeviceSessionRevoke, authusecases.NormalizedNow(now),
	)
}

// endSession は、ログインセッションを失効させる経路がすべて通る唯一の終了である
// (REQ-AUTHENTICATION-045)。保存先の失効がこの呼び出しで失効させたときだけ、期限内なら
// active_sessions を一つ減らし、SessionEnded を発行する。期限切れのセッションは使用量の
// 再集計の件数に入らないので減らさない。nil の QuotaRepo は減算を省く。
func endSession(
	ctx context.Context,
	deps SessionDeps,
	sess *sessiondomain.LoginSession,
	actorUserID string,
	reason spec.SessionEndReason,
	allSessions bool,
	now time.Time,
) error {
	revoked, err := deps.Store.Revoke(ctx, sess.ID, reason, now)
	if err != nil || !revoked {
		return err
	}
	return settleEndedSession(ctx, deps, sess, actorUserID, reason, allSessions, now)
}

// settleEndedSession は、この呼び出しが失効させたセッションの終了の作用を起こす。
func settleEndedSession(
	ctx context.Context,
	deps SessionDeps,
	sess *sessiondomain.LoginSession,
	actorUserID string,
	reason spec.SessionEndReason,
	allSessions bool,
	now time.Time,
) error {
	if deps.QuotaRepo != nil && now.Before(sess.ExpiresAt) {
		if err := deps.QuotaRepo.Decrement(ctx, sess.TenantID, tenancydomain.ResourceActiveSessions, 1); err != nil {
			return err
		}
	}
	emitSessionEnded(deps.Emit, sess, actorUserID, reason, allSessions, now)
	return nil
}

// endEverySession は、keepSessionID を除く userID の有効なセッションを、残らなくなるまで終わらせる。
// セッションごとに確定するので、途中で失敗しても、やり直しが残りを終わらせる。
func endEverySession(
	ctx context.Context,
	deps SessionDeps,
	userID, keepSessionID, actorUserID string,
	reason spec.SessionEndReason,
	allSessions bool,
	now time.Time,
) error {
	for {
		sessions, err := deps.Store.NextToRevoke(ctx, userID, keepSessionID, now)
		if err != nil || len(sessions) == 0 {
			return err
		}
		for _, sess := range sessions {
			if err := endSession(ctx, deps, sess, actorUserID, reason, allSessions, now); err != nil {
				return err
			}
		}
	}
}

// SessionView は一覧表示用のセッション射影。secret は持たず、識別子と認証情報のみ。
type SessionView struct {
	ID        string
	Current   bool
	AMR       []string
	ACR       string
	StartedAt time.Time
	ExpiresAt time.Time
}

// ListSessions は sub の now で有効なセッションを開始時刻の降順で返す。currentSessionID に
// 一致するものを Current=true でマークする。
func ListSessions(
	ctx context.Context,
	store sessionports.SessionStore,
	sub, currentSessionID string,
	now time.Time,
) ([]SessionView, error) {
	if store == nil {
		return []SessionView{}, nil
	}
	sessions, err := store.ListBySub(ctx, sub, now)
	if err != nil {
		return nil, err
	}
	views := make([]SessionView, 0, len(sessions))
	for _, sess := range sessions {
		views = append(views, SessionView{
			ID:        sess.ID,
			Current:   sess.ID == currentSessionID,
			AMR:       sess.AMR,
			ACR:       sess.ACR,
			StartedAt: time.Unix(sess.AuthTime, 0).UTC(),
			ExpiresAt: sess.ExpiresAt,
		})
	}
	sort.Slice(views, func(i, j int) bool { return views[i].StartedAt.After(views[j].StartedAt) })
	return views, nil
}

// RevokeOwnSession は本人のセッション 1 件を失効する。対象が存在しないか本人のもので
// なければ ErrSessionNotFound。失効は tombstone であり、既に失効済みの対象への再送は
// idempotent に成功する (event は再送しない)。
func RevokeOwnSession(
	ctx context.Context,
	deps SessionDeps,
	sub, sessionID string,
	now time.Time,
) error {
	sess, err := deps.Store.FindOwned(ctx, sessionID, sub)
	if err != nil {
		return err
	}
	if sess == nil {
		return ErrSessionNotFound
	}
	return endSession(ctx, deps, sess, sub, spec.SessionEndSelfRevoke, false, now)
}

// RevokeOtherSessions は keepSessionID を除く本人の全セッションを失効する
// ("他のセッションを全て終了")。keepSessionID が空なら、すべてのセッションを失効する。
func RevokeOtherSessions(
	ctx context.Context,
	deps SessionDeps,
	sub, keepSessionID string,
	now time.Time,
) error {
	if err := trusteddeviceusecases.RequireRevoker(deps.TrustedDevices); err != nil {
		return err
	}
	if err := endEverySession(ctx, deps, sub, keepSessionID, sub, spec.SessionEndSelfRevoke, false, now); err != nil {
		return err
	}
	return revokeDevicesOnSessionRevoke(ctx, deps, sub, now)
}

// AdminSessionView は admin 向け一覧表示用のセッション射影。self-service
// の SessionView と異なり current マーカーの代わりに対象 UserID と LastSeenAt を持つ
// (操作者と対象ユーザーが別人のため)。
type AdminSessionView struct {
	ID         string
	UserID     string
	AMR        []string
	ACR        string
	StartedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
}

// AdminListSessions は admin が対象ユーザーの有効なセッションを開始時刻の降順で
// 一覧する。ListUserSignInActivity と同じアクセス制御
// パターン (TenantAdministrator, resource=User/input.user_id) を前提とし、
// アクセス制御自体は HTTP 層が担う。
func AdminListSessions(ctx context.Context, store sessionports.SessionStore, targetUserID string, now time.Time) ([]AdminSessionView, error) {
	if store == nil {
		return []AdminSessionView{}, nil
	}
	sessions, err := store.ListBySub(ctx, targetUserID, now)
	if err != nil {
		return nil, err
	}
	views := make([]AdminSessionView, 0, len(sessions))
	for _, sess := range sessions {
		views = append(views, AdminSessionView{
			ID: sess.ID, UserID: sess.UserID, AMR: sess.AMR, ACR: sess.ACR,
			StartedAt: time.Unix(sess.AuthTime, 0).UTC(), LastSeenAt: sess.LastSeenAt, ExpiresAt: sess.ExpiresAt,
		})
	}
	sort.Slice(views, func(i, j int) bool { return views[i].StartedAt.After(views[j].StartedAt) })
	return views, nil
}

// AdminRevokeSession は admin が対象ユーザーのセッション 1 件を失効する。
// sessionID が targetUserID の所有でなければ ErrSessionNotFound (URL 上の user_id と
// session の実所有者の不一致を fail-closed で拒否する)。RevokeMySession と同じ
// tombstone 契約で、既に失効済みの対象への再失効は idempotent に成功する。
func AdminRevokeSession(
	ctx context.Context,
	deps SessionDeps,
	actorUserID, targetUserID, sessionID string,
	now time.Time,
) error {
	sess, err := deps.Store.FindOwned(ctx, sessionID, targetUserID)
	if err != nil {
		return err
	}
	if sess == nil {
		return ErrSessionNotFound
	}
	return endSession(ctx, deps, sess, actorUserID, spec.SessionEndAdminRevoke, false, now)
}

// AdminRevokeUserSessions は admin が対象ユーザーの全セッションを失効する。
// RevokeOtherSessions と異なり、操作者自身のセッションではないため除外対象
// (keepSessionID) が無い。
func AdminRevokeUserSessions(
	ctx context.Context,
	deps SessionDeps,
	actorUserID, targetUserID string,
	now time.Time,
) error {
	if err := trusteddeviceusecases.RequireRevoker(deps.TrustedDevices); err != nil {
		return err
	}
	if err := revokeUserAccess(ctx, deps, actorUserID, targetUserID, now); err != nil {
		return err
	}
	if err := endEverySession(ctx, deps, targetUserID, "", actorUserID, spec.SessionEndAdminRevoke, true, now); err != nil {
		return err
	}
	return revokeDevicesOnSessionRevoke(ctx, deps, targetUserID, now)
}

// EndSession は RP-Initiated Logout (/end_session) など、所有者 (sub) を未検証の
// sid (id_token_hint または browser cookie から解決) を失効する。self-service の
// Revoke* と異なり FindOwned による所有者確認はしない — sid 自体が検証済みの
// id_token_hint か、本人だけが送れる browser cookie から来ているため十分な認可根拠
// となる。Find は有効な (未失効・未期限切れ) セッションのみ返すため、
// 既に失効済み・期限切れ・未知の sid は自然に no-op になる (idempotent)。
func EndSession(
	ctx context.Context,
	deps SessionDeps,
	sid string,
	now time.Time,
) error {
	return endActiveSession(ctx, deps, sid, spec.SessionEndLogout, now)
}

// endActiveSession は、要求のテナントの有効なセッション sid を、その主体自身の終了として
// reason で終える。有効なセッションがなければ何もしない。
func endActiveSession(ctx context.Context, deps SessionDeps, sid string, reason spec.SessionEndReason, now time.Time) error {
	if sid == "" {
		return nil
	}
	sess, err := deps.Store.Find(ctx, sid, now)
	if err != nil {
		return err
	}
	if sess == nil || sess.TenantID != tenantports.TenantID(ctx) {
		return nil
	}
	return endSession(ctx, deps, sess, sess.UserID, reason, false, now)
}

func emitSessionEnded(
	emit func(spec.DomainEvent),
	sess *sessiondomain.LoginSession,
	actorUserID string,
	reason spec.SessionEndReason,
	allSessions bool,
	now time.Time,
) {
	if emit == nil {
		return
	}
	emit(&authdomain.SessionEnded{
		At: authusecases.NormalizedNow(now), TenantID: sess.TenantID, UserID: sess.UserID,
		SessionID: sess.ID, ActorUserID: actorUserID, Reason: reason, AllSessions: allSessions,
	})
}

// LogoutSessions は、RP-Initiated Logout がログインセッションを解決して終わらせる操作である。
// OAuth2 が要求する形を、型を import させずに満たす。
type LogoutSessions struct {
	Manager *SessionManager
	Emit    func(spec.DomainEvent)
	// Revoker は、失効と一緒にログアウトの通知を残す。nil なら、通知を残さずに失効だけを行う。
	Revoker sessionports.LogoutRevoker
}

// SessionIDFromCookie は Cookie ヘッダーが指すセッションの ID を返す。
func (l LogoutSessions) SessionIDFromCookie(ctx context.Context, cookieHeader string) string {
	return l.Manager.SessionIDFromCookie(ctx, cookieHeader)
}

// Owner は sid のセッションの主体を返す。有効なセッションがなければ ok=false を返す。
func (l LogoutSessions) Owner(ctx context.Context, sid string) (string, bool, error) {
	if l.Manager.Store == nil {
		return "", false, nil
	}
	session, err := l.Manager.Store.Find(ctx, sid, l.Manager.now())
	if err != nil {
		return "", false, err
	}
	if session == nil {
		return "", false, nil
	}
	return session.UserID, true, nil
}

// End は sid のセッションを終わらせ、その主体を返す。有効なセッションがなければ found=false を返し、何もしない。
// 読み取りか失効に失敗したら、セッションが残っているかもしれないのでエラーを返す。呼び出し側は Cookie を
// 残し、利用者がやり直せるようにする。issuer は、連携先へ送る通知の発行者である。
func (l LogoutSessions) End(ctx context.Context, sid, issuer string, now time.Time) (subject string, found bool, err error) {
	session, err := l.Manager.Store.Find(ctx, sid, now)
	if err != nil || session == nil {
		return "", false, err
	}
	deps := SessionDeps{Store: l.Manager.Store, Emit: l.Emit, QuotaRepo: l.Manager.QuotaRepo}
	if l.Revoker == nil {
		return session.UserID, true, EndSession(ctx, deps, sid, now)
	}
	revoked, err := l.Revoker.RevokeForLogout(ctx, sessionports.Logout{
		TenantID: session.TenantID, SessionID: session.ID, Subject: session.UserID, Issuer: issuer, At: now,
	})
	if err != nil || !revoked {
		return session.UserID, true, err
	}
	return session.UserID, true, settleEndedSession(ctx, deps, session, session.UserID, spec.SessionEndLogout, false, now)
}
