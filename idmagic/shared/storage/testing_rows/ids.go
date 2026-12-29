package testing_rows

import (
	"crypto/sha256"
	"fmt"
	"regexp"
)

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ID は、テストで使う名前に決まった UUID を割り当てる。同じ名前には常に同じ値を返し、
// UUID はそのまま返す。組み立て関数の中で重ねて呼んでも値は変わらない。
func ID(name string) string {
	if uuidPattern.MatchString(name) {
		return name
	}
	sum := sha256.Sum256([]byte(name))
	sum[6] = sum[6]&0x0f | 0x40
	sum[8] = sum[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", sum[:4], sum[4:6], sum[6:8], sum[8:10], sum[10:16])
}
