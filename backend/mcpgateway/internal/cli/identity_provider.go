package cli

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/ambi/idmagic/backend/mcpgateway/internal/verification_http"
	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

// fileIdentityProvider は IdMagic 以外の IdP とつなぐ設定である (REQ-MCPGATEWAY-025)。
type fileIdentityProvider struct {
	Issuer  string `yaml:"issuer"`
	CAFile  string `yaml:"ca_file"`
	Timeout string `yaml:"timeout"`
	// 一覧は、省略をデフォルト値に、空の一覧を誤りにするためポインターで持つ。
	TokenTypes        *[]string `yaml:"token_types"`
	SigningAlgorithms *[]string `yaml:"signing_algorithms"`
	ScopeClaim        string    `yaml:"scope_claim"`
	// SubjectClaim は接続の本人を表すクレームで、管理の構成だけが使う (REQ-MCPGATEWAY-036)。
	SubjectClaim string `yaml:"subject_claim"`
}

// conditions は設定をトークンの条件へ変換する。宛先は上流ごとに決まるので持たない。
func (p fileIdentityProvider) conditions() (verification_http.TokenConditions, error) {
	var out verification_http.TokenConditions
	var err error
	if _, err = absoluteURL("identity_provider.issuer", p.Issuer, "https"); err != nil {
		return out, err
	}
	if out.TokenTypes, err = chosen("identity_provider.token_types", p.TokenTypes, verification_http.TokenTypeAccessToken,
		verification_http.TokenTypeJWT, verification_http.TokenTypeNone); err != nil {
		return out, err
	}
	if out.Algorithms, err = chosen("identity_provider.signing_algorithms", p.SigningAlgorithms, "RS256", "PS256", "ES256"); err != nil {
		return out, err
	}
	switch p.ScopeClaim {
	case "", "scope":
		out.ScopeClaim = "scope"
	case "scp":
		out.ScopeClaim = "scp"
	default:
		return out, errors.New("identity_provider.scope_claim must be scope or scp")
	}
	out.SubjectClaim = p.SubjectClaim
	return out, nil
}

// chosen は一覧が選択肢だけを持つことを確かめる。省略なら fallback だけにする。
func chosen(name string, values *[]string, fallback string, others ...string) ([]string, error) {
	if values == nil {
		return []string{fallback}, nil
	}
	allowed := append([]string{fallback}, others...)
	if len(*values) == 0 || slices.ContainsFunc(*values, func(value string) bool { return !slices.Contains(allowed, value) }) {
		return nil, fmt.Errorf("%s must list one or more of %s", name, strings.Join(allowed, ", "))
	}
	return *values, nil
}

// rejectIdMagicSettings は、IdMagic の拡張を要する設定を、無視せずに拒否する (REQ-MCPGATEWAY-026)。
func rejectIdMagicSettings(file fileConfig) error {
	if file.UpstreamOAuth != nil {
		return errors.New("upstream_oauth needs idmagic")
	}
	for i, upstream := range file.Upstreams {
		setting := ""
		switch {
		case upstream.Downstream.Resource != "" || upstream.Downstream.DPoPKeyFile != "":
			setting = "downstream"
		case upstream.ConnectorID != "":
			setting = "connector_id"
		case upstream.REST != nil:
			setting = "rest"
		}
		if setting != "" {
			return fmt.Errorf("upstreams[%d].%s needs idmagic", i, setting)
		}
		if err := rejectIdMagicRules(i, upstream.Rules.Tools); err != nil {
			return err
		}
	}
	return nil
}

// rejectIdMagicRules は、承認と Agent の識別を要する規則を拒否する。
func rejectIdMagicRules(index int, tools map[string]rules.ToolRule) error {
	for tool, rule := range tools {
		if rule.RequireApproval || rule.RequireApprovalWhen != "" {
			return fmt.Errorf("upstreams[%d].rules.tools.%s requires human approval, which needs idmagic", index, tool)
		}
		if slices.ContainsFunc(rule.Limits, func(limit rules.Limit) bool { return slices.Contains(limit.By, rules.LimitByAgent) }) {
			return fmt.Errorf("upstreams[%d].rules.tools.%s limits by agent, which needs idmagic", index, tool)
		}
	}
	return nil
}

// assignAudiences は上流ごとに求める宛先を決める。二つの上流が同じ宛先を持つと、一方のトークンがもう一方でも通る。
// IdMagic の宛先は公開 URL に固定なので、別に指定した宛先を拒否する。
func (i Identity) assignAudiences(files []fileUpstream, upstreams []UpstreamConfig) error {
	if i.Conditions == nil {
		if slices.ContainsFunc(files, func(upstream fileUpstream) bool { return upstream.Audience != "" }) {
			return errors.New("upstreams: audience requires identity_provider")
		}
		return nil
	}
	seen := map[string]int{}
	for index := range upstreams {
		own := *i.Conditions
		if own.Audience = files[index].Audience; own.Audience == "" {
			own.Audience = upstreams[index].Resource.String()
		}
		if other, duplicate := seen[own.Audience]; duplicate {
			return fmt.Errorf("%s and %s must not share an audience", upstreams[other].Resource, upstreams[index].Resource)
		}
		seen[own.Audience] = index
		upstreams[index].TokenConditions = &own
	}
	return nil
}
