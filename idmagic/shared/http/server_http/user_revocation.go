package server_http

import (
	"context"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
)

// userRevoker は SharedSignals の反応器のうち、ここが使う操作である。
type userRevoker interface {
	RevokeUser(ctx context.Context, revocation ssdomain.UserRevocation) error
}

// userRevocationFor は、Authentication と OAuth2 のイベントを User の失効へ変換する
// (REQ-SHAREDSIGNALS-012)。SharedSignals がこれらのモジュールへ依存すると循環するので、組み立ての
// 地点に置く。ログアウト、アイドル、絶対期限は、一つの端末の出来事なので失効にしない。
func userRevocationFor(event spec.DomainEvent) (ssdomain.UserRevocation, bool) {
	switch e := event.(type) {
	case *authdomain.SessionEnded:
		if (e.Reason == spec.SessionEndSelfRevoke || e.Reason == spec.SessionEndAdminRevoke) && !e.AllSessions {
			return ssdomain.UserRevocation{}, false
		}
		initiator := ssdomain.InitiatingEntityAdmin
		if e.ActorUserID == e.UserID {
			initiator = ssdomain.InitiatingEntityUser
		}
		reason, revokes := sessionEndRevocationReason(e.Reason)
		return ssdomain.UserRevocation{TenantID: e.TenantID, UserID: e.UserID, Reason: reason, Initiator: initiator, At: e.At}, revokes
	case *authdomain.PasswordChanged:
		return ssdomain.UserRevocation{
			TenantID: e.TenantID, UserID: e.UserID, Reason: ssdomain.RevocationReasonPasswordChanged,
			Initiator: ssdomain.InitiatingEntityUser, At: e.At,
		}, true
	case *authdomain.AuthenticatorResetCompleted:
		return ssdomain.UserRevocation{
			TenantID: e.TenantID, UserID: e.UserID, Reason: ssdomain.RevocationReasonAuthenticatorChanged,
			Initiator: ssdomain.InitiatingEntityAdmin, At: e.At,
		}, true
	case *oauthdomain.RefreshTokenReuseDetected:
		return ssdomain.UserRevocation{
			TenantID: e.TenantID, UserID: e.UserID, Reason: ssdomain.RevocationReasonRefreshTokenReuse,
			Initiator: ssdomain.InitiatingEntityPolicy, At: e.At,
		}, e.UserID != ""
	}
	return ssdomain.UserRevocation{}, false
}

func sessionEndRevocationReason(reason spec.SessionEndReason) (ssdomain.RevocationReason, bool) {
	switch reason {
	case spec.SessionEndSelfRevoke, spec.SessionEndAdminRevoke:
		return ssdomain.RevocationReasonSessionRevoked, true
	case spec.SessionEndPasswordChange:
		return ssdomain.RevocationReasonPasswordChanged, true
	case spec.SessionEndMfaChange:
		return ssdomain.RevocationReasonAuthenticatorChanged, true
	}
	return "", false
}

// userFinder は IdManagement の User の保存先のうち、ここが使う操作である。
type userFinder interface {
	FindBySub(ctx context.Context, sub string) (*userdomain.User, error)
}

// revokeUserAccess は、Authentication の管理者の操作が、対象を変える前に User を失効させる操作を返す。
// 失効エポックは User ごとに一行なので、別のテナントの User を指す要求が行を作らないよう、所属を確かめる。
func revokeUserAccess(users userFinder, revoker userRevoker) authentication.RevokeUserAccess {
	return func(ctx context.Context, end authentication.UserAccessEnd) error {
		user, err := users.FindBySub(ctx, end.UserID)
		if err != nil || user == nil || user.TenantID != end.TenantID {
			return err
		}
		revocation, revokes := userRevocationFor(&authdomain.SessionEnded{
			At: end.At, TenantID: end.TenantID, UserID: end.UserID, ActorUserID: end.ActorUserID, Reason: end.Reason, AllSessions: true,
		})
		if !revokes {
			return nil
		}
		return revoker.RevokeUser(ctx, revocation)
	}
}

// userRevocationEmit は、イベントを記録した後に User の失効へ反応させる。失効のうち
// 失われてはならないものは、元の変更と一緒に確定しているか、変更の前に確定している。ここでは外部への伝播を担い、
// 操作はすでに確定していて Emit は誤りを返せないので、反応の失敗はログに残して続ける。
func userRevocationEmit(emit func(spec.DomainEvent), revoker userRevoker) func(spec.DomainEvent) {
	return func(event spec.DomainEvent) {
		if emit != nil {
			emit(event)
		}
		revocation, revokes := userRevocationFor(event)
		if !revokes {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := revoker.RevokeUser(ctx, revocation); err != nil {
			logging.Error(ctx, "user revocation failed", "error", err, "user_id", revocation.UserID, "tenant_id", revocation.TenantID)
		}
	}
}

// sessionDeleter は Authentication のセッションの保存先のうち、ここが使う操作である。
type sessionDeleter interface {
	DeleteAllForSub(ctx context.Context, sub string) error
}

// endUserSessions は、受理した SET の User のログインセッションを終わらせる操作を返す。
func endUserSessions(sessions sessionDeleter) func(context.Context, string) error {
	if sessions == nil {
		return nil
	}
	return sessions.DeleteAllForSub
}
