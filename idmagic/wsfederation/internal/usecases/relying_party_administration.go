package usecases

import (
	"context"
	"errors"
	"strings"
	"time"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"
)

const (
	defaultNameIDFormat = "urn:oasis:names:tc:SAML:1.1:nameid-format:unspecified"
	defaultNameIDSource = "user_id"
)

// RelyingPartyAdministration は wsfedports.RelyingPartyAdministration を RP の保存先で実装する。
type RelyingPartyAdministration struct {
	RPRepo             wsfedports.WsFedRelyingPartyRepository
	ValidateIdentifier func(context.Context, string, wsfeddomain.UsernameTokenIdentifier) (bool, error)
}

var _ wsfedports.RelyingPartyAdministration = RelyingPartyAdministration{}

func (a RelyingPartyAdministration) Find(ctx context.Context, tenantID, wtrealm string) (*wsfeddomain.WsFedRelyingParty, error) {
	return a.RPRepo.FindByWtrealm(ctx, tenantID, wtrealm)
}

func (a RelyingPartyAdministration) CreateForApplication(ctx context.Context, in wsfedports.CreateApplicationRelyingPartyInput) error {
	rp := &wsfeddomain.WsFedRelyingParty{
		TenantID: in.TenantID, Wtrealm: in.Wtrealm, DisplayName: in.DisplayName, ReplyURLs: in.ReplyURLs,
		ClaimPolicy: claimdomain.ClaimMappingPolicy{NameID: claimdomain.NameIdConfiguration{
			Format: nonEmpty(in.NameIDFormat, defaultNameIDFormat), SourceAttribute: nonEmpty(in.NameIDSource, defaultNameIDSource),
		}},
		CreatedAt: in.Now,
	}
	return a.CreateSeed(ctx, rp)
}

// CreateSeed は初期データの完全なクレーム方針にも管理操作と同じ検証を適用する。
func (a RelyingPartyAdministration) CreateSeed(ctx context.Context, rp *wsfeddomain.WsFedRelyingParty) error {
	if err := rp.Validate(); err != nil {
		return err
	}
	// Entra の realm は Microsoft 365 のアプリが使うので、汎用の作成では登録済みとして扱う（REQ-APPLICATION-007）。
	if rp.Wtrealm == wsfeddomain.EntraRealm {
		return wsfedports.ErrRelyingPartyAlreadyRegistered
	}
	return a.RPRepo.Create(ctx, rp)
}

func (a RelyingPartyAdministration) Update(ctx context.Context, in wsfedports.UpdateRelyingPartyInput) error {
	if in.IdentifierSpecified && in.UsernameTokenIdentifier != nil {
		if a.ValidateIdentifier == nil {
			return wsfedports.ErrInvalidUsernameTokenIdentifier
		}
		valid, err := a.ValidateIdentifier(ctx, in.TenantID, *in.UsernameTokenIdentifier)
		if err != nil {
			return err
		}
		if !valid {
			return wsfedports.ErrInvalidUsernameTokenIdentifier
		}
	}
	if in.EntraApplicationID != "" {
		if !in.IdentifierSpecified {
			return wsfedports.ErrInvalidUsernameTokenIdentifier
		}
		return a.RPRepo.UpdateEntra(ctx, in.TenantID, in.EntraApplicationID, func(rp *wsfeddomain.WsFedRelyingParty, _ []*wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
			if rp == nil {
				return wsfedports.RelyingPartyUnchanged, wsfedports.ErrRelyingPartyNotFound
			}
			rp.UsernameTokenIdentifier = in.UsernameTokenIdentifier
			rp.UpdatedAt = in.Now
			return wsfedports.RelyingPartySaved, nil
		})
	}
	if in.TokenType != nil && *in.TokenType != "" && !in.TokenType.Valid() {
		return wsfedports.ErrInvalidTokenType
	}
	return a.RPRepo.Update(ctx, in.TenantID, in.Wtrealm, func(rp *wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
		if rp == nil {
			return wsfedports.RelyingPartyUnchanged, wsfedports.ErrRelyingPartyNotFound
		}
		if in.ReplyURLs != nil {
			rp.ReplyURLs = *in.ReplyURLs
		}
		if in.Audience != nil {
			rp.Audience = strings.TrimSpace(*in.Audience)
		}
		if in.TokenType != nil {
			rp.TokenType = *in.TokenType
		}
		if in.NameIDFormat != nil {
			rp.ClaimPolicy.NameID.Format = *in.NameIDFormat
		}
		if in.NameIDSource != nil {
			rp.ClaimPolicy.NameID.SourceAttribute = *in.NameIDSource
		}
		if in.Rules != nil {
			rp.ClaimPolicy.Rules = *in.Rules
		}
		if in.IdentifierSpecified {
			rp.UsernameTokenIdentifier = in.UsernameTokenIdentifier
		}
		rp.UpdatedAt = in.Now
		return wsfedports.RelyingPartySaved, nil
	})
}

var (
	// ErrApplicationOwned は、Application に属する RP を管理 API から上書きまたは削除しようとしたことを表す。
	ErrApplicationOwned = errors.New("relying party is owned by an application")
	// ErrEntraRealmReserved は、Entra の realm を通常の RP として登録しようとしたことを表す。共通のエンド
	// ポイントは Entra の realm を受けないので、その RP は使えない。
	ErrEntraRealmReserved = errors.New("the Entra realm is reserved for Microsoft 365 applications")
)

// RegisterRelyingPartyInput は、管理 API の登録が RP を置き換える内容である。
type RegisterRelyingPartyInput struct {
	TenantID                string
	Wtrealm                 string
	DisplayName             string
	ReplyURLs               []string
	Audience                string
	ClaimPolicy             claimdomain.ClaimMappingPolicy
	UsernameTokenIdentifier *wsfeddomain.UsernameTokenIdentifier
	Now                     time.Time
}

// Register は管理 API の登録（REQ-WSFEDERATION-001）で、同じ wtrealm の RP を作成時刻を保って置き換えるか作る。
// Entra の realm は ErrEntraRealmReserved で、Application に属する RP は ErrApplicationOwned で、長さの違反は
// Validate のエラーで拒否する。
func (a RelyingPartyAdministration) Register(ctx context.Context, in RegisterRelyingPartyInput) (*wsfeddomain.WsFedRelyingParty, bool, error) {
	if in.Wtrealm == wsfeddomain.EntraRealm {
		return nil, false, ErrEntraRealmReserved
	}
	rp := &wsfeddomain.WsFedRelyingParty{
		TenantID: in.TenantID, Wtrealm: in.Wtrealm, DisplayName: in.DisplayName, ReplyURLs: in.ReplyURLs,
		Audience: in.Audience, ClaimPolicy: in.ClaimPolicy, CreatedAt: in.Now, UpdatedAt: in.Now,
		UsernameTokenIdentifier: in.UsernameTokenIdentifier,
	}
	if err := rp.Validate(); err != nil {
		return nil, false, err
	}
	replaced, err := a.replaceUnowned(ctx, rp)
	if err != nil || replaced != nil {
		return replaced, false, err
	}
	err = a.RPRepo.Create(ctx, rp)
	if errors.Is(err, wsfedports.ErrRelyingPartyAlreadyRegistered) {
		// 作る直前に別の登録が確定していれば、その RP を置き換える。
		replaced, err := a.replaceUnowned(ctx, rp)
		return replaced, false, err
	}
	if err != nil {
		return nil, false, err
	}
	return rp, true, nil
}

// replaceUnowned は、Application に属さない RP の内容を rp に置き換え、作成時刻を保つ。RP がなければ nil を返す。
func (a RelyingPartyAdministration) replaceUnowned(ctx context.Context, rp *wsfeddomain.WsFedRelyingParty) (*wsfeddomain.WsFedRelyingParty, error) {
	var replaced *wsfeddomain.WsFedRelyingParty
	err := a.RPRepo.Update(ctx, rp.TenantID, rp.Wtrealm, func(current *wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
		if current == nil {
			return wsfedports.RelyingPartyUnchanged, nil
		}
		if err := refuseOwned(current); err != nil {
			return wsfedports.RelyingPartyUnchanged, err
		}
		replacement := *rp
		replacement.CreatedAt = current.CreatedAt
		*current, replaced = replacement, &replacement
		return wsfedports.RelyingPartySaved, nil
	})
	return replaced, err
}

// DeleteStandalone は管理 API の削除で、カタログの外の RP を冪等に消す。Application に属する RP は
// ErrApplicationOwned で拒否して残す。Microsoft 365 の Application の Entra の連携は通常の RP ではないので、
// 見つからず消さない。
func (a RelyingPartyAdministration) DeleteStandalone(ctx context.Context, tenantID, wtrealm string) error {
	return a.RPRepo.Update(ctx, tenantID, wtrealm, func(rp *wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
		if rp == nil {
			return wsfedports.RelyingPartyUnchanged, nil
		}
		return wsfedports.RelyingPartyDeleted, refuseOwned(rp)
	})
}

// refuseOwned は、汎用の管理 API が変えてはならない、Application に属する RP を拒否する。
func refuseOwned(rp *wsfeddomain.WsFedRelyingParty) error {
	if rp != nil && rp.ApplicationID != "" {
		return ErrApplicationOwned
	}
	return nil
}

func (a RelyingPartyAdministration) DeleteForApplication(ctx context.Context, tenantID, wtrealm string) error {
	return a.RPRepo.Delete(ctx, tenantID, wtrealm)
}

// FindEntra は、Microsoft 365 の Application の Entra の連携を返す。存在しなければ (nil, nil)。
func (a RelyingPartyAdministration) FindEntra(ctx context.Context, tenantID, applicationID string) (*wsfeddomain.WsFedRelyingParty, error) {
	return a.RPRepo.FindEntra(ctx, tenantID, applicationID)
}

// DeleteEntraForApplication は、Microsoft 365 の Application の削除に合わせて Entra の連携を消す。ドメインが
// 残れば消さずに wsfeddomain.ErrEntraFederationDomainsRemain を返す。
func (a RelyingPartyAdministration) DeleteEntraForApplication(ctx context.Context, tenantID, applicationID string) error {
	return a.RPRepo.DeleteEntra(ctx, tenantID, applicationID)
}

func nonEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
