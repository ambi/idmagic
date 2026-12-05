package templates

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"sort"
	"strings"

	claimdomain "github.com/ambi/idmagic/backend/claimmapping/domain"
)

// maxURLInputBytes は https_url の入力の上限で、entityID と ACS URL の長さの上限と同じである。
const maxURLInputBytes = 2048

var (
	// ErrNotTemplate は、汎用の作成へ展開できない項目（専用の登録を持つ項目）を指定したことを表す。
	ErrNotTemplate = errors.New("the catalog item has a dedicated registration")
	// ErrInvalidInput は、入力の欠落、宣言しない入力、形式に合わない入力を表す。
	ErrInvalidInput = errors.New("invalid template input")

	dnsLabelPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)
)

// SAMLSettings は、テンプレートと入力から組み立てた SAML の SP の作成の値である。
// URL、NameID と署名の検証は Saml が行う。
type SAMLSettings struct {
	EntityID     string
	ACSURL       string
	LaunchURL    string
	NameIDFormat string
	NameIDSource string
	SignResponse bool
	Rules        []claimdomain.ClaimMappingRule
}

// Expand は入力の形式を検査し、雛形の {key} に入力を埋め込んだ SAML の設定を返す。
// 拒否は ErrNotTemplate か ErrInvalidInput を包む。
func (item Item) Expand(inputs map[string]string) (SAMLSettings, error) {
	if item.Kind != KindTemplate || item.SAML == nil {
		return SAMLSettings{}, ErrNotTemplate
	}
	declared := map[string]Input{}
	for _, input := range item.Inputs {
		declared[input.Key] = input
	}
	var undeclared []string
	for key := range inputs {
		if _, ok := declared[key]; !ok {
			undeclared = append(undeclared, key)
		}
	}
	if len(undeclared) > 0 {
		sort.Strings(undeclared)
		return SAMLSettings{}, fmt.Errorf("%w: the template does not declare %s", ErrInvalidInput, strings.Join(undeclared, ", "))
	}
	replacements := make([]string, 0, 2*len(item.Inputs))
	for _, input := range item.Inputs {
		value, err := normalizeInput(input, inputs[input.Key])
		if err != nil {
			return SAMLSettings{}, fmt.Errorf("%w: %s: %w", ErrInvalidInput, input.Key, err)
		}
		replacements = append(replacements, "{"+input.Key+"}", value)
	}
	fill := strings.NewReplacer(replacements...).Replace
	saml := item.SAML
	settings := SAMLSettings{
		EntityID: fill(saml.EntityID), ACSURL: fill(saml.ACSURL), LaunchURL: fill(saml.LaunchURL),
		NameIDFormat: saml.NameIDFormat, NameIDSource: saml.NameIDSource, SignResponse: saml.SignResponse,
		Rules: slices.Clone(saml.Rules),
	}
	// Saml は ACS URL の形を検査しないので、組み立てた URL が https の絶対 URL であることをここで確かめる。
	for _, built := range []string{settings.ACSURL, settings.LaunchURL} {
		if built == "" {
			continue
		}
		if u, err := url.Parse(built); err != nil || u.Scheme != "https" || u.Host == "" {
			return SAMLSettings{}, fmt.Errorf("%w: the built URL %q is not an absolute https URL", ErrInvalidInput, built)
		}
	}
	return settings, nil
}

// normalizeInput は前後の空白を除き、入力の形式に合うかを検査する。
func normalizeInput(input Input, raw string) (string, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return "", errors.New("the value is required")
	}
	switch input.Format {
	case FormatDNSLabel:
		if !dnsLabelPattern.MatchString(value) {
			return "", errors.New("use 1 to 63 letters, digits and hyphens that start and end with a letter or digit")
		}
	case FormatHTTPSURL:
		if len(value) > maxURLInputBytes {
			return "", fmt.Errorf("the URL exceeds %d bytes", maxURLInputBytes)
		}
		u, err := url.Parse(value)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.Fragment != "" || strings.Contains(value, "#") {
			return "", errors.New("use an absolute https URL with a host and without user information or a fragment")
		}
	default:
		return "", fmt.Errorf("unknown input format %q", input.Format)
	}
	return value, nil
}
