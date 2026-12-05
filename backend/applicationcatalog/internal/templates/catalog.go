// Package templates は、同梱の統合テンプレートのカタログを読み込み、テンプレートと管理者の入力から
// SAML の SP の作成に渡す値を組み立てる（REQ-APPLICATION-020、REQ-APPLICATION-021）。
// 項目はテナントによらない静的なデータで、一項目を data/ の一つの JSON ファイルに置く。
package templates

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	claimdomain "github.com/ambi/idmagic/backend/claimmapping/domain"
)

// Kind はカタログの項目の種類である。
type Kind string

const (
	// KindTemplate は、汎用の作成と同じ組み立てへ展開するテンプレートである。
	KindTemplate Kind = "template"
	// KindDedicatedRegistration は、作成に専用の操作と画面を持つ連携（Microsoft Entra ID）である。
	KindDedicatedRegistration Kind = "dedicated_registration"
)

// InputFormat はテンプレートの入力の形式である。
type InputFormat string

const (
	// FormatDNSLabel は、URL のホストかパスの一部に埋め込む名前である。
	FormatDNSLabel InputFormat = "dns_label"
	// FormatHTTPSURL は、連携先の画面から写す URL である。
	FormatHTTPSURL InputFormat = "https_url"
)

// Text は UI の対応言語ごとの文言である。
type Text struct {
	Ja string `json:"ja"`
	En string `json:"en"`
}

// Input はテンプレートが管理者に求める一つの入力である。すべて必須である。
type Input struct {
	Key     string      `json:"key"`
	Label   Text        `json:"label"`
	Help    Text        `json:"help"`
	Format  InputFormat `json:"format"`
	Example string      `json:"example"`
}

// SAMLTemplate はテンプレートが作る SAML の SP の設定である。URL は {key} で入力を埋め込む雛形である。
type SAMLTemplate struct {
	EntityID     string                         `json:"entity_id"`
	ACSURL       string                         `json:"acs_url"`
	LaunchURL    string                         `json:"launch_url,omitempty"`
	NameIDFormat string                         `json:"name_id_format"`
	NameIDSource string                         `json:"name_id_source"`
	SignResponse bool                           `json:"sign_response"`
	Rules        []claimdomain.ClaimMappingRule `json:"rules"`
}

// Item はカタログの一つの項目である。Kind が KindTemplate のときだけ Protocol、Inputs、SAML を持つ。
type Item struct {
	ID           string        `json:"id"`
	Kind         Kind          `json:"kind"`
	Name         string        `json:"name"`
	Publisher    string        `json:"publisher"`
	Description  Text          `json:"description"`
	Protocol     string        `json:"protocol,omitempty"`
	Inputs       []Input       `json:"inputs"`
	SAML         *SAMLTemplate `json:"saml,omitempty"`
	VerifiedAt   string        `json:"verified_at"`
	Verification string        `json:"verification"`
	Sources      []string      `json:"sources"`
}

// Catalog は形を検査済みの項目を名前の順に持つ。
type Catalog struct {
	items []Item
}

//go:embed data/*.json
var dataFS embed.FS

// bundled は同梱のカタログである。形が壊れていれば起動を止める。
var bundled = mustLoad()

func mustLoad() Catalog {
	sub, err := fs.Sub(dataFS, "data")
	if err != nil {
		panic(err)
	}
	catalog, err := Load(sub)
	if err != nil {
		panic(fmt.Sprintf("application templates: %v", err))
	}
	return catalog
}

// Bundled は同梱のカタログを返す。
func Bundled() Catalog { return bundled }

// Load は fsys の直下の *.json を一項目ずつ読み、形を検査して名前の順に並べる。
func Load(fsys fs.FS) (Catalog, error) {
	names, err := fs.Glob(fsys, "*.json")
	if err != nil {
		return Catalog{}, err
	}
	items := make([]Item, 0, len(names))
	seen := map[string]bool{}
	for _, name := range names {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			return Catalog{}, err
		}
		item, err := decodeItem(raw)
		if err != nil {
			return Catalog{}, fmt.Errorf("%s: %w", name, err)
		}
		if strings.TrimSuffix(path.Base(name), ".json") != item.ID {
			return Catalog{}, fmt.Errorf("%s: the file name must be the item id %q", name, item.ID)
		}
		if seen[item.ID] {
			return Catalog{}, fmt.Errorf("%s: duplicate id %q", name, item.ID)
		}
		seen[item.ID] = true
		items = append(items, item)
	}
	slices.SortFunc(items, func(a, b Item) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
	return Catalog{items: items}, nil
}

// Items は全項目を名前の順に返す。
func (c Catalog) Items() []Item { return slices.Clone(c.items) }

// Find は ID の項目を返す。
func (c Catalog) Find(id string) (Item, bool) {
	for _, item := range c.items {
		if item.ID == id {
			return item, true
		}
	}
	return Item{}, false
}

func decodeItem(raw []byte) (Item, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var item Item
	if err := decoder.Decode(&item); err != nil {
		return Item{}, err
	}
	if err := item.validate(); err != nil {
		return Item{}, err
	}
	return item, nil
}

var (
	idPattern          = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	inputKeyPattern    = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	placeholderPattern = regexp.MustCompile(`\{([^{}]*)\}`)
)

func (item Item) validate() error {
	var problems []error
	add := func(format string, args ...any) { problems = append(problems, fmt.Errorf(format, args...)) }
	if !idPattern.MatchString(item.ID) {
		add("id %q must be lowercase letters, digits and single hyphens", item.ID)
	}
	if strings.TrimSpace(item.Name) == "" || strings.TrimSpace(item.Publisher) == "" {
		add("name and publisher are required")
	}
	if !item.Description.complete() {
		add("description needs ja and en")
	}
	if _, err := time.Parse(time.DateOnly, item.VerifiedAt); err != nil {
		add("verified_at %q must be YYYY-MM-DD", item.VerifiedAt)
	}
	if item.Verification != "documentation" && item.Verification != "live" {
		add("verification %q must be documentation or live", item.Verification)
	}
	if len(item.Sources) == 0 {
		add("sources are required")
	}
	for _, source := range item.Sources {
		if u, err := url.Parse(source); err != nil || u.Scheme != "https" || u.Host == "" {
			add("source %q must be an https URL", source)
		}
	}
	switch item.Kind {
	case KindTemplate:
		problems = append(problems, item.validateTemplate()...)
	case KindDedicatedRegistration:
		if item.Protocol != "" || len(item.Inputs) > 0 || item.SAML != nil {
			add("a dedicated registration has no protocol, inputs or saml")
		}
	default:
		add("kind %q is unknown", item.Kind)
	}
	return errors.Join(problems...)
}

func (item Item) validateTemplate() []error {
	var problems []error
	add := func(format string, args ...any) { problems = append(problems, fmt.Errorf(format, args...)) }
	if item.Protocol != "saml" || item.SAML == nil {
		add("a template needs protocol saml and saml settings")
		return problems
	}
	declared := map[string]bool{}
	for _, input := range item.Inputs {
		if !inputKeyPattern.MatchString(input.Key) || declared[input.Key] {
			add("input key %q must be unique snake case", input.Key)
		}
		declared[input.Key] = true
		if !input.Label.complete() || !input.Help.complete() {
			add("input %q needs ja and en label and help", input.Key)
		}
		if input.Format != FormatDNSLabel && input.Format != FormatHTTPSURL {
			add("input %q has unknown format %q", input.Key, input.Format)
		}
		if _, err := normalizeInput(input, input.Example); err != nil {
			add("input %q example: %v", input.Key, err)
		}
	}
	used := map[string]bool{}
	for _, pattern := range []string{item.SAML.EntityID, item.SAML.ACSURL, item.SAML.LaunchURL} {
		for _, match := range placeholderPattern.FindAllStringSubmatch(pattern, -1) {
			if !declared[match[1]] {
				add("placeholder {%s} is not a declared input", match[1])
			}
			used[match[1]] = true
		}
	}
	for key := range declared {
		if !used[key] {
			add("input %q is not used by any placeholder", key)
		}
	}
	if item.SAML.EntityID == "" || item.SAML.ACSURL == "" || item.SAML.NameIDFormat == "" || item.SAML.NameIDSource == "" {
		add("saml needs entity_id, acs_url, name_id_format and name_id_source")
	}
	return problems
}

func (t Text) complete() bool {
	return strings.TrimSpace(t.Ja) != "" && strings.TrimSpace(t.En) != ""
}
