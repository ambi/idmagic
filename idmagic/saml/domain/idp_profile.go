package domain

import (
	"errors"
	"fmt"
	"time"
)

const DefaultIDPProfileID = "default"

type IDPProfileMode string

const (
	IDPProfileModeShared    IDPProfileMode = "shared"
	IDPProfileModeDedicated IDPProfileMode = "dedicated"
)

var (
	ErrInvalidIDPProfile              = errors.New("invalid SAML identity provider profile")
	ErrDedicatedIDPProfileCardinality = errors.New("dedicated SAML identity provider profile can be assigned to only one service provider")
	ErrIDPProfileInUse                = errors.New("SAML identity provider profile is in use")
	ErrDefaultIDPProfile              = errors.New("default SAML identity provider profile cannot be changed or deleted")
)

func (m IDPProfileMode) Valid() bool {
	return m == IDPProfileModeShared || m == IDPProfileModeDedicated
}

type SamlIdentityProviderProfile struct {
	TenantID  string         `json:"tenant_id"`
	ProfileID string         `json:"profile_id"`
	Name      string         `json:"name"`
	Mode      IDPProfileMode `json:"mode"`
	IsDefault bool           `json:"is_default"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

// ValidateBindings は、boundServiceProviderCount 件の SP に割り当てられるかだけを確かめる。
func (p SamlIdentityProviderProfile) ValidateBindings(boundServiceProviderCount int) error {
	if boundServiceProviderCount < 0 {
		return fmt.Errorf("%w: negative service provider count", ErrInvalidIDPProfile)
	}
	if p.Mode == IDPProfileModeDedicated && boundServiceProviderCount > 1 {
		return ErrDedicatedIDPProfileCardinality
	}
	return nil
}

// Validate は、割り当てによらず成り立つ条件を確かめる。
func (p SamlIdentityProviderProfile) Validate() error {
	if p.TenantID == "" || p.ProfileID == "" || p.Name == "" || !p.Mode.Valid() {
		return ErrInvalidIDPProfile
	}
	if p.IsDefault != (p.ProfileID == DefaultIDPProfileID) {
		return ErrInvalidIDPProfile
	}
	if p.IsDefault && p.Mode != IDPProfileModeShared {
		return ErrInvalidIDPProfile
	}
	return nil
}
