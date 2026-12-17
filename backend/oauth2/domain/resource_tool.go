package domain

import (
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/ambi/idmagic/backend/shared/spec"
)

// ResourceAccessTool は接続定義が承認したツールと業務操作の対応である。
// テナントのモデルの型を宣言したツールでは、ResourceIDArgument の対象で対象別の判定も必要になる。
type ResourceAccessTool struct {
	Impact             *PermissionImpact `json:"impact,omitempty"`
	ID                 string            `json:"id,omitempty"`
	Name               string            `json:"name"`
	DisplayName        string            `json:"display_name"`
	ResourceIDArgument string            `json:"resource_id_argument,omitempty"`
}

// StageRelation は、このツールを含む最も狭い割当の段階の関係を返す (REQ-OAUTH2-083)。
// 変更度を登録していないツールは、管理者が確かめていない変更を許さないよう、最も広い段階にだけ含む。
func (t ResourceAccessTool) StageRelation() string {
	if t.Impact == nil {
		return spec.RelationMcpUseAll
	}
	switch t.Impact.Changes {
	case "none":
		return spec.RelationMcpUseRead
	case "reversible":
		return spec.RelationMcpUseReversible
	default:
		return spec.RelationMcpUseAll
	}
}

func (r ResourceAccessRule) validateTool() error {
	tool := r.Tool
	if err := tool.Impact.Validate(); err != nil {
		return err
	}
	if tool.ID == "" || tool.Name == "" || utf8.RuneCountInString(tool.Name) > 128 || strings.ContainsAny(tool.Name, ":#") || strings.TrimSpace(tool.DisplayName) == "" || utf8.RuneCountInString(tool.DisplayName) > 256 || utf8.RuneCountInString(tool.ResourceIDArgument) > 128 {
		return errors.New("invalid tool name, display name or target argument")
	}
	if r.ResourceType == spec.ResourceTypeMcpOperation {
		// 組み込みの型のツールは、接続先の割当の段階だけで判定し、対象を読まない (REQ-OAUTH2-083)。
		if r.Relation != spec.RelationMcpInvoke {
			return errors.New("built-in tool operations must use invoke")
		}
	} else if tool.ResourceIDArgument == "" {
		return errors.New("resource-specific tools require a target argument")
	}
	return nil
}

// OperationID は、承認の明細、上限、記録でツールの操作を表す接続先に束縛した識別子である。
// 割当の対象ではない。割当は接続先の登録 ID に段階の関係で付ける。
func (m McpResourceServer) OperationID(rule ResourceAccessRule) string {
	return m.ID + "/" + rule.Tool.ID
}

func (m McpResourceServer) ToolRuleFor(name string) (ResourceAccessRule, bool) {
	for _, r := range m.AccessRules {
		if r.Tool != nil && r.Tool.Name == name {
			return r, true
		}
	}
	return ResourceAccessRule{}, false
}

func (m McpResourceServer) HasOnlyToolRules() bool {
	if len(m.AccessRules) == 0 {
		return false
	}
	for _, r := range m.AccessRules {
		if r.Tool == nil {
			return false
		}
	}
	return true
}
