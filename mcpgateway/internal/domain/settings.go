package domain

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp"
	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp/rules"
)

const (
	// MaxPublicPaths は一つのテナントの上流の上限と、集約の上限である。
	MaxPublicPaths = 50
	// MaxAggregatedUpstreams と MaxAggregatedTools は一つの集約の上限である (REQ-MCPGATEWAY-034)。
	MaxAggregatedUpstreams = 20
	MaxAggregatedTools     = 200
)

// ErrSettingsConflict は、読んだ後にほかの管理者が設定を保存したことを表す (REQ-MCPGATEWAY-030)。
var ErrSettingsConflict = errors.New("settings were changed by another administrator")

var publicNamePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// ValidPublicName は、公開 URL に現れるテナントの名前と公開パスの形を確かめる。
func ValidPublicName(name string) bool { return publicNamePattern.MatchString(name) }

// Settings は一つのテナントの上流、規則、集約の文書である (REQ-MCPGATEWAY-030)。
type Settings struct {
	Upstreams    []UpstreamSettings    `json:"upstreams"`
	Aggregations []AggregationSettings `json:"aggregations"`
}

// UpstreamSettings は一つの上流と、その規則である。
type UpstreamSettings struct {
	Path     string `json:"path"`
	Upstream string `json:"upstream"`
	Audience string `json:"audience,omitempty"`
	// Scopes は接続先のスコープで、省略を空の一覧と区別して拒否するためポインターで持つ。
	Scopes             *[]string                 `json:"scopes"`
	Tools              map[string]rules.ToolRule `json:"tools,omitempty"`
	ConnectorID        string                    `json:"connector_id,omitempty"`
	DownstreamResource string                    `json:"downstream_resource,omitempty"`
	REST               *mcp.RESTConfig           `json:"rest,omitempty"`
}

// AggregationSettings は一つの公開 URL へ束ねる上流の一覧である (REQ-MCPGATEWAY-034)。
type AggregationSettings struct {
	Path     string           `json:"path"`
	Audience string           `json:"audience,omitempty"`
	Members  []MemberSettings `json:"members"`
}

// MemberSettings は集約に載せる上流である。Tools を省くと、すべてのツールを載せる。
type MemberSettings struct {
	UpstreamPath string    `json:"upstream_path"`
	Tools        *[]string `json:"tools,omitempty"`
}

// Validate は公開パスと集約の構成を確かめる。上流と規則の中身は、設定ファイルと同じ検証に任せる。
func (s Settings) Validate() error {
	if len(s.Upstreams) > MaxPublicPaths || len(s.Aggregations) > MaxPublicPaths {
		return fmt.Errorf("upstreams and aggregations must each have at most %d entries", MaxPublicPaths)
	}
	seen := map[string]bool{}
	claim := func(name, path string) error {
		if !ValidPublicName(path) {
			return fmt.Errorf("%s must be 1 to 63 lowercase letters, digits or hyphens, and start and end with a letter or digit", name)
		}
		if seen[path] {
			return fmt.Errorf("%s %q is already used", name, path)
		}
		seen[path] = true
		return nil
	}
	upstreams := map[string]UpstreamSettings{}
	for i, upstream := range s.Upstreams {
		if err := claim(fmt.Sprintf("upstreams[%d].path", i), upstream.Path); err != nil {
			return err
		}
		upstreams[upstream.Path] = upstream
	}
	for i, aggregation := range s.Aggregations {
		name := fmt.Sprintf("aggregations[%d]", i)
		if err := claim(name+".path", aggregation.Path); err != nil {
			return err
		}
		if len(aggregation.Members) == 0 || len(aggregation.Members) > MaxAggregatedUpstreams {
			return fmt.Errorf("%s.members must have 1 to %d entries", name, MaxAggregatedUpstreams)
		}
		included := map[string]bool{}
		for j, member := range aggregation.Members {
			at := fmt.Sprintf("%s.members[%d]", name, j)
			upstream, ok := upstreams[member.UpstreamPath]
			switch {
			case !ok:
				return fmt.Errorf("%s.upstream_path does not name an upstream", at)
			case included[member.UpstreamPath]:
				return fmt.Errorf("%s.upstream_path is listed twice", at)
			case upstream.DownstreamResource != "":
				return fmt.Errorf("%s: upstream %q exchanges tokens downstream and cannot be aggregated", at, member.UpstreamPath)
			case upstream.requiresApproval():
				return fmt.Errorf("%s: upstream %q has rules that require human approval and cannot be aggregated", at, member.UpstreamPath)
			}
			included[member.UpstreamPath] = true
			if err := member.validateTools(at); err != nil {
				return err
			}
		}
	}
	return nil
}

func (u UpstreamSettings) requiresApproval() bool {
	for _, rule := range u.Tools {
		if rule.RequireApproval || rule.RequireApprovalWhen != "" {
			return true
		}
	}
	return false
}

func (m MemberSettings) validateTools(at string) error {
	if m.Tools == nil {
		return nil
	}
	tools := *m.Tools
	if len(tools) == 0 || len(tools) > MaxAggregatedTools {
		return fmt.Errorf("%s.tools must have 1 to %d entries; omit it to include every tool", at, MaxAggregatedTools)
	}
	for i, tool := range tools {
		if tool == "" || utf8.RuneCountInString(tool) > rules.MaxToolNameChars || slices.Contains(tools[:i], tool) {
			return fmt.Errorf("%s.tools[%d] must be a unique tool name of at most %d characters", at, i, rules.MaxToolNameChars)
		}
	}
	return nil
}

// ConnectorPaths はコネクタを使う上流の公開パスを返す (REQ-MCPGATEWAY-035)。
func (s Settings) ConnectorPaths(connectorID string) []string {
	paths := []string{}
	for _, upstream := range s.Upstreams {
		if upstream.ConnectorID == connectorID {
			paths = append(paths, upstream.Path)
		}
	}
	return paths
}

// InvalidSettingsError は、設定が検証を通らない理由である。理由は管理者に示してよい。
type InvalidSettingsError struct{ Reason error }

func (e InvalidSettingsError) Error() string { return e.Reason.Error() }

func (e InvalidSettingsError) Unwrap() error { return e.Reason }
