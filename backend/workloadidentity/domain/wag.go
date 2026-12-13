package domain

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

var (
	ErrInvalidWAGProvider = errors.New("wag: invalid provider configuration")
	ErrWAGProviderOverlap = errors.New("wag: provider overlaps an existing registration")
	ErrWAGProviderChanged = errors.New("wag: provider changed during update")
)

type WAGClaimMatch struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type WAGPolicy struct {
	Resource      string          `json:"resource"`
	Claims        []WAGClaimMatch `json:"claims,omitempty"`
	Scopes        []string        `json:"scopes"`
	DefaultScopes []string        `json:"default_scopes,omitempty"`
}

type WAGProvider struct {
	ID              string
	TenantID        string
	Name            string
	Issuer          string
	Profile         WAGProviderProfile
	IssuerPartition *WAGClaimMatch
	AudienceTenant  string
	JWKS            map[string]any
	JWKSURI         string
	Policies        []WAGPolicy
	Enabled         bool
	Revision        int64
}

type WAGProviderProfile string

const (
	WAGProfileGeneric             WAGProviderProfile = "wag"
	WAGProfileClaudeManagedAgents WAGProviderProfile = "claude_managed_agents"
)

func (p WAGProvider) Validate() error {
	if strings.TrimSpace(p.Name) == "" || utf8.RuneCountInString(p.Name) > 100 || !ValidWAGResource(p.Issuer) ||
		len(p.Policies) == 0 || len(p.Policies) > 32 || utf8.RuneCountInString(p.AudienceTenant) > 2048 {
		return ErrInvalidWAGProvider
	}
	if p.IssuerPartition != nil && (!p.IssuerPartition.valid() || p.IssuerPartition.Name == "aud_tenant") {
		return ErrInvalidWAGProvider
	}
	switch p.Profile {
	case WAGProfileGeneric:
	case WAGProfileClaudeManagedAgents:
		if p.ClaudeTenant() == "" {
			return ErrInvalidWAGProvider
		}
	default:
		return ErrInvalidWAGProvider
	}
	for _, policy := range p.Policies {
		if !policy.valid() {
			return ErrInvalidWAGProvider
		}
	}
	return nil
}

// ClaudeTenant は Claude の発行元 URL の最後のパス要素にある顧客識別子を返す。
func (p WAGProvider) ClaudeTenant() string {
	u, err := url.Parse(p.Issuer)
	if err != nil {
		return ""
	}
	path := strings.TrimRight(u.EscapedPath(), "/")
	return path[strings.LastIndex(path, "/")+1:]
}

func (p WAGProvider) OverlapsIssuer(other WAGProvider) bool {
	if p.Issuer != other.Issuer {
		return false
	}
	return p.IssuerPartition == nil || other.IssuerPartition == nil || p.IssuerPartition.Name != other.IssuerPartition.Name || p.IssuerPartition.Value == other.IssuerPartition.Value
}

func (m WAGClaimMatch) valid() bool {
	return strings.TrimSpace(m.Name) == m.Name && m.Name != "" && m.Name != "nickname" &&
		utf8.RuneCountInString(m.Name) <= 100 && strings.TrimSpace(m.Value) != "" && utf8.RuneCountInString(m.Value) <= 2048
}

func (p WAGPolicy) valid() bool {
	if !ValidWAGResource(p.Resource) || len(p.Scopes) == 0 || len(p.Scopes) > 32 || len(p.DefaultScopes) > 32 || len(p.Claims) > 8 {
		return false
	}
	seen := make(map[string]struct{}, len(p.Claims))
	for _, m := range p.Claims {
		_, duplicate := seen[m.Name]
		if !m.valid() || duplicate {
			return false
		}
		seen[m.Name] = struct{}{}
	}
	for _, scope := range p.Scopes {
		if !ValidWAGScope(scope) {
			return false
		}
	}
	return !slices.ContainsFunc(p.DefaultScopes, func(scope string) bool { return !slices.Contains(p.Scopes, scope) })
}

func ValidWAGResource(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && !u.ForceQuery && u.RawQuery == "" && u.Fragment == "" && !strings.Contains(raw, "#") && len(raw) <= 2048
}

// ValidWAGScope は RFC 6749 §3.3 の scope-token を検証する。
func ValidWAGScope(scope string) bool {
	if scope == "" || len(scope) > 255 {
		return false
	}
	return !strings.ContainsFunc(scope, func(c rune) bool { return c < '!' || c > '~' || c == '"' || c == '\\' })
}

type WAGSettings struct {
	Revision int64
	Enabled  bool
}

type VerifiedWAG struct {
	TenantID         string
	ProviderID       string
	ProviderRevision int64
	SettingsRevision int64
	ExternalSubject  string
	JTI              string
	ExpiresAt        time.Time
	Claims           map[string]string
	Policies         []WAGPolicy
}

func (g VerifiedWAG) SubjectID() string {
	return "wag:" + wagDigest(g.ProviderID, g.ExternalSubject)
}

func (g VerifiedWAG) ReplayKey() string {
	return wagDigest(g.ProviderID, g.JTI)
}

func wagDigest(providerID, value string) string {
	digest := sha256.Sum256([]byte(providerID + "\x00" + value))
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

type WAGCommitResult string

const (
	WAGCommitted    WAGCommitResult = "committed"
	WAGReplayed     WAGCommitResult = "replayed"
	WAGTrustChanged WAGCommitResult = "trust_changed"
)
