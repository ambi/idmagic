package domain

import (
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// ScopeDescription は、同意の画面に示すスコープの説明である (REQ-OAUTH2-145)。
type ScopeDescription struct {
	Ja string `json:"ja,omitempty"`
	En string `json:"en,omitempty"`
}

func (d ScopeDescription) validate() error {
	if strings.TrimSpace(d.Ja) == "" && strings.TrimSpace(d.En) == "" {
		return errors.New("scope_descriptions must have ja or en")
	}
	for _, text := range []string{d.Ja, d.En} {
		if utf8.RuneCountInString(text) > spec.LengthDisplayName || strings.ContainsFunc(text, unicode.IsControl) {
			return errors.New("scope_descriptions must be at most 200 characters without control characters")
		}
	}
	return nil
}

func (m McpResourceServer) validateScopeDescriptions() error {
	for scope, description := range m.ScopeDescriptions {
		if !slices.Contains(m.Scopes, scope) {
			return errors.New("scope_descriptions must name registered scopes")
		}
		if err := description.validate(); err != nil {
			return err
		}
	}
	return nil
}

// ScopeDescriptionsFor は、scopes のうち説明を持つものだけを返す。
func (m McpResourceServer) ScopeDescriptionsFor(scopes []string) map[string]ScopeDescription {
	out := maps.Clone(m.ScopeDescriptions)
	maps.DeleteFunc(out, func(scope string, _ ScopeDescription) bool { return !slices.Contains(scopes, scope) })
	return out
}
