package domain

import "github.com/ambi/idmagic/backend/shared/spec"

// GroupMemberSubjectSet は組み込みの操作割当で Group の成員を表す主体の形である。
// 成員は関係タプルではなく IdManagement の現在の所属で解決する。
const GroupMemberSubjectSet = "group#member"

// WAGPolicySubjectType は組み込みの操作割当で WAG の発行ポリシーを表す主体の型である。
// ID は "<発行元 ID>/<発行ポリシー ID>" で、OAuth2 が外部ワークロードのトークンから導く。
const WAGPolicySubjectType = "wag_policy"

// McpOperationModel は通常の利用割当の固定スキーマである。
// 利用者のモデルの公開状態に依存させず、実際の付与は既存ストアから毎回読む。
func McpOperationModel(tenantID string) *AuthorizationModel {
	assignable := []string{"user", "agent", WAGPolicySubjectType, GroupMemberSubjectSet}
	return &AuthorizationModel{ID: spec.ResourceTypeMcpOperation, TenantID: tenantID, Version: 1, ResourceTypes: []ResourceTypeDefinition{
		{Name: "user"},
		{Name: "agent"},
		// wag_policy は WAG の発行ポリシーで、条件に一致する外部ワークロードの集合を表す。Group には属さない。
		{Name: WAGPolicySubjectType},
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
