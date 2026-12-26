// Package testing_contract は関係タプルと認可モデルの Repository が満たすべき
// 契約を 1 か所に置く。メモリと PostgreSQL の両アダプターが同じ本体を実行し、
// 「メモリだけ通る」振る舞いの差を残さない (backend/shared/storage/testing_postgres
// と同じ、テスト補助を非テストパッケージに置く構成)。
package testing_contract

import (
	"context"
	"slices"
	"testing"

	accessdomain "github.com/ambi/idmagic/backend/accesscontrol/internal/domain"
	accessinternalports "github.com/ambi/idmagic/backend/accesscontrol/internal/ports"
)

// Fixture は 1 回の契約テストが使う Repository の組。Tenants は契約が使う
// 記号名から実際のテナント識別子への対応で、PostgreSQL 版では実在する UUID を指す。
type Fixture struct {
	Tuples  accessinternalports.RelationTupleRepository
	Tenants map[string]string
}

// Tenant は記号名に対応する実際のテナント識別子を返す。
func (f Fixture) Tenant(name string) string {
	if id, ok := f.Tenants[name]; ok {
		return id
	}
	return name
}

// NewFixture は指定した記号名のテナントが存在する状態の Repository を組み立てる。
// PostgreSQL 版は tenants 行を用意し、メモリ版は記号名をそのまま使う。
type NewFixture func(t *testing.T, tenantNames ...string) Fixture

func tuple(resourceID, relation, subjectID string) accessdomain.RelationTuple {
	return accessdomain.RelationTuple{
		Resource: accessdomain.ObjectRef{Type: "document", ID: resourceID},
		Relation: relation,
		Subject:  accessdomain.SubjectRef{Type: "user", ID: subjectID},
	}
}

// RunRelationTupleRepositoryContract は関係タプルストアの契約を検証する。
func RunRelationTupleRepositoryContract(t *testing.T, newFixture NewFixture) {
	t.Helper()

	t.Run("write is idempotent and readable by subject", func(t *testing.T) {
		f := newFixture(t, "tenant-a")
		ctx := context.Background()
		tenantA := f.Tenant("tenant-a")
		first, err := f.Tuples.Write(ctx, tenantA, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{
			tuple("d1", "viewer", "alice"),
			tuple("d1", "viewer", "bob"),
		}})
		if err != nil {
			t.Fatalf("Write returned error: %v", err)
		}
		if first.WrittenCount != 2 {
			t.Fatalf("WrittenCount = %d, want 2", first.WrittenCount)
		}
		// 同じ組の再書き込みは冪等 (件数に数えないが、バージョンは進む)。
		second, err := f.Tuples.Write(ctx, tenantA, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{
			tuple("d1", "viewer", "alice"),
		}})
		if err != nil {
			t.Fatalf("Write returned error: %v", err)
		}
		if second.WrittenCount != 0 {
			t.Fatalf("re-writing the same tuple must not count as a write, got %d", second.WrittenCount)
		}
		if second.Version <= first.Version {
			t.Fatalf("Version must advance on every write: %d -> %d", first.Version, second.Version)
		}

		subjects, err := f.Tuples.ListSubjects(ctx, tenantA, accessdomain.ObjectRef{Type: "document", ID: "d1"}, "viewer", "")
		if err != nil {
			t.Fatalf("ListSubjects returned error: %v", err)
		}
		if len(subjects) != 2 {
			t.Fatalf("ListSubjects returned %d subjects, want 2", len(subjects))
		}
	})

	t.Run("delete removes exactly the named tuple", func(t *testing.T) {
		f := newFixture(t, "tenant-a")
		ctx := context.Background()
		tenantA := f.Tenant("tenant-a")
		if _, err := f.Tuples.Write(ctx, tenantA, accessinternalports.TupleWrite{Writes: []accessdomain.RelationTuple{
			tuple("d1", "viewer", "alice"), tuple("d1", "viewer", "bob"),
		}}); err != nil {
			t.Fatalf("Write returned error: %v", err)
		}
		result, err := f.Tuples.Write(ctx, tenantA, accessinternalports.TupleWrite{Deletes: []accessdomain.RelationTuple{
			tuple("d1", "viewer", "alice"),
			// 存在しない組の削除は 0 件として扱い、失敗させない。
			tuple("d9", "viewer", "zoe"),
		}})
		if err != nil {
			t.Fatalf("Write returned error: %v", err)
		}
		if result.DeletedCount != 1 {
			t.Fatalf("DeletedCount = %d, want 1", result.DeletedCount)
		}
		subjects, err := f.Tuples.ListSubjects(ctx, tenantA, accessdomain.ObjectRef{Type: "document", ID: "d1"}, "viewer", "")
		if err != nil {
			t.Fatalf("ListSubjects returned error: %v", err)
		}
		if len(subjects) != 1 || subjects[0].ID != "bob" {
			t.Fatalf("remaining subjects = %v, want only bob", subjects)
		}
	})

	t.Run("scopes are replaced on rewrite and select the subjects", func(t *testing.T) {
		f := newFixture(t, "tenant-a")
		ctx := context.Background()
		tenantA := f.Tenant("tenant-a")
		scoped := func(subjectID string, scopes ...string) accessdomain.RelationTuple {
			assigned := tuple("d1", "viewer", subjectID)
			assigned.Scopes = scopes
			return assigned
		}
		write := func(want int, tuples ...accessdomain.RelationTuple) {
			t.Helper()
			result, err := f.Tuples.Write(ctx, tenantA, accessinternalports.TupleWrite{Writes: tuples})
			if err != nil || result.WrittenCount != want {
				t.Fatalf("Write = %+v, %v, want %d changed tuples", result, err, want)
			}
		}
		expect := func(scope string, want ...string) {
			t.Helper()
			subjects, err := f.Tuples.ListSubjects(ctx, tenantA, accessdomain.ObjectRef{Type: "document", ID: "d1"}, "viewer", scope)
			if err != nil {
				t.Fatalf("ListSubjects returned error: %v", err)
			}
			got := make([]string, 0, len(subjects))
			for _, subject := range subjects {
				got = append(got, subject.ID)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("subjects allowed %q = %v, want %v", scope, got, want)
			}
		}
		write(2, scoped("alice"), scoped("bob", "docs.read"))
		expect("docs.read", "alice", "bob")
		expect("docs.write", "alice")
		expect("", "alice")
		write(1, scoped("alice", "docs.write"), scoped("bob", "docs.read"))
		expect("docs.read", "bob")
		expect("docs.write", "alice")
		if subjects, err := f.Tuples.ListSubjects(ctx, tenantA, accessdomain.ObjectRef{Type: "document", ID: "d1"}, "viewer", ""); err != nil || len(subjects) != 0 {
			t.Fatalf("subjects allowed everything = %v, %v, want none", subjects, err)
		}
		listed, err := f.Tuples.List(ctx, tenantA, accessinternalports.RelationTupleFilter{SubjectID: "bob"}, accessinternalports.RelationTuplePage{})
		if err != nil || len(listed) != 1 || !slices.Equal(listed[0].Scopes, []string{"docs.read"}) {
			t.Fatalf("List = %+v, %v, want the scopes of bob", listed, err)
		}
		write(1, scoped("bob"))
		expect("", "bob")
	})

	// REQ-AUTHORIZATION-006: テナントをまたいでタプルが見えてはならない。
	t.Run("tuples never cross the tenant boundary", func(t *testing.T) {
		f := newFixture(t, "tenant-a", "tenant-b")
		ctx := context.Background()
		tenantA, tenantB := f.Tenant("tenant-a"), f.Tenant("tenant-b")
		if _, err := f.Tuples.Write(ctx, tenantB, accessinternalports.TupleWrite{
			Writes: []accessdomain.RelationTuple{tuple("d1", "viewer", "alice")},
		}); err != nil {
			t.Fatalf("Write returned error: %v", err)
		}
		subjects, err := f.Tuples.ListSubjects(ctx, tenantA, accessdomain.ObjectRef{Type: "document", ID: "d1"}, "viewer", "")
		if err != nil {
			t.Fatalf("ListSubjects returned error: %v", err)
		}
		if len(subjects) != 0 {
			t.Fatalf("tenant-a must not see tenant-b tuples, got %v", subjects)
		}
		version, err := f.Tuples.Version(ctx, tenantA)
		if err != nil {
			t.Fatalf("Version returned error: %v", err)
		}
		if version != 0 {
			t.Fatalf("tenant-a write version = %d, want 0", version)
		}
	})

	t.Run("filters combine relation and subject", func(t *testing.T) {
		f := newFixture(t, "tenant-a")
		ctx := context.Background()
		tenantA := f.Tenant("tenant-a")
		writes := []accessdomain.RelationTuple{
			tuple("d1", "viewer", "alice"), tuple("d1", "editor", "alice"),
			tuple("d2", "viewer", "alice"), tuple("d3", "viewer", "bob"),
		}
		if _, err := f.Tuples.Write(ctx, tenantA, accessinternalports.TupleWrite{Writes: writes}); err != nil {
			t.Fatalf("Write returned error: %v", err)
		}
		filtered, err := f.Tuples.List(ctx, tenantA, accessinternalports.RelationTupleFilter{Relation: "viewer", SubjectID: "alice"}, accessinternalports.RelationTuplePage{})
		if err != nil {
			t.Fatalf("List returned error: %v", err)
		}
		if len(filtered) != 2 {
			t.Fatalf("filtered tuples = %d, want 2", len(filtered))
		}
	})
}
