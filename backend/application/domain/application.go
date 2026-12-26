// Package domain は Application の aggregate 不変条件を所有する。
package domain

import (
	"errors"

	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/shared/textlimit"
)

var (
	ErrNameRequired        = errors.New("application name is required")
	ErrInvalidKind         = errors.New("invalid application kind")
	ErrInvalidStatus       = errors.New("invalid application status")
	ErrWeblinkLaunchURL    = errors.New("weblink application requires launch_url")
	ErrWeblinkHasProtocol  = errors.New("weblink application must not have a protocol")
	ErrProtocolRequired    = errors.New("application protocol is required")
	ErrServiceRequiresOIDC = errors.New("service application requires oidc protocol")
	ErrInvalidProtocolType = errors.New("invalid application protocol type")
	ErrOIDCClientID        = errors.New("oidc protocol requires client_id")
	ErrWsFedWtrealm        = errors.New("wsfed protocol requires wtrealm")
	ErrSAMLEntityID        = errors.New("saml protocol requires entity_id")
)

// ValidateApplication は Application aggregate の不変条件を検証する。
// weblink は launch_url 必須で protocol を持てない。federated は単一 protocol、
// service は OIDC protocol を必須とする。
func ValidateApplication(app *Application) error {
	if app.Name == "" {
		return ErrNameRequired
	}
	if !app.Kind.Valid() {
		return ErrInvalidKind
	}
	if !app.Status.Valid() {
		return ErrInvalidStatus
	}
	if app.Kind == ApplicationWeblink {
		if app.LaunchURL == "" {
			return ErrWeblinkLaunchURL
		}
		if app.Protocol != nil {
			return ErrWeblinkHasProtocol
		}
		return nil
	}
	if app.Protocol == nil {
		return ErrProtocolRequired
	}
	if app.Kind == ApplicationService && app.Protocol.Type != ApplicationProtocolOIDC {
		return ErrServiceRequiresOIDC
	}
	return ValidateProtocol(*app.Protocol)
}

// ValidateProtocol は Application が持つ単一 protocol 参照を検証する。
// oidc は client_id、wsfed は wtrealm を必須とする。
func ValidateProtocol(protocol ApplicationProtocol) error {
	if !protocol.Type.Valid() {
		return ErrInvalidProtocolType
	}
	switch protocol.Type {
	case ApplicationProtocolOIDC:
		if protocol.ClientID == "" {
			return ErrOIDCClientID
		}
	case ApplicationProtocolWsFed:
		if protocol.Wtrealm == "" {
			return ErrWsFedWtrealm
		}
		// wtrealm は wsfed_relying_parties の主キーの成分になる。上限には
		// SamlServiceProvider / WsFedRelyingParty と同じ数を使う。
		return textlimit.CheckKeyString("wtrealm", protocol.Wtrealm, spec.LengthWtrealm, spec.BytesWtrealm)
	case ApplicationProtocolSAML:
		if protocol.EntityID == "" {
			return ErrSAMLEntityID
		}
		return textlimit.CheckKeyString("entity_id", protocol.EntityID, spec.LengthSamlEntityID, spec.BytesSamlEntityID)
	}
	return nil
}
