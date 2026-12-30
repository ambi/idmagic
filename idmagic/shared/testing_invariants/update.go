package testing_invariants

import (
	"testing"
	"time"
)

// 別の更新が固定を待っていると判断するまでの時間。固定がなければ、別の更新は待たずにこれより早く終わる。
const lockedRowWait = 100 * time.Millisecond

// RequireUpdateLocksRow は、更新が読み直した行を、書き終えるまで別の更新に変えさせないことを確かめる。
// 固定せずに読み直すと、その後に確定した失効や無効化を、変更を当てた古い値で書き戻す。
// update は保存済みの行を更新し、変更を決める関数の中で during を一度呼ぶ。
func RequireUpdateLocksRow(tb testing.TB, update func(during func()) error) {
	tb.Helper()
	second := make(chan error, 1)
	reached, overtaken := false, false
	err := update(func() {
		reached = true
		go func() { second <- update(func() {}) }()
		select {
		case err := <-second:
			overtaken = true
			second <- err
		case <-time.After(lockedRowWait):
		}
	})
	if !reached {
		tb.Fatalf("更新が変更を決める関数を呼ばなかった。先に行を保存する: %v", err)
	}
	if other := <-second; err != nil || other != nil {
		tb.Fatalf("重なった二つの更新 = (%v, %v)、どちらも成功するはず", err, other)
	}
	if overtaken {
		tb.Fatalf("更新が行を固定する前に、別の更新が同じ行を書き終えた")
	}
}
