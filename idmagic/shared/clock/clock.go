// Package clock は、保存して返す時刻の現在値を提供する。
package clock

import "time"

// Now は現在時刻を UTC で返す。精度は PostgreSQL の timestamptz と同じマイクロ秒にそろえる。
//
// Go の現在時刻は、Linux ではナノ秒まで持つ。そのまま保存すると、保存前の値を返すレスポンスと、
// 後で読み直した値が一致しない。経過時間の測定には、単調時計を持つ time.Now を使う。
func Now() time.Time {
	return time.Now().UTC().Truncate(time.Microsecond)
}
