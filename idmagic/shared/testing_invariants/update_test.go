package testing_invariants_test

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
)

func TestRequireUpdateLocksRow(t *testing.T) {
	refused := errors.New("refused")
	for name, tc := range map[string]struct {
		update func(row *sync.Mutex, during func()) error
		want   string
	}{
		"固定する": {func(row *sync.Mutex, during func()) error {
			row.Lock()
			defer row.Unlock()
			during()
			return nil
		}, ""},
		"固定しない": {func(_ *sync.Mutex, during func()) error { during(); return nil }, "同じ行を書き終えた"},
		"行がない":  {func(*sync.Mutex, func()) error { return nil }, "先に行を保存する"},
		"更新が失敗": {func(_ *sync.Mutex, during func()) error { during(); return refused }, "どちらも成功するはず"},
	} {
		t.Run(name, func(t *testing.T) {
			var row sync.Mutex
			r, done := &recorder{}, make(chan struct{})
			go func() {
				defer close(done)
				testing_invariants.RequireUpdateLocksRow(r, func(during func()) error { return tc.update(&row, during) })
			}()
			<-done
			if (tc.want == "") != (r.failure == "") || !strings.Contains(r.failure, tc.want) {
				t.Fatalf("failure=%q, want %q", r.failure, tc.want)
			}
		})
	}
}
