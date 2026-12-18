package kernel

import (
	"strings"

	"golang.org/x/text/cases"
)

// NameKey は同期とサインインで名前を照合するための比較キーを返す。
func NameKey(name string) string {
	return cases.Fold().String(strings.TrimSpace(name))
}
