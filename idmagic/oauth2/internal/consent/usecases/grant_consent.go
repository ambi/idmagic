package usecases

import (
	"context"
	"errors"
	"time"

	consentports "github.com/ambi/idmagic/idmagic/oauth2/consent/ports"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// ConsentLifetime は認可の画面で許可した同意の有効期間である。
const ConsentLifetime = 365 * 24 * time.Hour

// ConsentGrant は、認可の画面で利用者がクライアントへ許可した同意の入力である。
type ConsentGrant struct {
	UserID               string
	ClientID             string
	Scopes               []string
	AuthorizationDetails []spec.AuthorizationDetail
}

// GrantConsent は、利用者がクライアントへ許可した同意を保存する。同じ利用者とクライアントの同意は
// 置き換える。新しい同意と撤回済みの同意の再付与だけが consents の使用量を一つ使い、
// 保存に失敗した付与の分は戻す（REQ-TENANCY-050）。
func GrantConsent(ctx context.Context, deps ConsentDeps, tenantID string, in ConsentGrant, now time.Time) (*oauthdomain.Consent, error) {
	consent := &oauthdomain.Consent{
		UserID: in.UserID, ClientID: in.ClientID,
		Scopes: in.Scopes, State: oauthdomain.ConsentGranted,
		GrantedAt: now, ExpiresAt: now.Add(ConsentLifetime),
		AuthorizationDetails: in.AuthorizationDetails,
	}
	if err := holdConsent(ctx, deps, tenantID, now, consentWrites{
		find: func() (*oauthdomain.Consent, error) {
			return deps.ConsentRepo.Find(ctx, tenantID, in.UserID, in.ClientID)
		},
		grant: func() error { return deps.ConsentRepo.Grant(ctx, tenantID, consent) },
		renew: func() error { return deps.ConsentRepo.Renew(ctx, tenantID, consent) },
	}); err != nil {
		return nil, err
	}
	emit(deps.Emit, &oauthdomain.ConsentGrantedEvent{At: now, TenantID: tenantID, UserID: in.UserID, ClientID: in.ClientID, Scopes: in.Scopes})
	if len(in.AuthorizationDetails) > 0 {
		emit(deps.Emit, &oauthdomain.AuthorizationDetailsConsented{
			At: now, TenantID: tenantID, UserID: in.UserID, ClientID: in.ClientID,
			DetailTypes: oauthdomain.DetailTypes(in.AuthorizationDetails),
		})
	}
	return consent, nil
}

// maxConsentAttempts は、同じ行への付与と撤回が重なったときに、読み直してやり直す回数の上限である。
const maxConsentAttempts = 5

var errConsentContended = errors.New("consent changed repeatedly while it was being granted")

// consentWrites は、一つの同意か Agent への代行の付与を読み書きする操作である。
type consentWrites struct {
	find         func() (*oauthdomain.Consent, error)
	grant, renew func() error
}

// holdConsent は、同意か付与を書き、新しく行を占めたときだけ consents の使用量を一つ使う。使うかは読んだ状態から
// 決め、書き込みはその状態のままのときだけ成り立つ。間に別の付与か撤回が確定していれば、読み直してやり直す。
func holdConsent(ctx context.Context, deps ConsentDeps, tenantID string, now time.Time, writes consentWrites) error {
	for range maxConsentAttempts {
		existing, err := writes.find()
		if err != nil {
			return err
		}
		if consumesConsentQuota(existing) {
			err = grantWithinQuota(ctx, deps, tenantID, now, writes.grant)
		} else {
			err = writes.renew()
		}
		if !errors.Is(err, consentports.ErrConsentHeld) && !errors.Is(err, consentports.ErrConsentNotHeld) {
			return err
		}
	}
	return errConsentContended
}

func grantWithinQuota(ctx context.Context, deps ConsentDeps, tenantID string, now time.Time, grant func() error) error {
	reservation, err := tenantports.ReserveQuota(ctx, deps.QuotaRepo, tenantID, tenancydomain.ResourceConsents, 1)
	if qErr, ok := errors.AsType[*tenancydomain.QuotaExceededError](err); ok {
		emit(deps.Emit, &tenancydomain.QuotaExceeded{At: now, TenantID: tenantID, Resource: qErr.Resource, HardLimit: true})
	}
	if err != nil {
		return err
	}
	defer reservation.Release(ctx)
	if err := grant(); err != nil {
		return err
	}
	reservation.Keep()
	return nil
}

// consumesConsentQuota は、同意の付与が consents の使用量を一つ使うかを返す。新しい同意と撤回済みの同意の
// 再付与だけが使い、付与済みの同意のスコープの変更は二重に数えない。期限切れの行は枠を持ったままなので使わない。
func consumesConsentQuota(existing *oauthdomain.Consent) bool {
	return existing == nil || existing.State == oauthdomain.ConsentRevoked
}
