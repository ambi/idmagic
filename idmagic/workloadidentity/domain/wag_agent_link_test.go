package domain

import (
	"errors"
	"strings"
	"testing"
)

//spec:covers REQ-WORKLOADIDENTITY-029: 個別を条件より優先し、使えない個別から条件へ移らず、条件の重なりと一致なしを拒否する
func TestSelectWAGAgentLink(t *testing.T) {
	individual := WAGAgentLink{ID: "individual", AgentID: "a", Subject: "worker-1", Enabled: true}
	other := WAGAgentLink{ID: "other", AgentID: "z", Subject: "worker-2", Enabled: true}
	support := WAGAgentLink{ID: "support", AgentID: "b", Claims: []WAGClaimMatch{{Name: "workspace", Value: "support"}, {Name: "env", Value: "prod"}}, Enabled: true}
	everyone := WAGAgentLink{ID: "everyone", AgentID: "c", Claims: []WAGClaimMatch{}, Enabled: true}
	disabled := func(l WAGAgentLink) WAGAgentLink { l.Enabled = false; return l }
	claims := map[string]string{"workspace": "support", "env": "prod"}
	for name, tc := range map[string]struct {
		links  []WAGAgentLink
		want   string
		reason string
	}{
		"individual wins over a condition":            {[]WAGAgentLink{support, individual}, "individual", ""},
		"individual wins over overlapping conditions": {[]WAGAgentLink{support, everyone, individual}, "individual", ""},
		"a disabled individual blocks a condition":    {[]WAGAgentLink{support, disabled(individual)}, "", WAGAgentLinkDisabled},
		"one condition":                         {[]WAGAgentLink{other, support}, "support", ""},
		"a disabled condition does not overlap": {[]WAGAgentLink{support, disabled(everyone)}, "support", ""},
		"overlapping conditions":                {[]WAGAgentLink{support, everyone}, "", WAGAmbiguousAgentLink},
		"nothing matches":                       {[]WAGAgentLink{other, disabled(everyone)}, "", WAGAgentNotLinked},
	} {
		link, reason := SelectWAGAgentLink(tc.links, "worker-1", claims)
		if link.ID != tc.want || reason != tc.reason {
			t.Errorf("%s: link=%q reason=%q, want %q %q", name, link.ID, reason, tc.want, tc.reason)
		}
	}
	partial := map[string]string{"workspace": "support"}
	if link, reason := SelectWAGAgentLink([]WAGAgentLink{support}, "worker-1", partial); link.ID != "" || reason != WAGAgentNotLinked {
		t.Errorf("a partially satisfied condition: link=%q reason=%q", link.ID, reason)
	}
}

//spec:covers REQ-WORKLOADIDENTITY-028: 個別と条件の一方だけを受け入れ、使えないクレームと値を拒否し、条件の重複は順序によらず判定する
func TestNewWAGAgentLinkTarget(t *testing.T) {
	claim := func(name, value string) WAGClaimMatch { return WAGClaimMatch{Name: name, Value: value} }
	subject := func(value string) *string { return &value }
	conditions := func(matches ...WAGClaimMatch) *[]WAGClaimMatch { return &matches }
	tooMany := make([]WAGClaimMatch, 9)
	for i := range tooMany {
		tooMany[i] = claim(strings.Repeat("c", i+1), "v")
	}
	for name, tc := range map[string]struct {
		subject *string
		claims  *[]WAGClaimMatch
	}{
		"neither":          {nil, nil},
		"both":             {subject("worker"), conditions(claim("team", "a"))},
		"empty subject":    {subject(""), nil},
		"padded subject":   {subject(" worker"), nil},
		"long subject":     {subject(strings.Repeat("a", 1025)), nil},
		"empty name":       {nil, conditions(claim("", "a"))},
		"empty value":      {nil, conditions(claim("team", " "))},
		"duplicated name":  {nil, conditions(claim("team", "a"), claim("team", "b"))},
		"too many":         {nil, &tooMany},
		"nickname":         {nil, conditions(claim("nickname", "a"))},
		"issuer":           {nil, conditions(claim("iss", "a"))},
		"audience":         {nil, conditions(claim("aud", "a"))},
		"assertion id":     {nil, conditions(claim("jti", "a"))},
		"assertion scopes": {nil, conditions(claim("scope", "a"))},
	} {
		if _, err := NewWAGAgentLink(tc.subject, tc.claims); !errors.Is(err, ErrInvalidWAGAgentLink) {
			t.Errorf("%s: err=%v", name, err)
		}
	}
	build := func(s *string, c *[]WAGClaimMatch) WAGAgentLink {
		link, err := NewWAGAgentLink(s, c)
		if err != nil {
			t.Fatal(err)
		}
		return link
	}
	ordered := build(nil, conditions(claim("env", "prod"), claim("team", "a")))
	reversed := build(nil, conditions(claim("team", "a"), claim("env", "prod")))
	if ordered.MatchKey() != reversed.MatchKey() {
		t.Error("the same condition in another order has another key")
	}
	keys := map[string]string{}
	for name, link := range map[string]WAGAgentLink{
		"ordered": ordered, "everyone": build(nil, conditions()), "worker": build(subject("worker"), nil), "literal": build(subject("[]"), nil),
	} {
		if clash, found := keys[link.MatchKey()]; found {
			t.Errorf("%s and %s share a key", name, clash)
		}
		keys[link.MatchKey()] = name
	}
}

//spec:covers REQ-WORKLOADIDENTITY-020: 識別クレームのデフォルトをプロファイルで決め、発行元の区別と検証に使うクレームを拒否する
func TestWAGProviderIdentityClaim(t *testing.T) {
	generic := WAGProvider{Name: "p", Issuer: "https://issuer.example", Profile: WAGProfileGeneric}
	claude := WAGProvider{Name: "p", Issuer: "https://issuer.example/issuers/iss_1", Profile: WAGProfileClaudeManagedAgents}
	if got := generic.WithDefaultIdentityClaim(); got.IdentityClaim != "sub" || got.Validate() != nil {
		t.Errorf("generic default = %q, %v", got.IdentityClaim, got.Validate())
	}
	if got := claude.WithDefaultIdentityClaim(); got.IdentityClaim != "agent_id" || got.Validate() != nil {
		t.Errorf("Claude default = %q, %v", got.IdentityClaim, got.Validate())
	}
	claude.IdentityClaim = "sub"
	if err := claude.Validate(); !errors.Is(err, ErrInvalidWAGProvider) {
		t.Errorf("Claude with sub: %v", err)
	}
	generic.IssuerPartition = &WAGClaimMatch{Name: "tenant", Value: "one"}
	for _, name := range []string{"", " sub", "iss", "aud", "jti", "scope", "aud_tenant", "nickname", "tenant", strings.Repeat("a", 101)} {
		generic.IdentityClaim = name
		if err := generic.Validate(); !errors.Is(err, ErrInvalidWAGProvider) {
			t.Errorf("identity claim %q: %v", name, err)
		}
	}
	generic.IdentityClaim = "agent_id"
	if err := generic.Validate(); err != nil {
		t.Errorf("agent_id: %v", err)
	}
}
