package domain

// Gateway の規則の上限の数え方 (REQ-OAUTH2-062)。上限の宣言と検証は Gateway の規則が持ち、
// IdMagic は回数を分ける値と数える順序を決める。

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/ambi/idmagic/backend/shared/protocol/mcp/rules"
)

// ResourceAccessLimitSubject は評価から導いた単位の値である。値のない単位は空である。
type ResourceAccessLimitSubject struct {
	AgentID string
	UserID  string
}

// LimitBucket は回数を分ける値を、By の順序によらない表現で返す。単位の値がなければ、上限を適用しない。
// 引用するので、区切り文字を含む識別子でも衝突しない。
func LimitBucket(limit rules.Limit, subject ResourceAccessLimitSubject) (string, bool) {
	var bucket strings.Builder
	bucket.WriteString(strconv.Itoa(limit.WindowSeconds))
	for _, unit := range []struct {
		name  rules.LimitUnit
		value string
	}{
		{rules.LimitByAgent, subject.AgentID},
		{rules.LimitByUser, subject.UserID},
	} {
		if !slices.Contains(limit.By, unit.name) {
			continue
		}
		if unit.value == "" {
			return "", false
		}
		fmt.Fprintf(&bucket, ":%s=%q", unit.name, unit.value)
	}
	return bucket.String(), true
}

// OrderedLimits は数える順に上限を返す。狭い単位と短い窓を先に数え、超えた要求が共有の回数と
// 長い窓の回数を減らしにくくする。順序は宣言に依らない。
func OrderedLimits(limits []rules.Limit) []rules.Limit {
	canonical := make([]rules.Limit, 0, len(limits))
	for _, limit := range limits {
		canonical = append(canonical, rules.CanonicalLimit(limit))
	}
	return slices.SortedFunc(slices.Values(canonical), func(a, b rules.Limit) int {
		return cmp.Or(
			cmp.Compare(len(b.By), len(a.By)),
			cmp.Compare(a.WindowSeconds, b.WindowSeconds),
			cmp.Compare(fmt.Sprint(a.By), fmt.Sprint(b.By)),
		)
	})
}
