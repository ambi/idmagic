package domain

import (
	"time"

	claimdomain "github.com/ambi/idmagic/backend/claimmapping/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/shared/textlimit"
)

// WsFedTokenType は発行 assertion の SAML バージョン。RSTR の TokenType にもなる。
type WsFedTokenType string

const (
	TokenTypeSAML11 WsFedTokenType = "urn:oasis:names:tc:SAML:1.0:assertion"
	TokenTypeSAML20 WsFedTokenType = "urn:oasis:names:tc:SAML:2.0:assertion"
)

func (t WsFedTokenType) Valid() bool {
	return t == TokenTypeSAML11 || t == TokenTypeSAML20
}

// WsFedRelyingParty は WS-Federation passive の relying party 登録。
type WsFedRelyingParty struct {
	TenantID                string                         `json:"tenant_id"`
	Wtrealm                 string                         `json:"wtrealm"`
	ApplicationID           string                         `json:"application_id,omitempty"`
	DisplayName             string                         `json:"display_name,omitempty"`
	ReplyURLs               []string                       `json:"reply_urls"`
	Audience                string                         `json:"audience,omitempty"`
	TokenType               WsFedTokenType                 `json:"token_type,omitempty"`
	ClaimPolicy             claimdomain.ClaimMappingPolicy `json:"claim_policy"`
	UsernameTokenIdentifier *UsernameTokenIdentifier       `json:"username_token_identifier,omitempty"`
	EntraProfile            *EntraFederationProfile        `json:"entra_profile,omitempty"`
	CreatedAt               time.Time                      `json:"created_at"`
	UpdatedAt               time.Time                      `json:"updated_at"`
}

type UsernameTokenIdentifier struct {
	AttributeKey string `json:"attribute_key"`
	ConnectorID  string `json:"connector_id"`
}

// Validate は RP 登録が保存できる形かを検査する。wtrealm は主キーの成分なので、
// 契約の上限 (コードポイント) と資源の上限 (バイト) の両方を課す。
func (rp WsFedRelyingParty) Validate() error {
	return textlimit.CheckKeyString("wtrealm", rp.Wtrealm, spec.LengthWtrealm, spec.BytesWtrealm)
}

func (rp WsFedRelyingParty) EffectiveAudience() string {
	if rp.Audience != "" {
		return rp.Audience
	}
	return rp.Wtrealm
}

func (rp WsFedRelyingParty) EffectiveTokenType() WsFedTokenType {
	if rp.TokenType == TokenTypeSAML20 {
		return TokenTypeSAML20
	}
	return TokenTypeSAML11
}

type WsFedSignInIssued struct {
	At       time.Time `json:"-"`
	TenantID string    `json:"tenantId"`
	Wtrealm  string    `json:"wtrealm"`
	UserID   string    `json:"userId"`
}

func (e *WsFedSignInIssued) EventType() string     { return "WsFedSignInIssued" }
func (e *WsFedSignInIssued) OccurredAt() time.Time { return e.At }

type WsFedSignInRejected struct {
	At       time.Time `json:"-"`
	TenantID string    `json:"tenantId"`
	Wtrealm  string    `json:"wtrealm,omitempty"`
	Reason   string    `json:"reason"`
}

func (e *WsFedSignInRejected) EventType() string     { return "WsFedSignInRejected" }
func (e *WsFedSignInRejected) OccurredAt() time.Time { return e.At }

type WsFedSignOut struct {
	At       time.Time `json:"-"`
	TenantID string    `json:"tenantId"`
	Wtrealm  string    `json:"wtrealm,omitempty"`
}

func (e *WsFedSignOut) EventType() string     { return "WsFedSignOut" }
func (e *WsFedSignOut) OccurredAt() time.Time { return e.At }

type WsTrustTokenIssued struct {
	At        time.Time `json:"-"`
	TenantID  string    `json:"tenantId"`
	AppliesTo string    `json:"appliesTo"`
	UserID    string    `json:"userId"`
}

func (e *WsTrustTokenIssued) EventType() string     { return "WsTrustTokenIssued" }
func (e *WsTrustTokenIssued) OccurredAt() time.Time { return e.At }

type WsTrustTokenRejected struct {
	At        time.Time `json:"-"`
	TenantID  string    `json:"tenantId"`
	AppliesTo string    `json:"appliesTo,omitempty"`
	Reason    string    `json:"reason"`
}

func (e *WsTrustTokenRejected) EventType() string     { return "WsTrustTokenRejected" }
func (e *WsTrustTokenRejected) OccurredAt() time.Time { return e.At }

type EntraFederationConfigured struct {
	At        time.Time `json:"-"`
	TenantID  string    `json:"tenantId"`
	Domain    string    `json:"domain"`
	IssuerURI string    `json:"issuerUri"`
}

func (e *EntraFederationConfigured) EventType() string     { return "EntraFederationConfigured" }
func (e *EntraFederationConfigured) OccurredAt() time.Time { return e.At }

// EntraFederationDomainRemoved は、切り戻しを確かめたドメインを Entra の定型設定から外したことを表す。
type EntraFederationDomainRemoved struct {
	At            time.Time            `json:"-"`
	TenantID      string               `json:"tenantId"`
	Domain        string               `json:"domain"`
	IssuerURI     string               `json:"issuerUri"`
	ConfirmedBy   EntraReleaseEvidence `json:"confirmedBy"`
	ApplicationID string               `json:"applicationId"`
}

func (e *EntraFederationDomainRemoved) EventType() string     { return "EntraFederationDomainRemoved" }
func (e *EntraFederationDomainRemoved) OccurredAt() time.Time { return e.At }
