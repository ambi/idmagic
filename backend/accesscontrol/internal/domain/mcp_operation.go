package domain

import "github.com/ambi/idmagic/backend/shared/spec"

// GroupMemberSubjectSet は組み込みの割当で Group の成員を表す主体の形である。
// 成員は関係タプルではなく IdManagement の現在の所属で解決する。
const GroupMemberSubjectSet = "group#member"

// WAGPolicySubjectType は組み込みの割当で WAG の発行ポリシーを表す主体の型である。
// ID は "<発行元 ID>/<発行ポリシー ID>" で、OAuth2 が外部ワークロードのトークンから導く。
const WAGPolicySubjectType = "wag_policy"

// McpOperationModel は接続先の割当の固定スキーマである (REQ-AUTHORIZATION-016)。
// 利用者のモデルの公開状態に依存させず、実際の付与は既存ストアから毎回読む。
func McpOperationModel(tenantID string) *AuthorizationModel {
	assignable := []string{"user", "agent", WAGPolicySubjectType, GroupMemberSubjectSet}
	// 段階は累積なので、狭い段階は一つ広い段階の割当も根拠にする。
	stage := func(relation, wider string) RelationDefinition {
		rewrites := []RelationRewrite{{Kind: RewriteDirect, DirectSubjectTypes: assignable}}
		if wider != "" {
			rewrites = append(rewrites, RelationRewrite{Kind: RewriteComputedUserset, ComputedRelation: wider})
		}
		return RelationDefinition{Name: relation, Rewrites: rewrites}
	}
	return &AuthorizationModel{ID: spec.ResourceTypeMcpOperation, TenantID: tenantID, Version: 1, ResourceTypes: []ResourceTypeDefinition{
		{Name: "user"},
		{Name: "agent"},
		// wag_policy は WAG の発行ポリシーで、条件に一致する外部ワークロードの集合を表す。Group には属さない。
		{Name: WAGPolicySubjectType},
		// group#member は宣言のために置く。判定では関係タプルを読まず、所属の解決で答える。
		// 利用者は人の Group に、Agent はエージェントの Group にだけ属する。
		{Name: "group", Relations: []RelationDefinition{
			{Name: "member", Rewrites: []RelationRewrite{{Kind: RewriteDirect, DirectSubjectTypes: []string{"user", "agent"}}}},
		}},
		{Name: spec.ResourceTypeMcpOperation, Relations: []RelationDefinition{
			stage(spec.RelationMcpUseRead, spec.RelationMcpUseReversible),
			stage(spec.RelationMcpUseReversible, spec.RelationMcpUseAll),
			stage(spec.RelationMcpUseAll, ""),
		}},
	}}
}
