package testing_invariants_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
)

func TestRequireCreateKeepsExisting(t *testing.T) {
	exists := errors.New("already exists")
	other := full()
	other.Note = "other"
	for name, tc := range map[string]struct {
		other  record
		create func(row, in *record) error
		want   string
	}{
		"既存の行を保つ":     {other, func(_, _ *record) error { return exists }, ""},
		"上書きする":       {other, func(row, in *record) error { *row = *in; return nil }, "既存の行を変えた"},
		"上書きして失敗を返す":  {other, func(row, in *record) error { *row = *in; return exists }, "既存の行を変えた"},
		"何も書かずに成功を返す": {other, func(_, _ *record) error { return nil }, "作成に成功した"},
		"同じ値では試せない":   {full(), func(_, _ *record) error { return exists }, "保存済みの値と同じ"},
	} {
		t.Run(name, func(t *testing.T) {
			row, r := full(), &recorder{}
			done := make(chan struct{})
			go func() {
				defer close(done)
				testing_invariants.RequireCreateKeepsExisting(r, &tc.other,
					func(in *record) error { return tc.create(&row, in) },
					func() (*record, error) { loaded := row; return &loaded, nil })
			}()
			<-done
			if (tc.want == "") != (r.failure == "") || !strings.Contains(r.failure, tc.want) {
				t.Fatalf("failure=%q, want %q", r.failure, tc.want)
			}
		})
	}
}
