package sourcing_test

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

func person(externalID, username string) item {
	return item{"external_id": externalID, "preferred_username": username}
}

func adGroup(externalID, name string, members ...string) item {
	return item{"external_id": externalID, "name": name, "members": members}
}

func (h *ingestion) sendGroupBatch(c *connector, runID, batchID string, items ...item) *http.Response {
	h.t.Helper()
	return h.do(request{
		method: http.MethodPost, path: "/directory-connector/v1/ingestion-runs/" + runID + "/group-batches",
		body: map[string]any{"batch_id": batchID, "items": items}, connector: c,
	}).Result()
}

// applyGroups は Group のバッチを送り、項目ごとの結果を返す。
func (h *ingestion) applyGroups(c *connector, runID, batchID string, items ...item) []result {
	h.t.Helper()
	rec := h.do(request{
		method: http.MethodPost, path: "/directory-connector/v1/ingestion-runs/" + runID + "/group-batches",
		body: map[string]any{"batch_id": batchID, "items": items}, connector: c,
	})
	expectStatus(h.t, rec, http.StatusOK, "")
	return decodeBody[struct {
		Results []result `json:"results"`
	}](h.t, rec).Results
}

// group は既定のテナントの名前の Group を返す。なければ nil を返す。
func (h *ingestion) group(name string) *groupdomain.Group {
	h.t.Helper()
	groups, err := h.identity.GroupRepo.ListAll(context.Background(), tenancydomain.DefaultTenantID)
	if err != nil {
		h.t.Fatal(err)
	}
	for _, g := range groups {
		if g.Name == name {
			return g
		}
	}
	return nil
}

// members は Group のメンバーのユーザー名を並べて返す。
func (h *ingestion) members(groupID string) []string {
	h.t.Helper()
	members, err := h.identity.GroupRepo.ListMembersByGroup(context.Background(), tenancydomain.DefaultTenantID, groupID)
	if err != nil {
		h.t.Fatal(err)
	}
	names := []string{}
	for _, m := range members {
		user, err := h.identity.UserRepo.FindBySub(context.Background(), m.UserID)
		if err != nil || user == nil {
			h.t.Fatalf("member %s: %v", m.UserID, err)
		}
		names = append(names, user.PreferredUsername)
	}
	slices.Sort(names)
	return names
}

func (h *ingestion) localGroup(name string, memberIDs ...string) *groupdomain.Group {
	h.t.Helper()
	now := time.Now()
	group := &groupdomain.Group{ID: rows.ID("local-" + name), TenantID: tenancydomain.DefaultTenantID, Name: name, Roles: []string{}, CreatedAt: now, UpdatedAt: now}
	if err := testing_put.Group(context.Background(), h.identity.GroupRepo, group); err != nil {
		h.t.Fatal(err)
	}
	for _, id := range memberIDs {
		if _, err := h.identity.GroupRepo.AddMember(context.Background(), &groupdomain.GroupMember{GroupID: group.ID, UserID: id, Source: groupdomain.MembershipSourceManual, CreatedAt: now}); err != nil {
			h.t.Fatal(err)
		}
	}
	return group
}

func (h *ingestion) allowEveryDeletion(c *connector) {
	h.t.Helper()
	expectStatus(h.t, h.do(request{
		method: http.MethodPut, path: "/api/admin/v1/directory-connectors/" + c.id + "/deletion-thresholds", admin: "admin",
		body: map[string]any{"accidental_deletion_count_threshold": 500, "accidental_deletion_percent_threshold": 100},
	}), http.StatusOK, "")
}

// 名前で既存の Group に結び付けず、対応のない ID のメンバーを無視する。
//
//spec:covers REQ-SOURCING-030: 外部の不変 ID で上流管理の Group を作り、改名し、この Connector の User だけを所属に加え、
func TestDirectoryGroupBatchesCorrelateByExternalID(t *testing.T) {
	h := newIngestion(t)
	ad := h.enrolled()
	run := h.startRun(ad, "full")
	h.apply(ad, run, "u1", person("guid-a", "alice"), person("guid-b", "bob"))

	expectResults(t, h.applyGroups(ad, run, "g1", adGroup("guid-sales", "Sales", "guid-a", "guid-b", "guid-unknown")),
		result{"guid-sales", "created", ""})
	sales := h.group("Sales")
	if sales == nil || !sales.UpstreamManaged {
		t.Fatalf("created group = %+v, want an upstream-managed group", sales)
	}
	if got := h.members(sales.ID); !slices.Equal(got, []string{"alice", "bob"}) {
		t.Fatalf("members = %v, want the connector's users only", got)
	}
	if h.eventCount("GroupCreated") != 1 || h.eventCount("GroupMemberAdded") != 2 {
		t.Fatalf("events GroupCreated=%d GroupMemberAdded=%d", h.eventCount("GroupCreated"), h.eventCount("GroupMemberAdded"))
	}
	expectStatus(t, h.complete(ad, run, 3), http.StatusOK, "")

	next := h.startRun(ad, "incremental")
	expectResults(t, h.applyGroups(ad, next, "g1", adGroup("guid-sales", " Sales EMEA ", "guid-a", "guid-b")),
		result{"guid-sales", "updated", ""})
	if renamed := h.group("Sales EMEA"); renamed == nil || renamed.ID != sales.ID {
		t.Fatalf("renamed group = %+v, want the same group under the trimmed name", renamed)
	}
	expectResults(t, h.applyGroups(ad, next, "g2", adGroup("guid-sales", "Sales EMEA", "guid-a", "guid-b")),
		result{"guid-sales", "unchanged", ""})

	// 別の Connector は同じ外部の不変 ID でも別の対応であり、名前の衝突として失敗する。
	other := h.enrolled()
	otherRun := h.startRun(other, "full")
	expectResults(t, h.applyGroups(other, otherRun, "g1", adGroup("guid-sales", "Sales EMEA")),
		result{"guid-sales", "failed", "group_name_conflict"})
}

//spec:covers REQ-SOURCING-030: 対応のない同じ名前の Group を結び付けず、group_name_conflict で失敗させ、実行の失敗に種類を示す。
func TestGroupItemsDoNotAdoptExistingGroupsByName(t *testing.T) {
	h := newIngestion(t)
	ad := h.enrolled()
	local := h.localGroup("Admins", rows.ID("member"))
	run := h.startRun(ad, "full")
	h.apply(ad, run, "u1", person("guid-a", "alice"))
	expectResults(t, h.applyGroups(ad, run, "g1", adGroup("guid-admins", "Admins", "guid-a")),
		result{"guid-admins", "failed", "group_name_conflict"})
	if got := h.members(local.ID); !slices.Equal(got, []string{"member"}) {
		t.Fatalf("local group members = %v, want unchanged", got)
	}
	detail := h.do(request{method: http.MethodGet, path: "/api/admin/v1/directory-connectors/" + ad.id + "/ingestion-runs/" + run, admin: "admin"})
	expectStatus(t, detail, http.StatusOK, "")
	failures := decodeBody[struct {
		Failures []struct {
			Kind, ExternalID, Error string
		} `json:"failures"`
	}](t, detail).Failures
	if len(failures) != 1 || failures[0].Kind != "group" || failures[0].Error != "group_name_conflict" {
		t.Fatalf("failures = %+v, want one group failure", failures)
	}
}

//spec:covers REQ-SOURCING-030: Group の Hard Quota を超える作成の項目は、Group と対応を作らずに quota_exceeded で失敗する。
func TestGroupItemsBeyondTheQuotaFail(t *testing.T) {
	h := newIngestion(t)
	if err := h.quotas.SetQuota(t.Context(), tenancydomain.DefaultTenantID, &tenancydomain.TenantQuota{Groups: new(1)}); err != nil {
		t.Fatal(err)
	}
	ad := h.enrolled()
	run := h.startRun(ad, "full")
	expectResults(t, h.applyGroups(ad, run, "g1", adGroup("guid-1", "One"), adGroup("guid-2", "Two")),
		result{"guid-1", "created", ""}, result{"guid-2", "failed", "quota_exceeded"})
	if h.group("Two") != nil {
		t.Fatal("an item beyond the quota created a group")
	}
}

// 管理者が消した対応の Group は作り直す。
//
//spec:covers REQ-SOURCING-030: 削除の項目は対応の Group を削除し、対応のない項目は unchanged を返し、
func TestGroupDeleteItemsRemoveTheCorrelatedGroup(t *testing.T) {
	h := newIngestion(t)
	ad := h.enrolled()
	run := h.startRun(ad, "full")
	h.applyGroups(ad, run, "g1", adGroup("guid-1", "One"), adGroup("guid-2", "Two"))
	expectResults(t, h.applyGroups(ad, run, "g2",
		item{"external_id": "guid-1", "deleted": true}, item{"external_id": "guid-none", "deleted": true}),
		result{"guid-1", "deleted", ""}, result{"guid-none", "unchanged", ""})
	if h.group("One") != nil {
		t.Fatal("the deleted group still exists")
	}
	if err := h.identity.GroupRepo.Delete(context.Background(), tenancydomain.DefaultTenantID, h.group("Two").ID); err != nil {
		t.Fatal(err)
	}
	expectResults(t, h.applyGroups(ad, run, "g3", adGroup("guid-2", "Two")), result{"guid-2", "created", ""})
	if h.group("Two") == nil {
		t.Fatal("the group deleted by an administrator was not recreated")
	}
}

//spec:covers REQ-SOURCING-030: 本文の誤りはどの項目も適用せず invalid_request で拒否する。
func TestGroupBatchesRejectMalformedItems(t *testing.T) {
	h := newIngestion(t)
	ad := h.enrolled()
	run := h.startRun(ad, "full")
	many := make([]string, 1001)
	for n := range many {
		many[n] = fmt.Sprintf("guid-%d", n)
	}
	for name, items := range map[string][]item{
		"no name":          {adGroup("guid-1", "  ")},
		"long name":        {adGroup("guid-1", string(make([]rune, 101)))},
		"duplicate member": {adGroup("guid-1", "One", "guid-a", "guid-a")},
		"empty member":     {adGroup("guid-1", "One", "")},
		"too many members": {adGroup("guid-1", "One", many[:600]...), adGroup("guid-2", "Two", many[600:]...)},
		"duplicate group":  {adGroup("guid-1", "One"), adGroup("guid-1", "One")},
	} {
		resp := h.sendGroupBatch(ad, run, "bad", items...)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s: status = %d, want 400", name, resp.StatusCode)
		}
	}
	if h.group("One") != nil {
		t.Fatal("a rejected batch created a group")
	}
}

//spec:covers REQ-SOURCING-030, REQ-SOURCING-031: 複数のバッチに分けたメンバーの和を所属とし、完了でこの Connector の User のうち送られなかった User の所属だけを外す。
func TestRunCompletionReconcilesTheMembershipOfReportedGroups(t *testing.T) {
	h := newIngestion(t)
	ad := h.enrolled()
	run := h.startRun(ad, "full")
	h.apply(ad, run, "u1", person("guid-a", "alice"), person("guid-b", "bob"), person("guid-c", "carol"))
	h.applyGroups(ad, run, "g1", adGroup("guid-sales", "Sales", "guid-a", "guid-b", "guid-c"), adGroup("guid-ops", "Ops", "guid-c"))
	expectStatus(t, h.complete(ad, run, 5), http.StatusOK, "")
	sales := h.group("Sales")
	if _, err := h.identity.GroupRepo.AddMember(context.Background(), &groupdomain.GroupMember{GroupID: sales.ID, UserID: rows.ID("member"), Source: groupdomain.MembershipSourceManual, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}

	next := h.startRun(ad, "incremental")
	h.applyGroups(ad, next, "g1", adGroup("guid-sales", "Sales", "guid-a"))
	h.applyGroups(ad, next, "g2", adGroup("guid-sales", "Sales", "guid-b"))
	if got := h.members(sales.ID); !slices.Equal(got, []string{"alice", "bob", "carol", "member"}) {
		t.Fatalf("members before completion = %v, want no removal yet", got)
	}
	expectStatus(t, h.complete(ad, next, 2), http.StatusOK, "")
	if got := h.members(sales.ID); !slices.Equal(got, []string{"alice", "bob", "member"}) {
		t.Fatalf("members = %v, want carol removed and the manual member kept", got)
	}
	if got := h.members(h.group("Ops").ID); !slices.Equal(got, []string{"carol"}) {
		t.Fatalf("a group absent from the incremental run changed: %v", got)
	}
	if h.group("Ops") == nil {
		t.Fatal("an incremental run deleted a group")
	}
}

//spec:covers REQ-SOURCING-031, REQ-SOURCING-019: しきい値以内の完全な再同期の完了は、現れなかった Group を削除し、削除した数を実行に記録する。
func TestFullResyncDeletesUnseenGroupsWithinTheThresholds(t *testing.T) {
	h := newIngestion(t)
	ad := h.enrolled()
	h.allowEveryDeletion(ad)
	run := h.startRun(ad, "full")
	h.applyGroups(ad, run, "g1", adGroup("guid-1", "One"), adGroup("guid-2", "Two"))
	expectStatus(t, h.complete(ad, run, 2), http.StatusOK, "")

	next := h.startRun(ad, "full")
	h.applyGroups(ad, next, "g1", adGroup("guid-1", "One"))
	expectStatus(t, h.complete(ad, next, 1), http.StatusOK, "")
	if h.group("Two") != nil || h.group("One") == nil {
		t.Fatal("full resync did not delete exactly the unseen group")
	}
	detail := h.do(request{method: http.MethodGet, path: "/api/admin/v1/directory-connectors/" + ad.id + "/ingestion-runs/" + next, admin: "admin"})
	if got := decodeBody[struct {
		Counts struct {
			DeletedGroups int `json:"deleted_groups"`
		} `json:"counts"`
	}](t, detail).Counts.DeletedGroups; got != 1 {
		t.Fatalf("deleted_groups = %d, want 1", got)
	}
}

//spec:covers REQ-SOURCING-031, REQ-SOURCING-019, REQ-SOURCING-021, REQ-SOURCING-022: Group の候補がしきい値を超える完全な再同期は User の候補によらず保留し、承認で Group を削除し、破棄で残す。
func TestGroupDeletionBeyondTheThresholdIsHeld(t *testing.T) {
	for _, approve := range []bool{true, false} {
		t.Run(strconv.FormatBool(approve), func(t *testing.T) {
			h := newIngestion(t)
			ad := h.enrolled()
			run := h.startRun(ad, "full")
			h.apply(ad, run, "u1", person("guid-a", "alice"))
			h.applyGroups(ad, run, "g1", adGroup("guid-1", "One"), adGroup("guid-2", "Two"))
			expectStatus(t, h.complete(ad, run, 3), http.StatusOK, "")
			two := h.group("Two")

			next := h.startRun(ad, "full")
			h.apply(ad, next, "u1", person("guid-a", "alice"))
			h.applyGroups(ad, next, "g1", adGroup("guid-1", "One"))
			held := h.complete(ad, next, 2)
			expectStatus(t, held, http.StatusOK, "")
			protection := decodeBody[struct {
				Status     string `json:"status"`
				Protection struct {
					CandidateCount      int `json:"candidate_count"`
					GroupCandidateCount int `json:"group_candidate_count"`
					GroupCount          int `json:"group_count"`
				} `json:"protection"`
			}](t, held)
			if protection.Status != "awaiting_approval" || protection.Protection.CandidateCount != 0 || protection.Protection.GroupCandidateCount != 1 || protection.Protection.GroupCount != 2 {
				t.Fatalf("held run = %+v", protection)
			}
			if h.group("Two") == nil {
				t.Fatal("a held run deleted a group")
			}
			base := "/api/admin/v1/directory-connectors/" + ad.id + "/ingestion-runs/" + next
			candidates := h.do(request{method: http.MethodGet, path: base + "/candidates", admin: "admin"})
			expectStatus(t, candidates, http.StatusOK, "")
			listed := decodeBody[struct {
				Candidates []struct {
					Kind       string `json:"kind"`
					GroupID    string `json:"group_id"`
					UserID     string `json:"user_id"`
					ExternalID string `json:"external_id"`
				} `json:"candidates"`
				Total int `json:"total"`
			}](t, candidates)
			if listed.Total != 1 || listed.Candidates[0].Kind != "group" || listed.Candidates[0].GroupID != two.ID || listed.Candidates[0].ExternalID != "guid-2" {
				t.Fatalf("candidates = %+v", listed)
			}
			if approve {
				expectStatus(t, h.do(request{method: http.MethodPost, path: base + "/approve", admin: "admin"}), http.StatusOK, "")
				if h.group("Two") != nil {
					t.Fatal("approval did not delete the group candidate")
				}
				if h.eventCount("GroupDeleted") != 1 {
					t.Fatalf("GroupDeleted events = %d", h.eventCount("GroupDeleted"))
				}
			} else {
				expectStatus(t, h.do(request{method: http.MethodPost, path: base + "/discard", admin: "admin"}), http.StatusOK, "")
				if h.group("Two") == nil {
					t.Fatal("discarding deleted the group candidate")
				}
			}
			if h.status("alice") != idmdomain.UserStatusActive {
				t.Fatal("the decision changed an unrelated user")
			}
		})
	}
}

//spec:covers REQ-IDMANAGEMENT-026: Directory Connector が取り込んだ Group は、CSV のインポートが変更しない取り込み元の管理下の Group になる。
func TestDirectoryGroupsAreSourceManaged(t *testing.T) {
	h := newIngestion(t)
	ad := h.enrolled()
	run := h.startRun(ad, "full")
	h.applyGroups(ad, run, "g1", adGroup("guid-1", "One"))
	one, local := h.group("One"), h.localGroup("Local")
	managed, err := h.module.GroupOwnershipGuard().SourceManagedGroupIDs(context.Background(), tenancydomain.DefaultTenantID, []string{one.ID, local.ID})
	if err != nil || !managed[one.ID] || managed[local.ID] {
		t.Fatalf("SourceManagedGroupIDs = %v, %v", managed, err)
	}
}
