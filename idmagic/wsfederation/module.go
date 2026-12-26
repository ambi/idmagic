// Package wsfederation は WS-Federation モジュールの DI 組立を所有する。
package wsfederation

import (
	"context"

	signinports "github.com/ambi/idmagic/idmagic/authentication/signin/ports"
	claimports "github.com/ambi/idmagic/idmagic/claimmapping/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	samltoken "github.com/ambi/idmagic/idmagic/shared/security/tokens_saml"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedhttp "github.com/ambi/idmagic/idmagic/wsfederation/internal/handlers_http"
	wsfedusecases "github.com/ambi/idmagic/idmagic/wsfederation/internal/usecases"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"

	"github.com/labstack/echo/v5"
)

type Module struct {
	RPRepo wsfedports.WsFedRelyingPartyRepository
	// ObservationRepo は、管理者が取り込んだ Entra の登録値の観測記録を保存する。
	ObservationRepo wsfedports.EntraFederationObservationRepository
	// RealmDiscovery は、ドメインの解除の前に Microsoft のレルム探索で Entra の送り先を確かめる。
	// API の組み立て地点が設定から結ぶ。nil なら探索を無効として扱い、観測記録だけで判定する。
	RealmDiscovery     wsfedports.EntraRealmDiscovery
	ValidateIdentifier func(context.Context, string, wsfeddomain.UsernameTokenIdentifier) (bool, error)
}

func (m Module) Register(g *echo.Group, deps support.Deps, authenticator *support.Authenticator,
	applicationGate wsfedhttp.ApplicationGate, sessions wsfedhttp.Sessions, secondFactors wsfedhttp.SecondFactorSteps,
	userRepo userports.UserRepository, federationSigner samltoken.SignerProvider,
	messageIDReplayStore wsfedports.MessageIDReplayStore, passwords signinports.PasswordAuthenticator,
	attrSchemaRepo claimports.TenantAttributeSchemaRepo, sourceOwnership userports.UserSourceOwnershipGuard,
) {
	wsfedhttp.RegisterRoutes(g, wsfedhttp.Deps{
		Deps: deps, Authenticator: authenticator, ApplicationGate: applicationGate, Sessions: sessions,
		SecondFactors: secondFactors, WsFedRPRepo: m.RPRepo, EntraObservations: m.ObservationRepo, EntraRealms: m.RealmDiscovery,
		UserRepo: userRepo, FederationSigner: federationSigner, MessageIDReplayStore: messageIDReplayStore,
		Passwords: passwords, AttrSchemaRepo: attrSchemaRepo, SourceOwnership: sourceOwnership,
		IdentifierValidator: m.ValidateIdentifier,
	})
}

// RelyingPartyAdministration は、Application のカタログが使う RP の管理操作を返す。
// RP の保存先がなければ nil を返す。
func (m Module) RelyingPartyAdministration() wsfedports.RelyingPartyAdministration {
	if m.RPRepo == nil {
		return nil
	}
	return wsfedusecases.RelyingPartyAdministration{RPRepo: m.RPRepo, ValidateIdentifier: m.ValidateIdentifier}
}

func UsernameTokenIdentifierValidator(schemas claimports.TenantAttributeSchemaRepo, connectorAvailable func(context.Context, string, string) (bool, error)) func(context.Context, string, wsfeddomain.UsernameTokenIdentifier) (bool, error) {
	return func(ctx context.Context, tenantID string, identifier wsfeddomain.UsernameTokenIdentifier) (bool, error) {
		if schemas == nil || connectorAvailable == nil {
			return false, nil
		}
		schema, err := schemas.FindByTenant(ctx, tenantID)
		if err != nil || schema == nil {
			return false, err
		}
		if _, valid := schema.LoginIdentifier(identifier.AttributeKey); !valid {
			return false, nil
		}
		return connectorAvailable(ctx, tenantID, identifier.ConnectorID)
	}
}
