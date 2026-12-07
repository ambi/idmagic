package domain

import "github.com/ambi/idmagic/backend/shared/spec"

// GroupMemberSubjectSet は組み込みの操作割当で Group の成員を表す主体の形である。
// 成員は関係タプルではなく IdManagement の現在の所属で解決する。
const GroupMemberSubjectSet = "group#member"

// McpOperationModel は通常の利用割当の固定スキーマである。
// 利用者のモデルの公開状態に依存させず、実際の付与は既存ストアから毎回読む。
func McpOperationModel(tenantID string) *AuthorizationModel {
	assignable := []string{"user", "agent", GroupMemberSubjectSet}
	return &AuthorizationModel{ID: spec.ResourceTypeMcpOperation, TenantID: tenantID, Version: 1, ResourceTypes: []ResourceTypeDefinition{
		{Name: "user"},
		{Name: "agent"},
		// group#member は宣言のために置く。判定では関係タプルを読まず、所属の解決で答える。
		{Name: "group", Relations: []RelationDefinition{
			{Name: "member", Rewrites: []RelationRewrite{{Kind: RewriteDirect, DirectSubjectTypes: []string{"user"}}}},
		}},
		// invoke は操作の割当と、対象を付けた ID への範囲を、invoke_any_target は全対象への範囲を表す。
		{Name: spec.ResourceTypeMcpOperation, Relations: []RelationDefinition{
			{Name: spec.RelationMcpInvoke, Rewrites: []RelationRewrite{{Kind: RewriteDirect, DirectSubjectTypes: assignable}}},
			{Name: spec.RelationMcpInvokeAnyTarget, Rewrites: []RelationRewrite{{Kind: RewriteDirect, DirectSubjectTypes: assignable}}},
		}},
	}}
}
