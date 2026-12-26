package rules

// 回数の上限の数え方 (REQ-MCPGATEWAY-021)。どの回数をどの順に数えるかを決め、数えるのは呼び出し側である。

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// LimitSubject は上限の単位の値である。値のない単位は空である。
type LimitSubject struct {
	AgentID string
	UserID  string
}

// CountedLimit は数える上限と、その回数の鍵である。鍵は識別子を含むので、応答とログへ出さない。
type CountedLimit struct {
	Key   string
	Limit Limit
}

// Limits はツールの上限の宣言を返す。規則のないツールは上限を持たない。
func (s *Set) Limits(tool string) []Limit {
	if s == nil {
		return nil
	}
	return slices.Clone(s.tools[tool].rule.Limits)
}

// CountedLimits は、ツールの呼び出しで数える上限を数える順に返す。単位の値のない上限は適用しないので含めない。
// 回数はツール名、By の集合、窓、単位の値の組ごとに分け、規則の版を含めない。
func CountedLimits(tool string, limits []Limit, subject LimitSubject) []CountedLimit {
	counted := make([]CountedLimit, 0, len(limits))
	for _, limit := range orderedLimits(limits) {
		bucket, applies := limitBucket(limit, subject)
		if !applies {
			continue
		}
		counted = append(counted, CountedLimit{Key: strconv.Quote(tool) + ":" + bucket, Limit: limit})
	}
	return counted
}

// limitBucket は回数を分ける値を、By の順序によらない表現で返す。単位の値がなければ、上限を適用しない。
// 引用するので、区切り文字を含む識別子でも衝突しない。
func limitBucket(limit Limit, subject LimitSubject) (string, bool) {
	var bucket strings.Builder
	bucket.WriteString(strconv.Itoa(limit.WindowSeconds))
	for _, unit := range []struct {
		name  LimitUnit
		value string
	}{
		{LimitByAgent, subject.AgentID},
		{LimitByUser, subject.UserID},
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

// orderedLimits は数える順に上限を返す。狭い単位と短い窓を先に数え、超えた呼び出しが共有の回数と
// 長い窓の回数を減らしにくくする。順序は宣言に依らない。
func orderedLimits(limits []Limit) []Limit {
	canonical := make([]Limit, 0, len(limits))
	for _, limit := range limits {
		canonical = append(canonical, CanonicalLimit(limit))
	}
	return slices.SortedFunc(slices.Values(canonical), func(a, b Limit) int {
		return cmp.Or(
			cmp.Compare(len(b.By), len(a.By)),
			cmp.Compare(a.WindowSeconds, b.WindowSeconds),
			cmp.Compare(fmt.Sprint(a.By), fmt.Sprint(b.By)),
		)
	})
}
