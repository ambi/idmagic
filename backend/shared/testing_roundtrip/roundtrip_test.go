package testing_roundtrip_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/backend/shared/testing_roundtrip"
)

type constraint struct{ JKT string }

type member struct {
	ID   string
	Role string
}

type record struct {
	ID         string
	TenantID   string
	Count      int
	Revoked    bool
	IssuedAt   time.Time
	Sid        *string
	Constraint *constraint
	Scopes     []string
	Members    []member
	Labels     map[string]string
}

func full() record {
	sid := "sid-1"
	return record{
		ID: "id-1", TenantID: "tenant-1", Count: 3, Revoked: true,
		IssuedAt: time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC), Sid: &sid,
		Constraint: &constraint{JKT: "jkt"}, Scopes: []string{"openid"},
		Members: []member{{ID: "m-1", Role: "owner"}}, Labels: map[string]string{"k": "v"},
	}
}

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

func run(check func(*recorder)) string {
	r := &recorder{}
	done := make(chan struct{})
	go func() {
		defer close(done)
		check(r)
	}()
	<-done
	return r.failure
}

func TestAssertEqualReportsEveryLostField(t *testing.T) {
	want := full()
	got := full()
	got.TenantID = ""
	got.Sid = nil
	got.Members[0].Role = ""
	failure := run(func(tb *recorder) { testing_roundtrip.AssertEqual(tb, want, got) })
	for _, path := range []string{`TenantID: 保存 "tenant-1"、読み戻し ""`, "Sid: 保存", "Members[0].Role"} {
		if !strings.Contains(failure, path) {
			t.Fatalf("失敗の報告に %q がない:\n%s", path, failure)
		}
	}
}

func TestAssertEqualAcceptsEquivalentRepresentations(t *testing.T) {
	want := full()
	got := full()
	got.IssuedAt = want.IssuedAt.In(time.FixedZone("JST", 9*60*60))
	got.Sid = new(*want.Sid)
	want.Scopes, got.Scopes = nil, []string{}
	want.Labels, got.Labels = map[string]string{}, nil
	if failure := run(func(tb *recorder) { testing_roundtrip.AssertEqual(tb, want, got) }); failure != "" {
		t.Fatalf("同じ値の別の表現を差とした: %s", failure)
	}
}

func TestAssertEqualDistinguishesNilPointerFromZeroValue(t *testing.T) {
	want := full()
	got := full()
	want.Sid, got.Sid = nil, new("")
	if failure := run(func(tb *recorder) { testing_roundtrip.AssertEqual(tb, want, got) }); !strings.Contains(failure, "Sid") {
		t.Fatalf("nil と空文字列へのポインタを区別しない: %q", failure)
	}
}

func TestAssertEqualSkipsExemptSubtree(t *testing.T) {
	want := full()
	got := full()
	got.Members[0].Role = "viewer"
	got.Constraint.JKT = "other"
	failure := run(func(tb *recorder) {
		testing_roundtrip.AssertEqual(tb, want, got,
			testing_roundtrip.Except("Members[].Role", "役割は別の表が持つ"),
			testing_roundtrip.Except("Constraint", "制約は読み出しで導く"))
	})
	if failure != "" {
		t.Fatalf("外した項目の差を報告した: %s", failure)
	}
}

func TestExemptionsRequireExistingPathAndReason(t *testing.T) {
	for _, tc := range []struct {
		name   string
		exempt testing_roundtrip.Exempt
		want   string
	}{
		{"書き誤った名前", testing_roundtrip.Except("Tenant", "理由"), `"Tenant" は`},
		{"要素の記号のない経路", testing_roundtrip.Except("Members.Role", "理由"), `"Members.Role" は`},
		{"理由がない", testing_roundtrip.Except("Count", " "), "理由がない"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			failure := run(func(tb *recorder) { testing_roundtrip.AssertEqual(tb, full(), full(), tc.exempt) })
			if !strings.Contains(failure, tc.want) {
				t.Fatalf("失敗 = %q、%q を含むはず", failure, tc.want)
			}
		})
	}
}

func TestRequireFullyPopulatedNamesEveryEmptyField(t *testing.T) {
	fixture := full()
	fixture.Revoked = false
	fixture.Sid = nil
	fixture.Scopes = nil
	fixture.Members[0].ID = ""
	fixture.IssuedAt = time.Time{}
	failure := run(func(tb *recorder) { testing_roundtrip.RequireFullyPopulated(tb, fixture) })
	for _, path := range []string{"Revoked", "Sid", "Scopes", "Members[0].ID", "IssuedAt"} {
		if !strings.Contains(failure, path) {
			t.Fatalf("空の項目 %s を報告しない:\n%s", path, failure)
		}
	}
	if strings.Contains(failure, "TenantID") {
		t.Fatalf("埋まった項目を空と報告した:\n%s", failure)
	}
}

func TestRequireFullyPopulatedAcceptsExemptEmptyField(t *testing.T) {
	fixture := full()
	fixture.Sid = nil
	failure := run(func(tb *recorder) {
		testing_roundtrip.RequireFullyPopulated(tb, fixture, testing_roundtrip.Except("Sid", "セッションのない発行"))
	})
	if failure != "" {
		t.Fatalf("外した項目を空と報告した: %s", failure)
	}
	if failure := run(func(tb *recorder) { testing_roundtrip.RequireFullyPopulated(tb, full()) }); failure != "" {
		t.Fatalf("埋まった fixture を拒んだ: %s", failure)
	}
}
