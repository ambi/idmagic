// Package idgovernance は IdGovernance モジュールの DI 組立を所有する。
// LifecycleWorkflow (JML 自動化) の定義・実行・executor と、
// User mutation を観測して run を生成する境界 port の実装を束ねる。
// 保存層、HTTP 登録と worker の実行器は、ルートの操作から組み立てる。
package idgovernance

import (
	"github.com/ambi/idmagic/idmagic/idgovernance/internal/db_memory"
	igports "github.com/ambi/idmagic/idmagic/idgovernance/internal/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
)

// Module は identity-governance context が所有する永続化 port と境界実装の束。
type Module struct {
	AccessReviewPlans        igports.AccessReviewPlanRepository
	AccessReviews            igports.AccessReviewRepository
	LifecycleWorkflowRepo    igports.LifecycleWorkflowRepository
	LifecycleWorkflowRunRepo igports.LifecycleWorkflowRunRepository
	UserWorkflowCapture      igports.UserWorkflowCapture
	// UserMutationCommitter は IdManagement の境界 port を実装し、composition root が
	// IdManagement.Module.UserMutationCommitter へ注入する。
	UserMutationCommitter userports.UserMutationCommitter
	// runJobQueue は、イベントの発行先から、WorkflowRun の Job の投入と関連付けを一つに確定する操作を作る。
	// WithMemoryJobs か WithPostgresJobs が保存先に合わせて結ぶ。
	runJobQueue func(emit func(spec.DomainEvent)) igports.LifecycleWorkflowRunJobQueue
	// memoryRuns と pool は、WithMemoryJobs と WithPostgresJobs が投入と同じ確定に結ぶ保存先である。
	memoryRuns *db_memory.LifecycleWorkflowRunRepository
	pool       postgres.DB
}
