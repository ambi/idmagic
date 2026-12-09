// Package idmanagement は IdManagement モジュールの組み立てを所有する。User、Group、Agent の
// 保存先を Module に束ね、経路の登録、ジョブのハンドラーの登録、管理 API の外から User を止める
// 操作を、組み立て地点が渡すほかのモジュールの依存とともに組み立てる。
package idmanagement

import (
	agentports "github.com/ambi/idmagic/backend/idmanagement/agent/ports"
	groupports "github.com/ambi/idmagic/backend/idmanagement/group/ports"
	groupmemory "github.com/ambi/idmagic/backend/idmanagement/internal/group/db_memory"
	idmports "github.com/ambi/idmagic/backend/idmanagement/internal/ports"
	userports "github.com/ambi/idmagic/backend/idmanagement/user/ports"
	jobsports "github.com/ambi/idmagic/backend/jobs/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
	"github.com/jackc/pgx/v5"
)

// Module は identity-management context が所有する永続化 port の束。
// LifecycleWorkflow の port は IdGovernance context (backend/idgovernance) が所有する
// (wi-237)。User mutation から governance 側の run 生成へは
// userports.UserMutationCommitter 境界 port 経由で渡す。
type Module struct {
	UserRepo              userports.UserRepository
	GroupRepo             groupports.GroupRepository
	AgentRepo             agentports.AgentRepository
	AgentObservationRepo  agentports.AgentObservationRepository
	EmailChangeTokenStore userports.EmailChangeTokenStore
	CSVArtifacts          idmports.CSVArtifactStore
	UserImportCommitter   userports.UserImportRowCommitter
	// ハンドラーの構築時に必須の投入器とイベントの発行先を結ぶ。
	newGroupImportCommitter func(func(pgx.Tx, tenantports.QuotaRepository, func(spec.DomainEvent)) jobsports.Enqueuer, func(spec.DomainEvent)) groupports.GroupImportRowCommitter
	// memoryGroups は NewMemoryModule が作った Group の保存先であり、WithMemoryImports が
	// 使用量とともに Group の行を確定する committer を作るのに使う。
	memoryGroups *groupmemory.GroupRepository
	// GroupMembershipImportCommitter は membership CSV の 1 行を確定する境界 port
	// (wi-351)。Group 本体の import committer とは変更集合が別なので分けている。
	GroupMembershipImportCommitter groupports.GroupMembershipImportRowCommitter
	// UserMutationCommitter は User mutation を確定させる境界 port。IdGovernance が
	// 実装を注入する。nil のとき admin usecase は UserRepo.Save に fallback する。
	UserMutationCommitter userports.UserMutationCommitter
	// ProvisioningNotifier は outbound Provisioning (wi-45) の境界 port。
	// nil のとき outbound provisioning は未配線として何もしない。
	ProvisioningNotifier userports.ProvisioningNotifier
	// GroupProvisioningNotifier は Group 変更の境界 port (wi-441)。User 側と分けて
	// いるのは、IdManagement が持つ引き金の語彙が Group と User で別だからである。
	// プロビジョニングタスクを生むかどうかは接続の push_groups が決めるので、常に配線してよい。
	GroupProvisioningNotifier groupports.ProvisioningNotifier
	// AttrSchemaRepo と GroupAttrSchemaRepo は IdManagement が所有する属性定義の保存先である。
	// 管理 API と属性値の検証が同じ定義を使う。
	AttrSchemaRepo      userports.TenantUserAttributeSchemaRepository
	GroupAttrSchemaRepo groupports.TenantGroupAttributeSchemaRepository
	// RoleDefinitions はテナントのロールの定義の保存先である。User と Group のロールの書き込みは、
	// 新しく加えるロールをこの定義と組み込みの定義に照らす。
	RoleDefinitions idmports.RoleDefinitionRepository
}
