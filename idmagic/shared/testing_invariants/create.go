package testing_invariants

import (
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

// RequireCreateKeepsExisting は、保存済みの行と同じ識別子を持つ other の作成が失敗し、保存済みの行を変えないことを
// 確かめる。作成が既存の行を書き換えると、別の操作が確定した失効や無効化を取り消せる。
// other は、保存済みの値と少なくとも一つの項目で異なる有効な値とする。load は保存済みの行を読み戻す。
func RequireCreateKeepsExisting[T any](tb testing.TB, other *T, create func(*T) error, load func() (*T, error)) {
	tb.Helper()
	before, err := load()
	if err != nil || before == nil {
		tb.Fatalf("既存の %T を読み戻せない。先に保存する: (%v, %v)", other, before, err)
	}
	baseline := cloneOf(before)
	if len(testing_roundtrip.Diff(baseline, *other)) == 0 {
		tb.Fatalf("作成する %T が保存済みの値と同じで、書き換えを見つけられない", other)
	}
	created := create(other)
	after, err := load()
	if err != nil || after == nil {
		tb.Fatalf("作成の後に、既存の %T を読み戻せない: (%v, %v)", other, after, err)
	}
	if changed := testing_roundtrip.Diff(baseline, *after); len(changed) > 0 {
		tb.Fatalf("%T の作成が、既存の行を変えた:\n  %s", other, strings.Join(changed, "\n  "))
	}
	if created == nil {
		tb.Fatalf("既存の行と同じ識別子の %T の作成に成功した", other)
	}
}
