package usecases

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

type importTestHasher struct{ err error }

func (h importTestHasher) Hash(string) (string, error)         { return "import-password-hash", h.err }
func (h importTestHasher) Verify(string, string) (bool, error) { return false, nil }

type importRowCommitter struct {
	mutations    []userports.UserImportRowMutation
	failUsername string
}

func (c *importRowCommitter) CommitUserImportRow(_ context.Context, mutation userports.UserImportRowMutation) (*userdomain.User, error) {
	if mutation.After.PreferredUsername == c.failUsername {
		return nil, errors.New("commit failed")
	}
	c.mutations = append(c.mutations, mutation)
	return mutation.After, nil
}

func applyUserImportForTest(
	ctx context.Context,
	deps UserImportApplyDeps,
	input string,
) (userdomain.UserImportPlanSummary, []userdomain.UserImportRowPlan, error) {
	var rows []userdomain.UserImportRowPlan
	summary, err := ApplyUserImport(ctx, deps, strings.NewReader(input), idmdomain.DefaultCSVTransferPolicy(), "admin", time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC), func(row userdomain.UserImportRowPlan) error {
		rows = append(rows, row)
		return nil
	})
	return summary, rows, err
}

// 失敗した行は確定境界へ 1 度も渡らない。**行の一部だけが残る形を落とすのが
// この具体例である。** 確定の回数だけでなく、失敗した行の対象を読み直して
// プロフィールもロールも必須操作もカスタム属性も動いていないことを見る。
//
//spec:covers EX-IDMANAGEMENT-004-08: 1 行の確定が途中で失敗したとき、その行のプロフィール・ロール・必須操作・カスタム属性が一部も保存されず、他の有効な行は適用され続けること。
func TestApplyUserImportCommitsEachRowAtomicallyAndContinuesAfterFailure(t *testing.T) {
	repo := pgstore.NewUserRepository(t)
	repo.Seed(importPlannerUser(pgstore.ID("user-alice"), "alice"))
	repo.Seed(importPlannerUser(pgstore.ID("user-bob"), "bob"))
	committer := &importRowCommitter{failUsername: "bob"}
	deps := UserImportApplyDeps{
		Plan:           importPlannerDeps(repo, perUserImportOwnershipGuard{}),
		Committer:      committer,
		PasswordHasher: importTestHasher{},
		Emit:           discardImportEvents,
	}
	csv := "id,email,roles,required_actions,attr:department\n" +
		pgstore.ID("user-alice") + ",new-alice@example.com,admin|support,verify_email,Engineering\n" +
		pgstore.ID("user-bob") + ",new-bob@example.com,admin,update_password,Sales\n"

	summary, rows, err := applyUserImportForTest(importPlannerContext(), deps, csv)
	if err != nil {
		t.Fatal(err)
	}
	if summary.UpdatedRows != 1 || summary.RejectedRows != 1 || len(rows) != 2 {
		t.Fatalf("summary=%+v rows=%+v", summary, rows)
	}
	if rows[1].Error == nil || rows[1].Error.Code != "apply_failed" {
		t.Fatalf("failed row=%+v", rows[1])
	}
	if len(committer.mutations) != 1 {
		t.Fatalf("commits=%d, want 1", len(committer.mutations))
	}
	mutation := committer.mutations[0]
	if mutation.Before == nil || mutation.Before.ID != pgstore.ID("user-alice") || mutation.After.ID != pgstore.ID("user-alice") {
		t.Fatalf("mutation identity=%+v", mutation)
	}
	if mutation.After.Email == nil || *mutation.After.Email != "new-alice@example.com" ||
		len(mutation.After.Roles) != 2 || len(mutation.After.Lifecycle.RequiredActions) != 1 {
		t.Fatalf("after=%+v", mutation.After)
	}
	if got := mutation.After.Attributes["department"].String; got == nil || *got != "Engineering" {
		t.Fatalf("department=%+v", got)
	}
	if mutation.ActorUserID != "admin" || mutation.AuditEventType != "UserUpdated" || mutation.Now.IsZero() {
		t.Fatalf("audit metadata=%+v", mutation)
	}
	// 失敗した行は不可分である。4 つの書き込み先のどれにも痕跡が残ってはいけない。
	bob, err := repo.FindBySub(importPlannerContext(), pgstore.ID("user-bob"))
	if err != nil || bob == nil {
		t.Fatalf("FindBySub=(%+v,%v)", bob, err)
	}
	if bob.Email == nil || *bob.Email != "bob@example.com" {
		t.Fatalf("失敗した行の email が保存された: %v", bob.Email)
	}
	if len(bob.Roles) != 1 || bob.Roles[0] != "support" {
		t.Fatalf("失敗した行の roles が保存された: %v", bob.Roles)
	}
	if len(bob.Lifecycle.RequiredActions) != 0 {
		t.Fatalf("失敗した行の required_actions が保存された: %v", bob.Lifecycle.RequiredActions)
	}
	if got := bob.Attributes["department"].String; got == nil || *got != "Old" {
		t.Fatalf("失敗した行のカスタム属性が保存された: %+v", got)
	}
}

func TestApplyUserImportCreateIncludesCredentialHistoryRequiredActionAndQuotaInOneCommit(t *testing.T) {
	repo := pgstore.NewUserRepository(t)
	committer := &importRowCommitter{}
	deps := UserImportApplyDeps{
		Plan:           importPlannerDeps(repo, perUserImportOwnershipGuard{}),
		Committer:      committer,
		PasswordHasher: importTestHasher{},
		Emit:           discardImportEvents,
	}

	summary, rows, err := applyUserImportForTest(importPlannerContext(), deps, "preferred_username,email\nalice,alice@example.com\n")
	if err != nil {
		t.Fatal(err)
	}
	if summary.CreatedRows != 1 || len(rows) != 1 || len(committer.mutations) != 1 {
		t.Fatalf("summary=%+v rows=%+v commits=%d", summary, rows, len(committer.mutations))
	}
	mutation := committer.mutations[0]
	if mutation.Before != nil || mutation.After.ID == "" || mutation.After.PasswordHash != "import-password-hash" {
		t.Fatalf("create mutation=%+v", mutation)
	}
	if mutation.PasswordHistoryHash != mutation.After.PasswordHash || !mutation.ConsumesUserQuota {
		t.Fatalf("credential/quota metadata=%+v", mutation)
	}
	if !containsRequiredAction(mutation.After.Lifecycle.RequiredActions, idmdomain.RequiredActionUpdatePassword) {
		t.Fatalf("required actions=%v", mutation.After.Lifecycle.RequiredActions)
	}
	if mutation.AuditEventType != "UserCreated" {
		t.Fatalf("audit event=%q", mutation.AuditEventType)
	}
}

//spec:covers REQ-IDMANAGEMENT-004, REQ-IDMANAGEMENT-089: CSV の適用が、作成、更新、変更なしの各行の User を確定後に動的グループの規則で評価し、規則に一致する User だけを所属させること。
func TestApplyUserImportEvaluatesDynamicGroups(t *testing.T) {
	ctx := importPlannerContext()
	repo := pgstore.NewUserRepository(t)
	unchanged := importPlannerUser(pgstore.ID("user-uma"), "uma")
	engineering := "Engineering"
	unchanged.Attributes["department"] = userdomain.AttributeValue{Type: idmdomain.AttributeTypeString, String: &engineering}
	repo.Seed(unchanged)
	repo.Seed(importPlannerUser(pgstore.ID("user-alice"), "alice"))
	groups := importEngineeringGroup(t)
	deps := UserImportApplyDeps{
		Plan:           importPlannerDeps(repo, perUserImportOwnershipGuard{}),
		Committer:      pgstore.NewUserImportRowCommitter(t, tenancy.QuotaRepositoryInTx),
		PasswordHasher: importTestHasher{},
		Emit:           discardImportEvents,
	}
	csv := "preferred_username,attr:department\n" +
		"carol,Engineering\n" + // 作成
		"alice,Engineering\n" + // 更新
		"uma,Engineering\n" + // 変更なし
		"dave,Sales\n" // 作成するが規則に一致しない

	summary, _, err := applyUserImportForTest(ctx, deps, csv)
	if err != nil {
		t.Fatal(err)
	}
	if summary.CreatedRows != 2 || summary.UpdatedRows != 1 || summary.UnchangedRows != 1 {
		t.Fatalf("summary=%+v", summary)
	}
	members, err := groups.ListMembersByGroup(ctx, pgstore.ID("acme"), pgstore.ID("dyn-eng"))
	if err != nil {
		t.Fatal(err)
	}
	carol, err := repo.FindByUsername(ctx, pgstore.ID("acme"), "carol")
	if err != nil || carol == nil {
		t.Fatalf("carol = %+v, %v", carol, err)
	}
	got := make([]string, 0, len(members))
	for _, member := range members {
		got = append(got, member.UserID)
	}
	slices.Sort(got)
	want := []string{carol.ID, pgstore.ID("user-alice"), pgstore.ID("user-uma")}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("members=%v, want %v", got, want)
	}
}

//spec:covers REQ-IDMANAGEMENT-004, REQ-IDMANAGEMENT-122: CSV の適用が、所属を書けない行の User も変えず、再適用で両方を確定すること。
func TestApplyUserImportCommitsEachRowWithItsMemberships(t *testing.T) {
	ctx, db := importPlannerContext(), pgstore.DB(t)
	repo := pgstore.NewUserRepository(t)
	repo.Seed(importPlannerUser(pgstore.ID("user-alice"), "alice"))
	groups := importEngineeringGroup(t)
	deps := UserImportApplyDeps{
		Plan:           importPlannerDeps(repo, perUserImportOwnershipGuard{}),
		Committer:      pgstore.NewUserImportRowCommitter(t, tenancy.QuotaRepositoryInTx),
		PasswordHasher: importTestHasher{},
		Emit:           discardImportEvents,
	}
	const csv = "preferred_username,attr:department\ncarol,Engineering\nalice,Engineering\n"
	exec := func(statement string) {
		t.Helper()
		if _, err := db.Exec(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	const drop = "DROP TRIGGER IF EXISTS refuse_import_members ON group_members"
	exec("CREATE OR REPLACE FUNCTION refuse_import_members() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$")
	exec("CREATE TRIGGER refuse_import_members BEFORE INSERT ON group_members FOR EACH ROW EXECUTE FUNCTION refuse_import_members()")
	t.Cleanup(func() { _, _ = db.Exec(context.Background(), drop) })

	summary, rows, err := applyUserImportForTest(ctx, deps, csv)
	if err != nil {
		t.Fatal(err)
	}
	if summary.RejectedRows != 2 || rows[0].Error == nil || rows[0].Error.Code != "apply_failed" {
		t.Fatalf("summary=%+v rows=%+v, want two apply_failed rows", summary, rows)
	}
	if carol, err := repo.FindByUsername(ctx, pgstore.ID("acme"), "carol"); err != nil || carol != nil {
		t.Fatalf("失敗した行が User を作った: %+v err=%v", carol, err)
	}
	alice, err := repo.FindBySub(ctx, pgstore.ID("user-alice"))
	if err != nil || *alice.Attributes["department"].String != "Old" {
		t.Fatalf("失敗した行が User を変えた: %+v err=%v", alice, err)
	}
	usage, err := tenancy.NewQuotaRepository(db).GetUsage(ctx, pgstore.ID("acme"))
	if err != nil || usage.Users != 0 {
		t.Fatalf("失敗した行の後の使用量=%+v err=%v", usage, err)
	}

	exec(drop)
	if summary, _, err = applyUserImportForTest(ctx, deps, csv); err != nil || summary.CreatedRows != 1 || summary.UpdatedRows != 1 {
		t.Fatalf("再適用: summary=%+v err=%v", summary, err)
	}
	members, err := groups.ListMembersByGroup(ctx, pgstore.ID("acme"), pgstore.ID("dyn-eng"))
	if err != nil || len(members) != 2 {
		t.Fatalf("members=%+v err=%v, want 2", members, err)
	}
}

// importEngineeringGroup は、department が Engineering の User を所属させる動的グループを置く。
func importEngineeringGroup(t *testing.T) *pgstore.GroupRepository {
	t.Helper()
	ctx := importPlannerContext()
	groups := pgstore.NewGroupRepository(t)
	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	if err := groups.Create(ctx, &groupdomain.Group{
		ID: pgstore.ID("dyn-eng"), TenantID: pgstore.ID("acme"), Name: "dyn-eng", MembershipType: groupdomain.GroupMembershipDynamic, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := testing_put.DynamicRule(ctx, groups, &groupdomain.DynamicGroupRule{
		GroupID: pgstore.ID("dyn-eng"), TenantID: pgstore.ID("acme"), Expression: `user.department == "Engineering"`,
		Enabled: true, Version: 1, ReferencedAttributes: []string{"department"}, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	return groups
}

func containsRequiredAction(actions []idmdomain.RequiredAction, want idmdomain.RequiredAction) bool {
	return slices.Contains(actions, want)
}

// discardImportEvents は、発行するイベントを見ないテストの発行先である。
func discardImportEvents(spec.DomainEvent) error { return nil }

// conflictingRowCommitter は、指定したユーザー名の行の確定を unique の属性の重なりで失敗させる。
type conflictingRowCommitter struct{ username string }

func (c conflictingRowCommitter) CommitUserImportRow(_ context.Context, mutation userports.UserImportRowMutation) (*userdomain.User, error) {
	if mutation.After.PreferredUsername == c.username {
		return nil, &userports.UniqueAttributeConflictError{Key: "department"}
	}
	return mutation.After, nil
}

//spec:covers REQ-IDMANAGEMENT-004: 適用で unique の属性にほかの User の値を保存する行を、attribute_value_conflict で rejected にし、ほかの行の適用を続けること。
func TestApplyUserImportRejectsARowWhoseUniqueValueIsTaken(t *testing.T) {
	repo := pgstore.NewUserRepository(t)
	repo.Seed(importPlannerUser(pgstore.ID("user-alice"), "alice"))
	repo.Seed(importPlannerUser(pgstore.ID("user-bob"), "bob"))
	deps := UserImportApplyDeps{
		Plan:           importPlannerDeps(repo, perUserImportOwnershipGuard{}),
		Committer:      conflictingRowCommitter{username: "bob"},
		PasswordHasher: importTestHasher{},
		Emit:           discardImportEvents,
	}
	csv := "id,attr:department\n" + pgstore.ID("user-alice") + ",Engineering\n" + pgstore.ID("user-bob") + ",Engineering\n"

	summary, rows, err := applyUserImportForTest(importPlannerContext(), deps, csv)
	if err != nil {
		t.Fatal(err)
	}
	if summary.UpdatedRows != 1 || summary.RejectedRows != 1 || len(rows) != 2 {
		t.Fatalf("summary=%+v rows=%+v", summary, rows)
	}
	if rows[1].Error == nil || rows[1].Error.Code != "attribute_value_conflict" {
		t.Fatalf("conflicting row=%+v, want attribute_value_conflict", rows[1])
	}
}

//spec:covers REQ-TENANCY-013: CSV の適用で users の Hard Quota に拒否された行ごとに、テナントと users を載せた QuotaExceeded を一件ずつ発行し、その行を apply_failed にして使用量を上限のままにすること。
func TestApplyUserImportEmitsQuotaExceededForEachRowRefusedByTheUsersQuota(t *testing.T) {
	ctx := importPlannerContext()
	repo := pgstore.NewUserRepository(t)
	quota := tenancy.NewQuotaRepository(pgstore.DB(t))
	limit := 1
	if err := quota.SetQuota(ctx, pgstore.ID("acme"), &tenancydomain.TenantQuota{Users: &limit}); err != nil {
		t.Fatal(err)
	}
	var events []spec.DomainEvent
	deps := UserImportApplyDeps{
		Plan:           importPlannerDeps(repo, perUserImportOwnershipGuard{}),
		Committer:      pgstore.NewUserImportRowCommitter(t, tenancy.QuotaRepositoryInTx),
		PasswordHasher: importTestHasher{},
		Emit: func(event spec.DomainEvent) error {
			events = append(events, event)
			return nil
		},
	}
	csv := "preferred_username\ncarol\ndave\nerin\n"

	summary, rows, err := applyUserImportForTest(ctx, deps, csv)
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
	if len(events) != 2 {
		t.Fatalf("events=%+v, want one QuotaExceeded per refused row", events)
	}
	for _, event := range events {
		refused, ok := event.(*tenancydomain.QuotaExceeded)
		if !ok || refused.TenantID != pgstore.ID("acme") || refused.Resource != tenancydomain.ResourceUsers || !refused.HardLimit || refused.At.IsZero() {
			t.Fatalf("event=%+v, want a users Hard Quota refusal of acme", event)
		}
	}
	usage, err := quota.GetUsage(ctx, pgstore.ID("acme"))
	if err != nil || usage.Users != 1 {
		t.Fatalf("usage=%+v err=%v, want users=1", usage, err)
	}
}
