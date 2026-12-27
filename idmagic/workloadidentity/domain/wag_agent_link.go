package domain

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
)

var (
	ErrInvalidWAGAgentLink  = errors.New("wag: invalid agent link")
	ErrWAGAgentLinkConflict = errors.New("wag: agent link duplicates an existing link")
)

// 対応先を決められない理由。監査にだけ残し、応答では区別しない。
const (
	WAGAgentNotLinked     = "agent_not_linked"
	WAGAmbiguousAgentLink = "ambiguous_agent_link"
	WAGAgentLinkDisabled  = "agent_link_disabled"
)

const (
	maxWAGLinkClaims       = 8
	maxWAGLinkSubjectBytes = 1024
)

// WAGAgentLink は発行元の外部主体を Agent に対応付ける。Subject があれば一つの個体を指す個別、
// なければ Claims のすべてに一致する個体を指す条件であり、空の Claims は発行元の全体を指す。
type WAGAgentLink struct {
	ID         string
	TenantID   string
	ProviderID string
	// AgentID は、対応先の Agent を削除した後は空になる。
	AgentID   string
	Subject   string
	Claims    []WAGClaimMatch
	Enabled   bool
	CreatedAt time.Time
	UpdatedAt time.Time
}

// NewWAGAgentLink は、個別の値か条件のどちらか一方を対象にする有効な対応付けを作る。
func NewWAGAgentLink(subject *string, claims *[]WAGClaimMatch) (WAGAgentLink, error) {
	switch {
	case subject != nil && claims == nil:
		if *subject == "" || strings.TrimSpace(*subject) != *subject || len(*subject) > maxWAGLinkSubjectBytes {
			return WAGAgentLink{}, ErrInvalidWAGAgentLink
		}
		return WAGAgentLink{Subject: *subject, Enabled: true}, nil
	case subject == nil && claims != nil:
		sorted := slices.SortedFunc(slices.Values(*claims), func(a, b WAGClaimMatch) int { return cmp.Compare(a.Name, b.Name) })
		if len(sorted) > maxWAGLinkClaims {
			return WAGAgentLink{}, ErrInvalidWAGAgentLink
		}
		for i, match := range sorted {
			if !match.valid() || slices.Contains([]string{"iss", "aud", "jti", "scope"}, match.Name) || (i > 0 && sorted[i-1].Name == match.Name) {
				return WAGAgentLink{}, ErrInvalidWAGAgentLink
			}
		}
		if sorted == nil {
			sorted = []WAGClaimMatch{}
		}
		return WAGAgentLink{Claims: sorted, Enabled: true}, nil
	default:
		return WAGAgentLink{}, ErrInvalidWAGAgentLink
	}
}

// MatchKey は、発行元の中で同じ対象の対応付けを一つに限るためのダイジェストである。
func (l WAGAgentLink) MatchKey() string {
	target := "subject\x00" + l.Subject
	if l.Subject == "" {
		encoded, _ := json.Marshal(l.Claims) //nolint:errchkjson // 文字列だけの値なので失敗しない。
		target = "claims\x00" + string(encoded)
	}
	digest := sha256.Sum256([]byte(target))
	return base64.RawURLEncoding.EncodeToString(digest[:])
}

func (l WAGAgentLink) matchesClaims(claims map[string]string) bool {
	return !slices.ContainsFunc(l.Claims, func(m WAGClaimMatch) bool { return claims[m.Name] != m.Value })
}

// SelectWAGAgentLink は、検証済みの外部主体の対応付けを一つに決める (REQ-WORKLOADIDENTITY-029)。
// 決められなければ空の対応付けと理由を返す。
func SelectWAGAgentLink(links []WAGAgentLink, subject string, claims map[string]string) (WAGAgentLink, string) {
	var matched []WAGAgentLink
	for _, link := range links {
		switch {
		case link.Subject == subject:
			// 無効な個別の対応付けから条件へ移ると、止めた個体が別の Agent として動き続ける。
			if !link.Enabled {
				return WAGAgentLink{}, WAGAgentLinkDisabled
			}
			return link, ""
		case link.Subject == "" && link.Enabled && link.matchesClaims(claims):
			matched = append(matched, link)
		}
	}
	switch len(matched) {
	case 0:
		return WAGAgentLink{}, WAGAgentNotLinked
	case 1:
		return matched[0], ""
	default:
		return WAGAgentLink{}, WAGAmbiguousAgentLink
	}
}
