package usecases

import (
	"context"
	"errors"

	groupdomain "github.com/ambi/idmagic/backend/idmanagement/group/domain"
	directoryports "github.com/ambi/idmagic/backend/sourcing/directory/ports"
	directorydomain "github.com/ambi/idmagic/backend/sourcing/internal/directory/domain"
)

// ApplyGroupBatch は Group の項目を順に一件ずつ確定し、項目ごとの結果を返す (REQ-SOURCING-030)。
// 記録と再送の扱いは User のバッチと同じである。
func (i *Ingestion) ApplyGroupBatch(ctx context.Context, tenantID, connectorID, runID, batchID string, items []directorydomain.GroupItem) ([]directorydomain.ItemResult, error) {
	return withConnectorLock(ctx, i, tenantID, connectorID, func() ([]directorydomain.ItemResult, error) {
		run, err := i.findRun(ctx, tenantID, connectorID, runID)
		if err != nil {
			return nil, err
		}
		if err := directorydomain.ValidateGroupBatch(batchID, items); err != nil {
			return nil, err
		}
		return i.applyBatch(ctx, run, batchID, directorydomain.GroupBatchDigest(items), func() ([]directorydomain.ItemResult, error) {
			results := make([]directorydomain.ItemResult, len(items))
			for n, item := range items {
				if results[n], err = i.applyGroupItem(ctx, run, item); err != nil {
					return nil, err
				}
			}
			return results, nil
		})
	})
}

func (i *Ingestion) applyGroupItem(ctx context.Context, run directorydomain.IngestionRun, item directorydomain.GroupItem) (directorydomain.ItemResult, error) {
	correlation, group, err := i.correlatedGroup(ctx, run.TenantID, run.ConnectorID, item.ExternalID)
	if err != nil {
		return directorydomain.ItemResult{}, err
	}
	if item.Deleted {
		if group == nil {
			return groupOutcome(item, directorydomain.OutcomeUnchanged), nil
		}
		if err := i.deleteGroup(ctx, *correlation); err != nil {
			return directorydomain.ItemResult{}, err
		}
		return groupOutcome(item, directorydomain.OutcomeDeleted), nil
	}

	var result directorydomain.ItemResult
	if group == nil {
		created, err := i.deps.Writes.CreateGroup(ctx, directoryports.GroupCorrelation{
			TenantID: run.TenantID, ConnectorID: run.ConnectorID, ExternalID: item.ExternalID, LastSeenRunID: run.ID,
		}, &groupdomain.Group{TenantID: run.TenantID, Name: item.TrimmedName(), CreatedAt: i.now(), UpdatedAt: i.now()})
		if result, err = groupWriteOutcome(item, directorydomain.OutcomeCreated, err); err != nil || result.Outcome == directorydomain.OutcomeFailed {
			return result, err
		}
		group = created
	} else {
		renamed := false
		if group.Name != item.TrimmedName() {
			err := i.deps.Writes.RenameGroup(ctx, run.TenantID, group.ID, item.TrimmedName(), i.now())
			if result, err = groupWriteOutcome(item, directorydomain.OutcomeUpdated, err); err != nil {
				return result, err
			}
			renamed = result.Outcome != directorydomain.OutcomeFailed
		}
		// 失敗した項目にも印を付け、名前の衝突で変えられなかった Group を完全な再同期で削除しない。
		if err := i.deps.GroupCorrelations.MarkSeen(ctx, run.TenantID, run.ConnectorID, item.ExternalID, run.ID); err != nil {
			return directorydomain.ItemResult{}, err
		}
		if result.Outcome == directorydomain.OutcomeFailed {
			return result, i.deps.Runs.RecordGroupMembers(ctx, run.TenantID, run.ID, item.ExternalID, item.Members)
		}
		result = groupOutcome(item, directorydomain.OutcomeUnchanged)
		if renamed {
			result.Outcome = directorydomain.OutcomeUpdated
		}
	}
	if err := i.deps.Runs.RecordGroupMembers(ctx, run.TenantID, run.ID, item.ExternalID, item.Members); err != nil {
		return directorydomain.ItemResult{}, err
	}
	added, err := i.addMembers(ctx, run, group.ID, item.Members)
	if err != nil {
		return directorydomain.ItemResult{}, err
	}
	if added && result.Outcome == directorydomain.OutcomeUnchanged {
		result.Outcome = directorydomain.OutcomeUpdated
	}
	return result, nil
}

// correlatedGroup は対応と、その対応の指す存在する Group を返す。対応の Group が存在しなければ
// 古い対応を捨て、どちらも nil を返す。
func (i *Ingestion) correlatedGroup(ctx context.Context, tenantID, connectorID, externalID string) (*directoryports.GroupCorrelation, *groupdomain.Group, error) {
	correlation, err := i.deps.GroupCorrelations.Find(ctx, tenantID, connectorID, externalID)
	if err != nil || correlation == nil {
		return nil, nil, err
	}
	group, err := i.deps.Groups.FindByID(ctx, tenantID, correlation.GroupID)
	if err != nil {
		return nil, nil, err
	}
	if group == nil {
		return nil, nil, i.deps.GroupCorrelations.Delete(ctx, tenantID, connectorID, externalID)
	}
	return correlation, group, nil
}

// addMembers は、送られたメンバーのうち、この Connector の対応を持つ存在する User を所属に加える。
func (i *Ingestion) addMembers(ctx context.Context, run directorydomain.IngestionRun, groupID string, members []string) (bool, error) {
	added := false
	for _, externalID := range members {
		correlation, err := i.deps.Correlations.Find(ctx, run.TenantID, run.ConnectorID, externalID)
		if err != nil {
			return false, err
		}
		if correlation == nil {
			continue
		}
		user, err := i.deps.Users.FindBySub(ctx, correlation.UserID)
		if err != nil {
			return false, err
		}
		if user == nil || user.TenantID != run.TenantID {
			continue
		}
		changed, err := i.deps.Writes.SetGroupMembership(ctx, run.TenantID, groupID, user.ID, true, i.now())
		if err != nil {
			return false, err
		}
		added = added || changed
	}
	return added, nil
}

// reconcileMemberships は、この実行に現れた Group ごとに、この Connector の対応を持つ User のうち
// 送られなかった User の所属を外す (REQ-SOURCING-031)。
func (i *Ingestion) reconcileMemberships(ctx context.Context, run directorydomain.IngestionRun) error {
	groups, err := i.deps.GroupCorrelations.List(ctx, run.TenantID, run.ConnectorID)
	if err != nil {
		return err
	}
	var users map[string]string // User の ID から外部の不変 ID
	for _, correlation := range groups {
		if correlation.LastSeenRunID != run.ID {
			continue
		}
		if users == nil {
			if users, err = i.connectorUsers(ctx, run); err != nil {
				return err
			}
		}
		reported, err := i.deps.Runs.GroupMembers(ctx, run.TenantID, run.ID, correlation.ExternalID)
		if err != nil {
			return err
		}
		members, err := i.deps.Groups.ListMembersByGroup(ctx, run.TenantID, correlation.GroupID)
		if err != nil {
			return err
		}
		for _, member := range members {
			externalID, correlated := users[member.UserID]
			if !correlated || reported[externalID] {
				continue
			}
			if _, err := i.deps.Writes.SetGroupMembership(ctx, run.TenantID, correlation.GroupID, member.UserID, false, i.now()); err != nil {
				return err
			}
		}
	}
	return nil
}

func (i *Ingestion) connectorUsers(ctx context.Context, run directorydomain.IngestionRun) (map[string]string, error) {
	correlations, err := i.deps.Correlations.List(ctx, run.TenantID, run.ConnectorID)
	if err != nil {
		return nil, err
	}
	users := make(map[string]string, len(correlations))
	for _, c := range correlations {
		users[c.UserID] = c.ExternalID
	}
	return users, nil
}

// groupDeleteCandidates は、同じ Connector の対応を持ち存在する Group のうち、この実行に現れなかった
// ものと、存在する Group の総数を返す。
func (i *Ingestion) groupDeleteCandidates(ctx context.Context, run directorydomain.IngestionRun) ([]directorydomain.GroupDeleteCandidate, int, error) {
	correlations, err := i.deps.GroupCorrelations.List(ctx, run.TenantID, run.ConnectorID)
	if err != nil {
		return nil, 0, err
	}
	candidates := []directorydomain.GroupDeleteCandidate{}
	total := 0
	for _, c := range correlations {
		group, err := i.deps.Groups.FindByID(ctx, run.TenantID, c.GroupID)
		if err != nil {
			return nil, 0, err
		}
		if group == nil {
			continue
		}
		total++
		if c.LastSeenRunID != run.ID {
			candidates = append(candidates, directorydomain.GroupDeleteCandidate{GroupID: c.GroupID, ExternalID: c.ExternalID})
		}
	}
	return candidates, total, nil
}

// deleteCandidateGroup は、候補の Group が今も同じ対応の指す存在する Group なら削除し、削除したかを返す。
func (i *Ingestion) deleteCandidateGroup(ctx context.Context, run directorydomain.IngestionRun, candidate directorydomain.GroupDeleteCandidate) (bool, error) {
	correlation, group, err := i.correlatedGroup(ctx, run.TenantID, run.ConnectorID, candidate.ExternalID)
	if err != nil || group == nil || correlation.GroupID != candidate.GroupID {
		return false, err
	}
	return true, i.deleteGroup(ctx, *correlation)
}

func (i *Ingestion) deleteGroup(ctx context.Context, correlation directoryports.GroupCorrelation) error {
	if err := i.deps.Writes.DeleteGroup(ctx, correlation.TenantID, correlation.GroupID, i.now()); err != nil {
		return err
	}
	return i.deps.GroupCorrelations.Delete(ctx, correlation.TenantID, correlation.ConnectorID, correlation.ExternalID)
}

// groupWriteOutcome は IdManagement の拒否を項目の失敗へ写し、ほかのエラーはそのまま返す。
func groupWriteOutcome(item directorydomain.GroupItem, success directorydomain.ItemOutcome, err error) (directorydomain.ItemResult, error) {
	var quota interface{ IsQuotaExceeded() bool }
	switch {
	case err == nil:
		return groupOutcome(item, success), nil
	case errors.Is(err, directoryports.ErrGroupNameConflict):
		return groupFailed(item, directorydomain.ItemErrorGroupNameConflict), nil
	case errors.As(err, &quota) && quota.IsQuotaExceeded():
		return groupFailed(item, directorydomain.ItemErrorQuotaExceeded), nil
	default:
		return directorydomain.ItemResult{}, err
	}
}

func groupOutcome(item directorydomain.GroupItem, outcome directorydomain.ItemOutcome) directorydomain.ItemResult {
	return directorydomain.ItemResult{Kind: directorydomain.KindGroup, ExternalID: item.ExternalID, Outcome: outcome}
}

func groupFailed(item directorydomain.GroupItem, code string) directorydomain.ItemResult {
	return directorydomain.ItemResult{Kind: directorydomain.KindGroup, ExternalID: item.ExternalID, Outcome: directorydomain.OutcomeFailed, Error: code}
}
