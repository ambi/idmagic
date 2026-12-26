package usecases

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"
	"time"

	accessdomain "github.com/ambi/idmagic/backend/accesscontrol/internal/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// Actor は代行チェーンの 1 段。Type は認可モデルが宣言する主体型 (agent / user など)
// であり、判定でも有効性の解決でも同じ語彙を使う。
type Actor struct {
	Type string
	ID   string
}

// CheckAccessInput は 1 回の判定の入力。
type CheckAccessInput struct {
	TenantID string
	Resource accessdomain.ObjectRef
	Relation string
	// Scope は割当が許すべきスコープ。空なら「すべて」の割当だけを根拠にする。
	Scope      string
	Subject    accessdomain.SubjectRef
	ActorChain []Actor
	// GrantedScopes は提示されたトークンのスコープ集合。
	GrantedScopes []string
	// RequiredScopes はこの関係を要求するために必要なスコープ。空なら制約しない。
	RequiredScopes []string
}

// CheckAccessResult は判定の結果。Reasons は拒否した規則名と関係評価の拒否理由で、
// 識別子を含まない。
type CheckAccessResult struct {
	Permitted    bool
	ModelVersion int
	RelationPath []string
	Reasons      []string
}

// CheckAccess は関係の成否を事実として組み立て、AuthZEN の Authorizer へ渡す。
// 合成規則そのものは評価器側にあり、ここは事実の供給に徹する。モデルの未登録、
// 整合トークンの不足、ストア障害、評価器への到達不能はいずれも error であり、
// 呼び出し側はこれを許可へ退避してはならない。
func CheckAccess(ctx context.Context, d Deps, input CheckAccessInput, now time.Time) (CheckAccessResult, error) {
	if d.Authorizer == nil {
		return CheckAccessResult{}, ErrAuthorizerUnavailable
	}
	model := accessdomain.McpOperationModel(input.TenantID)
	facts, actors, err := d.relationshipFacts(ctx, model, input)
	if err != nil {
		return CheckAccessResult{}, err
	}

	response, err := d.Authorizer.Authorize(ctx, spec.AuthZRequest{
		Subject: spec.AuthZSubject{
			Type: "User", ID: input.Subject.ID,
			Properties: spec.AuthZSubjectProps{TenantID: input.TenantID, Scopes: input.GrantedScopes},
		},
		Action: spec.ActionResourceAccess,
		Resource: spec.AuthZResource{
			Type: input.Resource.Type, ID: input.Resource.ID,
			Properties: spec.AuthZResourceProps{TenantID: input.TenantID, Scopes: input.RequiredScopes},
		},
		Context: spec.AuthZContext{Now: now, ActorChain: actors, Relationship: &facts},
	})
	if err != nil {
		return CheckAccessResult{}, fmt.Errorf("%w: %w", ErrAuthorizerUnavailable, err)
	}

	result := CheckAccessResult{
		Permitted:    response.Permit,
		ModelVersion: model.Version,
		RelationPath: facts.RelationPath,
		Reasons:      mergeReasons(response.Reasons, facts.DenyReasons),
	}
	d.emit(&accessdomain.FgaCheckEvaluated{
		At: now, TenantID: input.TenantID, ResourceType: input.Resource.Type,
		ResourceIDDigest: ResourceIDDigest(input.TenantID, input.Resource),
		Relation:         input.Relation, Permitted: result.Permitted, ModelVersion: model.Version,
		RelationPath: result.RelationPath, Reasons: result.Reasons, ActorChainDepth: len(input.ActorChain),
	})
	return result, nil
}

// relationshipFacts は主体と代行チェーンそれぞれの関係判定を走らせ、AuthZEN の
// 判定 context に載せる事実を組み立てる。エージェントはユーザーの権限を超えられない
// ので、チェーン上の 1 段でも関係を欠けば ActorChainPermitted は立たない。
func (d Deps) relationshipFacts(
	ctx context.Context,
	model *accessdomain.AuthorizationModel,
	input CheckAccessInput,
) (spec.AuthZRelationshipFacts, []spec.AuthZActor, error) {
	opts := accessdomain.CheckOptions{MaxDepth: d.MaxDepth}
	subjectDecision, err := model.Check(ctx, d.readerFor(input.Scope, input.Subject), input.TenantID, input.Resource, input.Relation, input.Subject, opts)
	if err != nil {
		return spec.AuthZRelationshipFacts{}, nil, err
	}
	facts := spec.AuthZRelationshipFacts{
		Evaluated:           true,
		SubjectPermitted:    subjectDecision.Permitted,
		ActorChainPermitted: true,
		ModelVersion:        model.Version,
		RelationPath:        subjectDecision.Path,
		DenyReasons:         subjectDecision.Reasons,
	}

	actors := make([]spec.AuthZActor, 0, len(input.ActorChain))
	for _, actor := range input.ActorChain {
		actorRef := accessdomain.SubjectRef{Type: actor.Type, ID: actor.ID}
		decision, err := model.Check(ctx, d.readerFor(input.Scope, actorRef), input.TenantID, input.Resource, input.Relation, actorRef, opts)
		if err != nil {
			return spec.AuthZRelationshipFacts{}, nil, err
		}
		if !decision.Permitted {
			facts.ActorChainPermitted = false
			facts.DenyReasons = mergeReasons(facts.DenyReasons, decision.Reasons)
		}
		actors = append(actors, spec.AuthZActor{
			Type: actor.Type, ID: actor.ID,
			Active: d.resolvePrincipalActive(ctx, input.TenantID, actor.Type, actor.ID),
		})
	}
	return facts, actors, nil
}

// ResourceIDDigest は監査に残すリソース識別子のダイジェスト。テナントと型を
// 混ぜるので、同じ資源への繰り返しアクセスは相関できるが、資源の名前そのものは
// 監査ログから復元できない。
func ResourceIDDigest(tenantID string, resource accessdomain.ObjectRef) string {
	sum := sha256.Sum256([]byte(tenantID + ":" + resource.Type + ":" + resource.ID))
	return hex.EncodeToString(sum[:])[:16]
}

func mergeReasons(base, extra []string) []string {
	out := slices.Clone(base)
	for _, reason := range extra {
		if !slices.Contains(out, reason) {
			out = append(out, reason)
		}
	}
	return out
}
