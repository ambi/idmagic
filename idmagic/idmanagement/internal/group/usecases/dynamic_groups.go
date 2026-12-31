package usecases

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	idmusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

var ErrInvalidDynamicGroupRule = errors.New("invalid dynamic group rule")

type DynamicGroupDeps struct {
	GroupRepo  groupports.GroupRepository
	UserRepo   userports.UserRepository
	SchemaRepo userports.TenantUserAttributeSchemaRepository
	// Rules は、規則の変更と再評価のジョブを一緒に確定する。nil のときは、規則だけを GroupRepo に書き、その場で再評価する。
	Rules groupports.DynamicRuleCommitter
	Emit  func(spec.DomainEvent) error
}

// commitRule は、規則に change を当てる。Rules があれば、有効な規則の再評価のジョブも同時に確定する。
func (d DynamicGroupDeps) commitRule(ctx context.Context, tenantID, groupID string, now time.Time, change groupports.DynamicRuleChange) (*groupdomain.DynamicGroupRule, error) {
	if d.Rules != nil {
		return d.Rules.CommitDynamicRule(ctx, tenantID, groupID, now, change)
	}
	return d.GroupRepo.UpdateDynamicRule(ctx, tenantID, groupID, change)
}

type DynamicGroupPreview struct {
	UserID    string  `json:"user_id"`
	Matched   bool    `json:"matched"`
	Change    string  `json:"change"`
	ErrorCode *string `json:"error_code,omitempty"`
}

func effectiveRuleDefs(ctx context.Context, deps DynamicGroupDeps, tenantID string) ([]userdomain.UserAttributeDef, error) {
	defs := userdomain.BuiltinUserAttributeDefs()
	if deps.SchemaRepo == nil {
		return defs, nil
	}
	schema, err := deps.SchemaRepo.FindByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if schema != nil {
		defs = schema.EffectiveDefs()
	}
	return defs, nil
}

func UpdateDynamicGroupRule(ctx context.Context, deps DynamicGroupDeps, actorUserID, groupID, expression string, now time.Time) (*groupdomain.DynamicGroupRule, error) {
	tenantID := tenantports.TenantID(ctx)
	group, err := deps.GroupRepo.FindByID(ctx, tenantID, groupID)
	if err != nil {
		return nil, err
	}
	if group == nil {
		return nil, ErrGroupNotFound
	}
	if group.MembershipType.Effective() != groupdomain.GroupMembershipDynamic {
		return nil, ErrDynamicMembershipManaged
	}
	defs, err := effectiveRuleDefs(ctx, deps, tenantID)
	if err != nil {
		return nil, err
	}
	compiled, err := groupdomain.CompileDynamicGroupRule(expression, defs)
	if err != nil {
		return nil, errors.Join(ErrInvalidDynamicGroupRule, err)
	}
	at := idmusecases.NormalizedNow(now)
	rule, err := deps.commitRule(ctx, tenantID, groupID, idmusecases.NormalizedNow(now), func(current *groupdomain.DynamicGroupRule) (*groupdomain.DynamicGroupRule, error) {
		// 読んだ後に確定した有効化や無効化を戻さないよう、固定した最新の規則からバージョンと有効かどうかを引き継ぐ。
		if current == nil {
			current = &groupdomain.DynamicGroupRule{GroupID: groupID, TenantID: tenantID, CreatedAt: at}
		}
		current.Expression, current.ReferencedAttributes = expression, compiled.References()
		current.Version++
		current.UpdatedAt = at
		if err := current.Validate(); err != nil {
			return nil, errors.Join(ErrInvalidDynamicGroupRule, err)
		}
		return current, nil
	})
	if err != nil {
		return nil, err
	}
	if rule == nil {
		return nil, ErrGroupNotFound
	}
	if err := idmusecases.AdminEmit(deps.Emit, &idmdomain.DynamicGroupRuleUpdated{At: idmusecases.NormalizedNow(now), TenantID: tenantID, ActorUserID: actorUserID, GroupID: groupID, RuleVersion: rule.Version}); err != nil {
		return nil, err
	}
	if rule.Enabled && deps.Rules == nil {
		err = evaluateDynamicGroupNow(ctx, deps, rule, idmusecases.NormalizedNow(now))
	}
	return rule, err
}

func SetDynamicGroupRuleEnabled(ctx context.Context, deps DynamicGroupDeps, actorUserID, groupID string, enabled bool, now time.Time) (*groupdomain.DynamicGroupRule, error) {
	tenantID := tenantports.TenantID(ctx)
	var rule *groupdomain.DynamicGroupRule
	changed, err := deps.commitRule(ctx, tenantID, groupID, idmusecases.NormalizedNow(now), func(current *groupdomain.DynamicGroupRule) (*groupdomain.DynamicGroupRule, error) {
		if current == nil {
			return nil, ErrInvalidDynamicGroupRule
		}
		rule = current
		if current.Enabled == enabled {
			return nil, nil //nolint:nilnil // 規則を変えないことを表す。
		}
		current.Enabled = enabled
		current.Version++
		current.UpdatedAt = idmusecases.NormalizedNow(now)
		return current, nil
	})
	if err != nil {
		return nil, err
	}
	if rule == nil {
		return nil, ErrInvalidDynamicGroupRule
	}
	if changed == nil {
		return rule, nil
	}
	var event spec.DomainEvent = &idmdomain.DynamicGroupRuleDisabled{At: idmusecases.NormalizedNow(now), TenantID: tenantID, ActorUserID: actorUserID, GroupID: groupID, RuleVersion: rule.Version}
	if enabled {
		event = &idmdomain.DynamicGroupRuleEnabled{At: idmusecases.NormalizedNow(now), TenantID: tenantID, ActorUserID: actorUserID, GroupID: groupID, RuleVersion: rule.Version}
	}
	if err := idmusecases.AdminEmit(deps.Emit, event); err != nil {
		return nil, err
	}
	if !enabled {
		_, err = ReconcileDynamicGroup(ctx, deps, rule, idmusecases.NormalizedNow(now))
	} else if deps.Rules == nil {
		err = evaluateDynamicGroupNow(ctx, deps, rule, idmusecases.NormalizedNow(now))
	}
	return rule, err
}

type DynamicGroupReconcileParams struct {
	GroupID     string `json:"group_id"`
	RuleVersion int64  `json:"rule_version"`
}

// evaluateDynamicGroupNow は、ジョブを使わずに規則の全件の再評価を終える。
func evaluateDynamicGroupNow(ctx context.Context, deps DynamicGroupDeps, rule *groupdomain.DynamicGroupRule, now time.Time) error {
	result, err := ReconcileDynamicGroup(ctx, deps, rule, now)
	if err != nil {
		return err
	}
	return idmusecases.AdminEmit(deps.Emit, &idmdomain.DynamicMembershipEvaluated{At: now, TenantID: rule.TenantID, GroupID: rule.GroupID, RuleVersion: rule.Version, AddedCount: result.Added, RemovedCount: result.Removed, UnchangedCount: result.Unchanged, ErrorCount: result.Errors})
}

func DynamicGroupReconcileHandler(deps DynamicGroupDeps) func(context.Context, *jobsdomain.Job) (json.RawMessage, error) {
	return func(ctx context.Context, job *jobsdomain.Job) (json.RawMessage, error) {
		var params DynamicGroupReconcileParams
		if err := json.Unmarshal(job.Params, &params); err != nil {
			return nil, err
		}
		ctx = tenantports.WithTenantID(ctx, job.TenantID)
		rule, err := deps.GroupRepo.FindDynamicRule(ctx, job.TenantID, params.GroupID)
		if err != nil {
			return nil, err
		}
		// 古いジョブは新しいルールの所属を上書きせず成功扱いで終了する。
		if rule == nil || !rule.Enabled || rule.Version != params.RuleVersion {
			return json.Marshal(DynamicReconcileResult{})
		}
		result, err := ReconcileDynamicGroup(ctx, deps, rule, clock.Now())
		if err != nil {
			return nil, err
		}
		if err := idmusecases.AdminEmit(deps.Emit, &idmdomain.DynamicMembershipEvaluated{At: clock.Now(), TenantID: rule.TenantID, GroupID: rule.GroupID, RuleVersion: rule.Version, AddedCount: result.Added, RemovedCount: result.Removed, UnchangedCount: result.Unchanged, ErrorCount: result.Errors}); err != nil {
			return nil, err
		}
		return json.Marshal(result)
	}
}

func PreviewDynamicGroupRule(ctx context.Context, deps DynamicGroupDeps, groupID, expression string, userIDs []string) ([]DynamicGroupPreview, error) {
	if len(userIDs) > 100 {
		return nil, errors.Join(ErrInvalidDynamicGroupRule, fmt.Errorf("preview supports at most 100 users"))
	}
	tenantID := tenantports.TenantID(ctx)
	group, err := deps.GroupRepo.FindByID(ctx, tenantID, groupID)
	if err != nil {
		return nil, err
	}
	if group == nil {
		return nil, ErrGroupNotFound
	}
	defs, err := effectiveRuleDefs(ctx, deps, tenantID)
	if err != nil {
		return nil, err
	}
	compiled, err := groupdomain.CompileDynamicGroupRule(expression, defs)
	if err != nil {
		return nil, errors.Join(ErrInvalidDynamicGroupRule, err)
	}
	members, err := deps.GroupRepo.ListMembersByGroup(ctx, tenantID, groupID)
	if err != nil {
		return nil, err
	}
	current := map[string]bool{}
	for _, member := range members {
		current[member.UserID] = true
	}
	out := make([]DynamicGroupPreview, 0, len(userIDs))
	for _, id := range userIDs {
		user, err := deps.UserRepo.FindBySub(ctx, id)
		if err != nil {
			return nil, err
		}
		if user == nil || user.TenantID != tenantID {
			return nil, idmusecases.ErrUserNotFound
		}
		matched, evalErr := compiled.Evaluate(*user)
		change := "unchanged"
		if matched && !current[id] {
			change = "add"
		}
		if !matched && current[id] {
			change = "remove"
		}
		item := DynamicGroupPreview{UserID: id, Matched: matched, Change: change}
		if evalErr != nil {
			code := "evaluation_error"
			item.ErrorCode = &code
		}
		out = append(out, item)
	}
	return out, nil
}

type DynamicReconcileResult struct{ Added, Removed, Unchanged, Errors int }

func SyncDynamicGroupsForUser(ctx context.Context, deps DynamicGroupDeps, user *userdomain.User, now time.Time) error {
	rules, err := deps.GroupRepo.ListDynamicRules(ctx, user.TenantID)
	if err != nil {
		return err
	}
	defs, err := effectiveRuleDefs(ctx, deps, user.TenantID)
	if err != nil {
		return err
	}
	for _, rule := range rules {
		members, err := deps.GroupRepo.ListMembersByGroup(ctx, user.TenantID, rule.GroupID)
		if err != nil {
			return err
		}
		var existing *groupdomain.GroupMember
		for _, member := range members {
			if member.UserID == user.ID {
				existing = member
				break
			}
		}
		matched := false
		if rule.Enabled {
			compiled, compileErr := groupdomain.CompileDynamicGroupRule(rule.Expression, defs)
			if compileErr == nil {
				matched, _ = compiled.Evaluate(*user)
			}
		}
		valid := existing != nil && existing.Source == groupdomain.MembershipSourceDynamicRule && existing.RuleVersion != nil && *existing.RuleVersion == rule.Version
		if matched && valid {
			continue
		}
		if existing != nil {
			if _, err := deps.GroupRepo.RemoveMember(ctx, user.TenantID, rule.GroupID, user.ID); err != nil {
				return err
			}
		}
		if matched {
			version := rule.Version
			if _, err := deps.GroupRepo.AddMember(ctx, &groupdomain.GroupMember{GroupID: rule.GroupID, UserID: user.ID, Source: groupdomain.MembershipSourceDynamicRule, RuleVersion: &version, CreatedAt: idmusecases.NormalizedNow(now)}); err != nil {
				return err
			}
		}
	}
	return nil
}

func ReconcileDynamicGroup(ctx context.Context, deps DynamicGroupDeps, rule *groupdomain.DynamicGroupRule, now time.Time) (DynamicReconcileResult, error) {
	var result DynamicReconcileResult
	members, err := deps.GroupRepo.ListMembersByGroup(ctx, rule.TenantID, rule.GroupID)
	if err != nil {
		return result, err
	}
	current := map[string]*groupdomain.GroupMember{}
	for _, member := range members {
		current[member.UserID] = member
	}
	if !rule.Enabled {
		for id := range current {
			removed, err := deps.GroupRepo.RemoveMember(ctx, rule.TenantID, rule.GroupID, id)
			if err != nil {
				return result, err
			}
			if removed {
				result.Removed++
			}
		}
		return result, nil
	}
	defs, err := effectiveRuleDefs(ctx, deps, rule.TenantID)
	if err != nil {
		return result, err
	}
	compiled, err := groupdomain.CompileDynamicGroupRule(rule.Expression, defs)
	if err != nil {
		return result, err
	}
	users, err := deps.UserRepo.FindAll(ctx, rule.TenantID)
	if err != nil {
		return result, err
	}
	seen := map[string]bool{}
	for _, user := range users {
		matched, evalErr := compiled.Evaluate(*user)
		if evalErr != nil {
			result.Errors++
			matched = false
		}
		seen[user.ID] = true
		existing := current[user.ID]
		valid := existing != nil && existing.Source == groupdomain.MembershipSourceDynamicRule && existing.RuleVersion != nil && *existing.RuleVersion == rule.Version
		if matched && valid {
			result.Unchanged++
			continue
		}
		if existing != nil {
			if _, err := deps.GroupRepo.RemoveMember(ctx, rule.TenantID, rule.GroupID, user.ID); err != nil {
				return result, err
			}
			result.Removed++
		}
		if matched {
			version := rule.Version
			if _, err := deps.GroupRepo.AddMember(ctx, &groupdomain.GroupMember{GroupID: rule.GroupID, UserID: user.ID, Source: groupdomain.MembershipSourceDynamicRule, RuleVersion: &version, CreatedAt: now}); err != nil {
				return result, err
			}
			result.Added++
		}
	}
	for id := range current {
		if !seen[id] {
			if _, err := deps.GroupRepo.RemoveMember(ctx, rule.TenantID, rule.GroupID, id); err != nil {
				return result, err
			}
			result.Removed++
		}
	}
	return result, nil
}
