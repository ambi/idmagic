package testing_invariants_test

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

type member struct{ Role string }

type record struct {
	ID        string
	TenantID  string
	Interval  int
	RevokedAt *time.Time
	Reason    *string
	Members   []member
	Labels    map[string]string
	Note      string
}

func (r record) Validate() error {
	switch {
	case r.ID == "":
		return errors.New("id is required")
	case r.TenantID == "":
		return errors.New("tenant is required")
	case r.Interval < 0:
		return errors.New("interval must not be negative")
	case len(r.Note) > 20000:
		return errors.New("note is too long")
	case (r.RevokedAt == nil) != (r.Reason == nil):
		return errors.New("revoked_at and reason must be set together")
	}
	for _, m := range r.Members {
		if m.Role != "owner" {
			return errors.New("role is not in enum")
		}
	}
	if _, ok := r.Labels[""]; ok {
		return errors.New("label key is required")
	}
	return nil
}

func full() record {
	at, reason := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC), "admin"
	return record{
		ID: "id-1", TenantID: "tenant-1", Interval: 5, RevokedAt: &at, Reason: &reason,
		Members: []member{{Role: "owner"}}, Labels: map[string]string{"k": "v"}, Note: "note",
	}
}

type unconstrained struct{ Name string }

func (unconstrained) Validate() error { return nil }

// recorder は Fatalf の文面を受け取り、testing.T と同じくその場で呼び出し元のゴルーチンを止める。
type recorder struct {
	testing.TB
	failure string
}

func (r *recorder) Helper() {}

func (r *recorder) Fatalf(format string, args ...any) {
	r.failure = fmt.Sprintf(format, args...)
	runtime.Goexit()
}

func check[T any, P testing_invariants.Validated[T]](valid T, save func(row *T, in P) error, except ...testing_roundtrip.Exempt) string {
	row, r := valid, &recorder{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		testing_invariants.RequireRejected(r, valid,
			func(in P) error { return save(&row, in) },
			func() (P, error) { loaded := row; return &loaded, nil }, except...)
	}()
	<-done
	return r.failure
}

func guarded(row, in *record) error {
	if err := in.Validate(); err != nil {
		return fmt.Errorf("save: %w", err)
	}
	*row = *in
	return nil
}

func TestRequireRejectedAcceptsAStoreThatValidatesFirst(t *testing.T) {
	if failure := check(full(), guarded); failure != "" {
		t.Fatal(failure)
	}
}

// 保存先が違反を通す誤りを、種類ごとに見つける。
func TestRequireRejectedReportsAStoreThatLetsAViolationThrough(t *testing.T) {
	for name, tc := range map[string]struct {
		save func(row, in *record) error
		want string
	}{
		"検証しない":     {func(_, _ *record) error { return nil }, "ID: 空にする: 保存に成功した"},
		"検証の結果を捨てる": {func(_, in *record) error { _ = in.Validate(); return nil }, "RevokedAt: nil にする: 保存に成功した"},
		"検証より先に書く":  {func(row, in *record) error { *row = *in; return in.Validate() }, "保存済みの状態を変えた"},
		"別の理由で失敗する": {func(_, _ *record) error { return errors.New("already exists") }, `"already exists" で失敗した`},
		"長さを見ない": {func(row, in *record) error {
			outer := *in
			outer.Note = ""
			return guarded(row, &outer)
		}, "Note: 上限を超える長さにする の保存が、保存済みの状態を変えた"},
		"入れ子を見ない": {func(row, in *record) error {
			outer := *in
			outer.Members = nil
			return guarded(row, &outer)
		}, "Members: 空の要素だけにする の保存が、保存済みの状態を変えた"},
	} {
		t.Run(name, func(t *testing.T) {
			if failure := check(full(), tc.save); !strings.Contains(failure, tc.want) {
				t.Fatalf("failure=%q, want it to mention %q", failure, tc.want)
			}
		})
	}
}

func TestRequireRejectedRefusesAVacuousCheck(t *testing.T) {
	never := func(_, _ *unconstrained) error { return nil }
	if failure := check(unconstrained{Name: "a"}, never); !strings.Contains(failure, "違反を一つも作れない") {
		t.Fatalf("failure=%q", failure)
	}
	if failure := check(record{}, guarded); !strings.Contains(failure, "不変条件を満たさない") {
		t.Fatalf("failure=%q", failure)
	}
	r := &recorder{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		testing_invariants.RequireRejected(r, full(),
			func(in *record) error { return in.Validate() },
			func() (*record, error) { return nil, errors.New("not found") })
	}()
	<-done
	if !strings.Contains(r.failure, "先に保存する") {
		t.Fatalf("failure=%q", r.failure)
	}
}

func TestRequireRejectedSkipsOnlyExplainedFields(t *testing.T) {
	overwritten := func(row, in *record) error {
		in.TenantID = "tenant-1"
		return guarded(row, in)
	}
	if failure := check(full(), overwritten); !strings.Contains(failure, "TenantID: 空にする: 保存に成功した") {
		t.Fatalf("failure=%q", failure)
	}
	if failure := check(full(), overwritten, testing_roundtrip.Except("TenantID", "保存は文脈のテナントを使う")); failure != "" {
		t.Fatal(failure)
	}
	if failure := check(full(), guarded, testing_roundtrip.Except("TenantID", " ")); !strings.Contains(failure, "理由がない") {
		t.Fatalf("failure=%q", failure)
	}
	if failure := check(full(), guarded, testing_roundtrip.Except("Tenant", "書き誤り")); !strings.Contains(failure, "項目を指さない") {
		t.Fatalf("failure=%q", failure)
	}
}

// 壊す操作が、元の値や、ポインタとスライスを共有する値を書き換えない。
func TestRequireRejectedLeavesTheValidValueIntact(t *testing.T) {
	valid := full()
	if failure := check(valid, guarded); failure != "" {
		t.Fatal(failure)
	}
	testing_roundtrip.AssertEqual(t, full(), valid)
}
