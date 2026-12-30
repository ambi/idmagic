package usecases

// Group CSV の受入境界。export → preview → apply を 1 本の経路として通し、
// 往復不変条件 (REQ-IDMANAGEMENT-027)、不変な membership_type と source guard
// (REQ-IDMANAGEMENT-026)、明示的な行操作による削除 (REQ-IDMANAGEMENT-028) を
// 「呼び出し元が観測するもの」と「拒否が触れなかったもの」の両方で確かめる。

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	idmtestcontract "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_contract"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/tenancy"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func groupImportContext() context.Context {
	return tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: pgstore.ID("acme")}, "", "")
}

type groupImportFixture struct {
	ctx       context.Context
	groupRepo *pgstore.GroupRepository
	userRepo  *pgstore.UserRepository
	artifacts *pgstore.CSVArtifactStore
	committer *recordingGroupImportCommitter
	plan      GroupImportPlanDeps
	apply     GroupImportApplyDeps
	events    []spec.DomainEvent
	now       time.Time
}

func newGroupImportFixture(t *testing.T) *groupImportFixture {
	t.Helper()
	f := &groupImportFixture{
		ctx:       groupImportContext(),
		groupRepo: pgstore.NewGroupRepository(t),
		userRepo:  pgstore.NewUserRepository(t),
		artifacts: pgstore.NewCSVArtifactStore(t),
		now:       time.Date(2026, 8, 29, 9, 0, 0, 0, time.UTC),
	}
	f.committer = &recordingGroupImportCommitter{inner: testGroupImportRowCommitter(t)}
	// 所有権ガードを省くと計画器は fail-closed に全行を拒否する。既定では
	// 「どの Group も外部管理でない」ガードを配線し、拒否を見たいテストだけが
	// 差し替える。
	f.plan = GroupImportPlanDeps{
		GroupRepo: f.groupRepo, OwnershipGuard: groupSourceGuardStub{},
		GroupSchemaReader: groupAttributeSchemaStub{}, RoleDefinitions: idmtestcontract.CommonDefinedRoles(),
	}
	f.apply = GroupImportApplyDeps{Plan: f.plan, Committer: f.committer, Emit: func(event spec.DomainEvent) error {
		f.events = append(f.events, event)
		return nil
	}}
	return f
}

// groupAttributeSchemaStub はテナントが 1 個のカスタム属性を定義している状態を表す。
type groupAttributeSchemaStub struct{ err error }

func (s groupAttributeSchemaStub) EffectiveGroupAttributeDefs(context.Context, string) ([]groupdomain.GroupAttributeDef, error) {
	return []groupdomain.GroupAttributeDef{{Key: "cost_center", Type: idmdomain.AttributeTypeString}}, s.err
}

// recordingGroupImportCommitter は確定ポートへ渡った変更集合を記録する。メモリ
// リポジトリの Delete は membership を自前で落とすため、cascade を「リポジトリを
// 読み戻す」だけでは観測できない。行が運ぶ完全な書き込み集合そのものを見る。
type recordingGroupImportCommitter struct {
	inner     groupports.GroupImportRowCommitter
	mutations []groupports.GroupImportRowMutation
}

func (c *recordingGroupImportCommitter) CommitGroupImportRow(ctx context.Context, mutation groupports.GroupImportRowMutation) error {
	c.mutations = append(c.mutations, mutation)
	return c.inner.CommitGroupImportRow(ctx, mutation)
}

func (f *groupImportFixture) seedGroup(t *testing.T, id, name string, membership groupdomain.GroupMembershipType, roles ...string) *groupdomain.Group {
	t.Helper()
	group := &groupdomain.Group{
		ID: pgstore.ID(id), TenantID: pgstore.ID("acme"), Name: name, Roles: roles,
		MembershipType: membership, CreatedAt: f.now, UpdatedAt: f.now,
	}
	if err := testing_put.Group(f.ctx, f.groupRepo, group); err != nil {
		t.Fatalf("seed group %q: %v", name, err)
	}
	return group
}

func (f *groupImportFixture) seedMember(t *testing.T, groupID, userID string) {
	t.Helper()
	user := &userdomain.User{
		ID: pgstore.ID(userID), TenantID: pgstore.ID("acme"), PreferredUsername: userID, PasswordHash: "hash",
		Roles: []string{}, CreatedAt: f.now, UpdatedAt: f.now,
	}
	if err := f.userRepo.Create(f.ctx, user); err != nil {
		t.Fatalf("seed user %q: %v", userID, err)
	}
	if _, err := f.groupRepo.AddMember(f.ctx, &groupdomain.GroupMember{
		GroupID: pgstore.ID(groupID), UserID: pgstore.ID(userID), Source: groupdomain.MembershipSourceManual, CreatedAt: f.now,
	}); err != nil {
		t.Fatalf("seed member %q: %v", userID, err)
	}
}

func (f *groupImportFixture) exportCSV(t *testing.T) string {
	t.Helper()
	deps := GroupCSVExportDeps{
		GroupRepo: f.groupRepo, SchemaReader: groupAttributeSchemaStub{}, Artifacts: f.artifacts,
	}
	schema, err := groupdomain.NewGroupCSVSchema([]groupdomain.GroupAttributeDef{
		{Key: "cost_center", Type: idmdomain.AttributeTypeString},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := ExportGroupCSV(f.ctx, deps, schema.ColumnKeys(), idmdomain.DefaultCSVTransferPolicy(), time.Now().UTC())
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	reader, _, err := f.artifacts.OpenCSVArtifact(f.ctx, pgstore.ID("acme"), result.Artifact.Ref)
	if err != nil {
		t.Fatalf("open artifact: %v", err)
	}
	defer func() { _ = reader.Close() }()
	var out bytes.Buffer
	if _, err := io.Copy(&out, reader); err != nil {
		t.Fatalf("read artifact: %v", err)
	}
	return out.String()
}

func (f *groupImportFixture) preview(t *testing.T, document string) (GroupImportPlanSummary, []groupdomain.GroupImportRowPlan) {
	t.Helper()
	var rows []groupdomain.GroupImportRowPlan
	summary, err := PlanGroupImport(f.ctx, f.plan, strings.NewReader(document), idmdomain.DefaultCSVTransferPolicy(),
		func(row groupdomain.GroupImportRowPlan) error { rows = append(rows, row); return nil })
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	return summary, rows
}

func (f *groupImportFixture) applyCSV(t *testing.T, document string) GroupImportPlanSummary {
	t.Helper()
	summary, err := ApplyGroupImport(f.ctx, f.apply, strings.NewReader(document), idmdomain.DefaultCSVTransferPolicy(),
		"operator", f.now.Add(time.Hour), nil)
	if err != nil {
		t.Fatalf("apply: %v", err)
	}
	return summary
}

func rowByNumber(t *testing.T, rows []groupdomain.GroupImportRowPlan, number int) groupdomain.GroupImportRowPlan {
	t.Helper()
	for _, row := range rows {
		if row.Row == number {
			return row
		}
	}
	t.Fatalf("row %d is absent from the plan", number)
	return groupdomain.GroupImportRowPlan{}
}

// 値には数式の引き金と引用符を混ぜてある。可逆な数式安全変換と RFC 4180 の引用を
// 経ても差分にならないことが、027-02 の言う `decode(encode(value)) == value` の
// エクスポート経路での姿である。
//
//spec:covers EX-IDMANAGEMENT-027-01, EX-IDMANAGEMENT-027-02: 無編集のエクスポートが全行 unchanged で往復すること、危険な先頭文字と引用符を含む値も差分にならないこと。
func TestGroupImportUneditedExportRoundTripsAsUnchanged(t *testing.T) {
	f := newGroupImportFixture(t)
	// 連絡先とカスタム属性を持つ Group も往復の対象である。値には数式の引き金と
	// 引用符を含め、可逆な変換を経ても差分にならないことを確かめる。
	first := f.seedGroup(t, "group-1", "engineering", groupdomain.GroupMembershipManual, "catalog:read")
	email := "eng@example.test"
	center := `=SUM(A1),"quoted"`
	first.Email = &email
	first.Attributes = map[string]userdomain.AttributeValue{
		"cost_center": {Type: idmdomain.AttributeTypeString, String: &center},
	}
	if err := testing_put.Group(f.ctx, f.groupRepo, first); err != nil {
		t.Fatal(err)
	}
	f.seedGroup(t, "group-2", "sales", groupdomain.GroupMembershipManual, "invoice:read")

	document := f.exportCSV(t)
	if !strings.Contains(document, "custom:cost_center") || !strings.Contains(document, "email") {
		t.Fatalf("export header must carry email and the custom column: %q", document)
	}
	header, _, _ := strings.Cut(document, "\n")
	if !strings.Contains(header, "lifecycle_action") {
		t.Fatalf("export header %q must carry lifecycle_action so the round trip is complete", header)
	}
	for _, line := range strings.Split(strings.TrimSpace(document), "\n")[1:] {
		if !strings.HasSuffix(line, ",,,") && strings.Contains(line, ",delete,") {
			t.Fatalf("export row %q must leave lifecycle_action empty", line)
		}
	}

	summary, rows := f.preview(t, document)
	if summary.TotalRows != 2 || summary.UnchangedRows != 2 {
		t.Fatalf("summary = %+v, want 2 rows all unchanged", summary)
	}
	for _, row := range rows {
		if row.Action != groupdomain.GroupImportUnchanged {
			t.Fatalf("row %d action = %q, want unchanged", row.Row, row.Action)
		}
	}
}

// 具体例は `membership_type`、ロール、メンバーシップのいずれも変わらないと言う。
// 3 つとも読む。行が拒否されても同じ行のロールだけ書いてしまう実装がありうる。
//
//spec:covers EX-IDMANAGEMENT-026-07: 既存 Group の membership_type を変える行が immutable_membership_type で rejected になり、membership_type もロールもメンバーシップも変わらないこと。
func TestGroupImportRefusesMembershipTypeChangeAndLeavesTheGroupUntouched(t *testing.T) {
	f := newGroupImportFixture(t)
	f.seedGroup(t, "group-1", "engineering", groupdomain.GroupMembershipManual, "catalog:read")
	f.seedMember(t, "group-1", "alice")

	document := "id,name,roles,membership_type\n" + pgstore.ID("group-1") + ",engineering,catalog:read|invoice:read,dynamic\n"
	summary, rows := f.preview(t, document)
	if summary.RejectedRows != 1 {
		t.Fatalf("summary = %+v, want the row rejected", summary)
	}
	row := rowByNumber(t, rows, 2)
	if row.Error == nil || row.Error.Code != "immutable_membership_type" {
		t.Fatalf("row error = %+v, want immutable_membership_type", row.Error)
	}

	applied := f.applyCSV(t, document)
	if applied.RejectedRows != 1 || applied.UpdatedRows != 0 {
		t.Fatalf("apply summary = %+v, want the row rejected and nothing updated", applied)
	}
	after, err := f.groupRepo.FindByID(f.ctx, pgstore.ID("acme"), pgstore.ID("group-1"))
	if err != nil || after == nil {
		t.Fatalf("read back: %v", err)
	}
	if after.MembershipType.Effective() != groupdomain.GroupMembershipManual {
		t.Fatalf("membership_type = %q, want manual: the refusal must leave it untouched", after.MembershipType)
	}
	if len(after.Roles) != 1 || after.Roles[0] != "catalog:read" {
		t.Fatalf("roles = %v, want the original roles: the refusal must not apply the rest of the row", after.Roles)
	}
	// 具体例は membership も変わらないと言う。membership_type を dynamic へ倒す実装は
	// 手動の所属を捨てるので、ロールだけを見るテストでは見分けが付かない。
	members, err := f.groupRepo.ListMembersByGroup(f.ctx, pgstore.ID("acme"), pgstore.ID("group-1"))
	if err != nil || len(members) != 1 || members[0].UserID != pgstore.ID("alice") {
		t.Fatalf("memberships = %+v, %v; want the refusal to leave them alone", members, err)
	}
}

// 所有権を「判定できない」側も同じ拒否になる。読めなかったガードを「管理外」と
// 読み替える実装は、外部管理の Group を上書きしてしまう。
//
//spec:covers EX-IDMANAGEMENT-026-08: 外部の取り込み元が管理する Group と所有権を判定できない Group が fail-closed に rejected になり、値が 1 つも書き換わらないこと。
func TestGroupImportRefusesSourceManagedGroupsFailClosed(t *testing.T) {
	for name, guard := range map[string]groupSourceGuardStub{
		"source managed":       {managed: map[string]bool{pgstore.ID("group-1"): true}},
		"ownership unknowable": {err: io.ErrUnexpectedEOF},
	} {
		t.Run(name, func(t *testing.T) {
			f := newGroupImportFixture(t)
			f.seedGroup(t, "group-1", "engineering", groupdomain.GroupMembershipManual, "catalog:read")
			f.plan.OwnershipGuard = guard
			f.apply.Plan = f.plan

			document := "id,name,roles\n" + pgstore.ID("group-1") + ",engineering,catalog:read|invoice:read\n"
			applied := f.applyCSV(t, document)
			if applied.RejectedRows != 1 {
				t.Fatalf("summary = %+v, want the row rejected", applied)
			}
			after, err := f.groupRepo.FindByID(f.ctx, pgstore.ID("acme"), pgstore.ID("group-1"))
			if err != nil || after == nil {
				t.Fatalf("read back: %v", err)
			}
			if len(after.Roles) != 1 || after.Roles[0] != "catalog:read" {
				t.Fatalf("roles = %v, want the original roles untouched", after.Roles)
			}
		})
	}
}

// 削除は membership の解放と同じ 1 つの書き込み集合で確定する。同じファイルの
// create と update が巻き込まれないことも同時に読む。
//
//spec:covers EX-IDMANAGEMENT-028-01: lifecycle_action=delete の行だけが Group と membership を消し、同じファイルの create と update は影響を受けないこと。
func TestGroupImportDeletesOnlyTheRowsThatAskForIt(t *testing.T) {
	f := newGroupImportFixture(t)
	f.seedGroup(t, "group-1", "engineering", groupdomain.GroupMembershipManual, "catalog:read")
	f.seedGroup(t, "group-2", "sales", groupdomain.GroupMembershipManual, "invoice:read")
	f.seedMember(t, "group-1", "alice")

	document := "id,name,roles,lifecycle_action\n" +
		pgstore.ID("group-1") + ",engineering,catalog:read,delete\n" +
		pgstore.ID("group-2") + ",sales,invoice:read|catalog:read,\n" +
		",marketing,catalog:read,\n"

	summary, rows := f.preview(t, document)
	if summary.DeletedRows != 1 || summary.DeletedMemberships != 1 {
		t.Fatalf("preview summary = %+v, want 1 deletion carrying 1 membership", summary)
	}
	if summary.UpdatedRows != 1 || summary.CreatedRows != 1 {
		t.Fatalf("preview summary = %+v, want 1 update and 1 create beside the deletion", summary)
	}
	if action := rowByNumber(t, rows, 2).Action; action != groupdomain.GroupImportDeleted {
		t.Fatalf("row 2 action = %q, want deleted", action)
	}
	if _, err := f.groupRepo.FindByID(f.ctx, pgstore.ID("acme"), pgstore.ID("group-1")); err != nil {
		t.Fatalf("preview must not touch the repository: %v", err)
	}
	if before, _ := f.groupRepo.FindByID(f.ctx, pgstore.ID("acme"), pgstore.ID("group-1")); before == nil {
		t.Fatal("preview deleted a group; a preview causes no side effects")
	}

	applied := f.applyCSV(t, document)
	if applied.DeletedRows != 1 || applied.UpdatedRows != 1 || applied.CreatedRows != 1 {
		t.Fatalf("apply summary = %+v", applied)
	}
	if gone, err := f.groupRepo.FindByID(f.ctx, pgstore.ID("acme"), pgstore.ID("group-1")); err != nil || gone != nil {
		t.Fatalf("group-1 = %+v, %v; want deleted", gone, err)
	}
	members, err := f.groupRepo.ListMembersByGroup(f.ctx, pgstore.ID("acme"), pgstore.ID("group-1"))
	if err != nil || len(members) != 0 {
		t.Fatalf("memberships = %+v, %v; want released by cascade", members, err)
	}
	// 削除は membership の解放と同じ 1 つの書き込み集合で確定する。リポジトリを
	// 読み戻すだけでは、Delete 自身の後始末と cascade を区別できない。
	var deletion *groupports.GroupImportRowMutation
	for i, mutation := range f.committer.mutations {
		if mutation.Delete {
			deletion = &f.committer.mutations[i]
		}
	}
	if deletion == nil {
		t.Fatal("no delete mutation reached the commit boundary")
	}
	if len(deletion.RemovedMemberships) != 1 || deletion.RemovedMemberships[0] != pgstore.ID("alice") {
		t.Fatalf("removed memberships = %v, want [alice] released in the same transaction", deletion.RemovedMemberships)
	}
	if !deletion.ReleasesGroupQuota || deletion.AuditEventType != "GroupDeleted" {
		t.Fatalf("delete mutation = %+v, want the quota release and the audit record in the same write set", deletion)
	}
	kept, err := f.groupRepo.FindByID(f.ctx, pgstore.ID("acme"), pgstore.ID("group-2"))
	if err != nil || kept == nil || len(kept.Roles) != 2 {
		t.Fatalf("group-2 = %+v, %v; want the update applied beside the deletion", kept, err)
	}
	all, err := f.groupRepo.ListAll(f.ctx, pgstore.ID("acme"))
	if err != nil || len(all) != 2 {
		t.Fatalf("groups = %+v, %v; want sales and marketing", all, err)
	}
}

// 3 つの拒否を 1 本のファイルで並べる。どれも Group を作らず消さないことまで読む。
//
//spec:covers EX-IDMANAGEMENT-028-02, EX-IDMANAGEMENT-028-03, EX-IDMANAGEMENT-028-04: delete 以外の lifecycle_action、差分を伴う delete 行、既存の Group を指さない delete 行が、それぞれ安定コードで rejected になり Group を作らず消さないこと。
func TestGroupImportRefusesConflictingAndUnresolvableDeletions(t *testing.T) {
	f := newGroupImportFixture(t)
	f.seedGroup(t, "group-1", "engineering", groupdomain.GroupMembershipManual, "catalog:read")
	f.seedGroup(t, "group-2", "sales", groupdomain.GroupMembershipManual, "invoice:read")

	document := "id,name,roles,lifecycle_action\n" +
		pgstore.ID("group-1") + ",engineering,catalog:read|invoice:read,delete\n" +
		",ghost,catalog:read,delete\n" +
		pgstore.ID("group-2") + ",sales,invoice:read,purge\n"

	_, rows := f.preview(t, document)
	for number, want := range map[int]idmdomain.CSVErrorCode{
		2: "conflicting_lifecycle_action",
		3: "target_not_found",
		4: "invalid_lifecycle_action",
	} {
		row := rowByNumber(t, rows, number)
		if row.Action != groupdomain.GroupImportRejected || row.Error == nil || row.Error.Code != want {
			t.Fatalf("row %d = %+v, want rejected with %q", number, row, want)
		}
	}

	f.applyCSV(t, document)
	survivor, err := f.groupRepo.FindByID(f.ctx, pgstore.ID("acme"), pgstore.ID("group-1"))
	if err != nil || survivor == nil {
		t.Fatalf("group-1 = %+v, %v; a refused deletion must leave the group", survivor, err)
	}
	if len(survivor.Roles) != 1 {
		t.Fatalf("roles = %v; a refused row must not apply its update either", survivor.Roles)
	}
	all, err := f.groupRepo.ListAll(f.ctx, pgstore.ID("acme"))
	if err != nil || len(all) != 2 {
		t.Fatalf("groups = %+v, %v; an unresolvable delete must not create one", all, err)
	}
}

type groupSourceGuardStub struct {
	managed map[string]bool
	err     error
}

func (g groupSourceGuardStub) SourceManagedGroupIDs(_ context.Context, _ string, groupIDs []string) (map[string]bool, error) {
	if g.err != nil {
		return nil, g.err
	}
	out := make(map[string]bool, len(groupIDs))
	for _, id := range groupIDs {
		out[id] = g.managed[id]
	}
	return out, nil
}

// 往復の保証を、小さな移行単位を超える規模で確かめる。少数の Group では、
// ページングの継ぎ目で行を落とす実装が通ってしまう。
//
//spec:covers EX-IDMANAGEMENT-027-01: 10,000 Group を全 import 互換列でエクスポートし、無編集のまま preview すると全行 unchanged になること。
func TestGroupImportTenThousandGroupsRoundTripAsUnchanged(t *testing.T) {
	f := newGroupImportFixture(t)
	first := f.seedGroup(t, "group-00000", "team-00000", groupdomain.GroupMembershipManual, "catalog:read", "invoice:read")
	if _, err := pgstore.DB(t).Exec(f.ctx, `INSERT INTO groups (id,tenant_id,name,description,email,attributes,roles,membership_type,created_at,updated_at,name_key,upstream_managed,role_delegation,member_type)
		SELECT gen_random_uuid(),tenant_id,'team-'||lpad(n::text,5,'0'),description,email,attributes,roles,membership_type,created_at,updated_at,'team-'||lpad(n::text,5,'0'),upstream_managed,role_delegation,member_type
		FROM groups, generate_series(1,9999) n WHERE id = $1`, first.ID); err != nil {
		t.Fatal(err)
	}

	document := f.exportCSV(t)
	policy := idmdomain.DefaultCSVTransferPolicy()
	if len(document) >= policy.MaxBytes {
		t.Fatalf("export bytes=%d exceeds the effective policy=%d", len(document), policy.MaxBytes)
	}

	summary, err := PlanGroupImport(f.ctx, f.plan, strings.NewReader(document), policy, nil)
	if err != nil {
		t.Fatal(err)
	}
	if summary.TotalRows != 10_000 || summary.UnchangedRows != 10_000 {
		t.Fatalf("summary = %+v, want 10000 rows all unchanged", summary)
	}
	if summary.DeletedRows != 0 || summary.DeletedMemberships != 0 {
		t.Fatalf("summary = %+v, an unedited round trip must delete nothing", summary)
	}
}

//spec:covers REQ-TENANCY-013: CSV の適用で groups の Hard Quota に拒否された行ごとに、テナントと groups を載せた QuotaExceeded を一件ずつ発行し、その行を apply_failed にして Group を作らず、使用量を上限のままにすること。
func TestApplyGroupImportEmitsQuotaExceededForEachRowRefusedByTheGroupsQuota(t *testing.T) {
	f := newGroupImportFixture(t)
	quota := tenancy.NewQuotaRepository(pgstore.DB(t))
	limit := 1
	if err := quota.SetQuota(f.ctx, pgstore.ID("acme"), &tenancydomain.TenantQuota{Groups: &limit}); err != nil {
		t.Fatal(err)
	}
	f.apply.Committer = testGroupImportRowCommitter(t)

	var rows []groupdomain.GroupImportRowPlan
	summary, err := ApplyGroupImport(f.ctx, f.apply, strings.NewReader("name\nalpha\nbeta\ngamma\n"), idmdomain.DefaultCSVTransferPolicy(),
		"operator", f.now, func(row groupdomain.GroupImportRowPlan) error { rows = append(rows, row); return nil })
	if err != nil {
		t.Fatal(err)
	}
	if summary.CreatedRows != 1 || summary.RejectedRows != 2 {
		t.Fatalf("summary=%+v rows=%+v", summary, rows)
	}
	for _, row := range rows[1:] {
		if row.Error == nil || row.Error.Code != "apply_failed" {
			t.Fatalf("refused row=%+v, want apply_failed", row)
		}
	}
	if groups := f.groupSnapshot(t); len(groups) != 1 {
		t.Fatalf("groups=%v, want only the row within the quota", groups)
	}
	if len(f.events) != 2 {
		t.Fatalf("events=%+v, want one QuotaExceeded per refused row", f.events)
	}
	for _, event := range f.events {
		refused, ok := event.(*tenancydomain.QuotaExceeded)
		if !ok || refused.TenantID != pgstore.ID("acme") || refused.Resource != tenancydomain.ResourceGroups || !refused.HardLimit || refused.At.IsZero() {
			t.Fatalf("event=%+v, want a groups Hard Quota refusal of acme", event)
		}
	}
	usage, err := quota.GetUsage(f.ctx, pgstore.ID("acme"))
	if err != nil || usage.Groups != 1 {
		t.Fatalf("usage=%+v err=%v, want groups=1", usage, err)
	}
}
