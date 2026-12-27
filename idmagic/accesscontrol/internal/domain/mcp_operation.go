package domain

import "github.com/ambi/idmagic/idmagic/shared/spec"

// GroupMemberSubjectSet は組み込みの割当で Group の成員を表す主体の形である。
// 成員は関係タプルではなく IdManagement の現在の所属で解決する。
const GroupMemberSubjectSet = "group#member"

// McpOperationModel は接続先の割当の固定スキーマである (REQ-AUTHORIZATION-016)。
// 利用者のモデルの公開状態に依存させず、実際の付与は既存ストアから毎回読む。
func McpOperationModel(tenantID string) *AuthorizationModel {
	assignable := []string{"user", "agent", GroupMemberSubjectSet}
	return &AuthorizationModel{ID: spec.ResourceTypeMcpOperation, TenantID: tenantID, Version: 2, ResourceTypes: []ResourceTypeDefinition{
		{Name: "user"},
		{Name: "agent"},
		// group#member は宣言のために置く。判定では関係タプルを読まず、所属の解決で答える。
		// 利用者は人の Group に、Agent はエージェントの Group にだけ属する。
		{Name: "group", Relations: []RelationDefinition{
			{Name: "member", Rewrites: []RelationRewrite{{Kind: RewriteDirect, DirectSubjectTypes: []string{"user", "agent"}}}},
		}},
		{Name: spec.ResourceTypeMcpOperation, Relations: []RelationDefinition{
			{Name: spec.RelationMcpUse, Rewrites: []RelationRewrite{{Kind: RewriteDirect, DirectSubjectTypes: assignable}}},
		}},
	}}
}
