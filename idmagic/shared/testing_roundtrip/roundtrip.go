// Package testing_roundtrip は、永続化の共有契約で、保存した値を読み戻した値と項目ごとに比べる。
//
// 契約の中心は、呼び出し側が頼る約束（テナント分離、期限、単回消費、一意性、並び順、判定が読む属性）を
// 一つずつ検査することである。ここでの比較はその代わりではなく、約束を洗い出した人が見落とした項目を
// 拾う網である。往復の等しさは単回消費のような性質を確かめないので、約束の検査を省く理由にしない。
//
// RequireFullyPopulated で fixture のどの項目もゼロ値でないことを先に確かめ、AssertEqual で読み戻した値と比べる。
// 保存時の欠落した代入は実行される行に現れないので、文のカバレッジでは見つからない。
// 全項目を埋めた fixture の往復なら、欠落した項目がゼロ値として差に現れる。
//
// 項目の経路は Go の項目名を `.` でつなぎ、スライスとマップの要素を `[]` で表す（例: `SenderConstraint.JKT`、`Members[].Role`）。
// 経路は部分木を名指してもよい。名指した経路が型にないときは、名前の書き誤りとして失敗する。
package testing_roundtrip

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Exempt は、比較または充足の確認から外す項目と、外す理由である。
// 理由は、その差または空の値を呼び出し側が頼らない根拠を書く。
type Exempt struct {
	Path   string
	Reason string
}

// Except は Exempt を作る。理由のない例外は、許した差が大事な属性を紛れ込ませる入口になるので受け付けない。
func Except(path, reason string) Exempt { return Exempt{Path: path, Reason: reason} }

var timeType = reflect.TypeFor[time.Time]()

// AssertEqual は、保存した want と読み戻した got を項目ごとに比べ、異なる項目をすべて報告する。
//
// time.Time は Equal で比べ、場所と単調時計の差を区別しない。
// nil のスライスとマップは、要素のないものと等しいとみなす。保存先が空の集まりを NULL と区別しないことは、
// 呼び出し側が頼る差ではないからである。ポインタの nil と、ゼロ値を指すポインタは区別する。
func AssertEqual[T any](tb testing.TB, want, got T, except ...Exempt) {
	tb.Helper()
	typ := reflect.TypeFor[T]()
	if diffs := diff(want, got, exemptPaths(tb, typ, except)); len(diffs) > 0 {
		tb.Fatalf("読み戻した %s が保存した値と異なる:\n  %s", typ, strings.Join(diffs, "\n  "))
	}
}

// Diff は、AssertEqual と同じ基準で異なる項目を返す。
func Diff[T any](want, got T) []string { return diff(want, got, nil) }

func diff[T any](want, got T, skip map[string]bool) []string {
	var diffs []string
	compare(reflect.ValueOf(&want).Elem(), reflect.ValueOf(&got).Elem(), "", "", skip, &diffs)
	return diffs
}

// RequireFullyPopulated は、fixture のどの項目もゼロ値でないことを確かめる。
// スライスとマップは要素を持ち、要素も埋まっていなければならない。bool は true でなければならない。
// 型が値を持てない項目（ある状態の記録では必ず空になる項目など）は、理由とともに except で外す。
func RequireFullyPopulated[T any](tb testing.TB, fixture T, except ...Exempt) {
	tb.Helper()
	typ := reflect.TypeFor[T]()
	skip := exemptPaths(tb, typ, except)
	var empty []string
	populated(reflect.ValueOf(&fixture).Elem(), "", "", skip, &empty)
	if len(empty) > 0 {
		tb.Fatalf("fixture の %s に空の項目がある。往復で欠落を検出できないので値を入れるか、理由とともに外す:\n  %s", typ, strings.Join(empty, "\n  "))
	}
}

func exemptPaths(tb testing.TB, typ reflect.Type, except []Exempt) map[string]bool {
	tb.Helper()
	skip := make(map[string]bool, len(except))
	for _, e := range except {
		if strings.TrimSpace(e.Reason) == "" {
			tb.Fatalf("例外 %q に理由がない", e.Path)
		}
		if !hasPath(typ, e.Path) {
			tb.Fatalf("例外 %q は %s の項目を指さない", e.Path, typ)
		}
		skip[e.Path] = true
	}
	return skip
}

// hasPath は、path が typ の項目またはその部分木を指すかを返す。
func hasPath(typ reflect.Type, path string) bool {
	if path == "" {
		return false
	}
	for segment := range strings.SplitSeq(path, ".") {
		name, elems := strings.CutSuffix(segment, "[]")
		typ = deref(typ)
		if typ.Kind() != reflect.Struct || typ == timeType {
			return false
		}
		field, ok := typ.FieldByName(name)
		if !ok {
			return false
		}
		typ = field.Type
		if elems {
			typ = deref(typ)
			if typ.Kind() != reflect.Slice && typ.Kind() != reflect.Array && typ.Kind() != reflect.Map {
				return false
			}
			typ = typ.Elem()
		}
	}
	return true
}

func deref(typ reflect.Type) reflect.Type {
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
	}
	return typ
}

func child(pattern, shown, name string) (string, string) {
	if pattern == "" {
		return name, name
	}
	return pattern + "." + name, shown + "." + name
}

// compare は pattern（添字を `[]` にした経路）で例外を引き、shown（添字つきの経路）で差を報告する。
func compare(want, got reflect.Value, pattern, shown string, skip map[string]bool, diffs *[]string) {
	if skip[pattern] {
		return
	}
	label := shown
	if label == "" {
		label = "(値)"
	}
	if want.Type() == timeType {
		w, g := asTime(want), asTime(got)
		if !w.Equal(g) {
			*diffs = append(*diffs, fmt.Sprintf("%s: 保存 %v、読み戻し %v", label, w, g))
		}
		return
	}
	switch want.Kind() {
	case reflect.Pointer, reflect.Interface:
		if want.IsNil() || got.IsNil() {
			if want.IsNil() != got.IsNil() {
				*diffs = append(*diffs, fmt.Sprintf("%s: 保存 %s、読み戻し %s", label, describe(want), describe(got)))
			}
			return
		}
		if want.Kind() == reflect.Interface && want.Elem().Type() != got.Elem().Type() {
			*diffs = append(*diffs, fmt.Sprintf("%s: 保存 %s、読み戻し %s", label, want.Elem().Type(), got.Elem().Type()))
			return
		}
		compare(want.Elem(), got.Elem(), pattern, shown, skip, diffs)
	case reflect.Struct:
		for i := range want.NumField() {
			name := want.Type().Field(i).Name
			p, s := child(pattern, shown, name)
			compare(want.Field(i), got.Field(i), p, s, skip, diffs)
		}
	case reflect.Slice, reflect.Array:
		if want.Len() != got.Len() {
			*diffs = append(*diffs, fmt.Sprintf("%s: 保存 %d 件、読み戻し %d 件", label, want.Len(), got.Len()))
			return
		}
		for i := range want.Len() {
			compare(want.Index(i), got.Index(i), pattern+"[]", fmt.Sprintf("%s[%d]", shown, i), skip, diffs)
		}
	case reflect.Map:
		if want.Len() != got.Len() {
			*diffs = append(*diffs, fmt.Sprintf("%s: 保存 %d 件、読み戻し %d 件", label, want.Len(), got.Len()))
			return
		}
		for _, key := range want.MapKeys() {
			g := got.MapIndex(key)
			if !g.IsValid() {
				*diffs = append(*diffs, fmt.Sprintf("%s[%v]: 読み戻しにない", label, key))
				continue
			}
			compare(want.MapIndex(key), g, pattern+"[]", fmt.Sprintf("%s[%v]", shown, key), skip, diffs)
		}
	case reflect.Func, reflect.Chan, reflect.UnsafePointer:
		*diffs = append(*diffs, fmt.Sprintf("%s: %s は保存する値ではないので、理由とともに外す", label, want.Kind()))
	default:
		if !equalScalar(want, got) {
			*diffs = append(*diffs, fmt.Sprintf("%s: 保存 %s、読み戻し %s", label, describe(want), describe(got)))
		}
	}
}

func equalScalar(want, got reflect.Value) bool {
	switch want.Kind() {
	case reflect.Bool:
		return want.Bool() == got.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return want.Int() == got.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return want.Uint() == got.Uint()
	case reflect.Float32, reflect.Float64:
		return want.Float() == got.Float()
	case reflect.Complex64, reflect.Complex128:
		return want.Complex() == got.Complex()
	case reflect.String:
		return want.String() == got.String()
	default:
		panic("testing_roundtrip: 比べられない種類 " + want.Kind().String())
	}
}

// asTime は time.Time の項目の値を読む。公開されていない項目は読めないので、例外として外させる。
func asTime(v reflect.Value) time.Time {
	if !v.CanInterface() {
		panic("testing_roundtrip: 公開されていない time.Time の項目は比べられない。理由とともに外す")
	}
	value, _ := reflect.TypeAssert[time.Time](v)
	return value
}

func describe(v reflect.Value) string {
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return "nil"
		}
		return describe(v.Elem())
	case reflect.String:
		return fmt.Sprintf("%q", v.String())
	}
	if v.CanInterface() {
		return fmt.Sprintf("%v", v.Interface())
	}
	return fmt.Sprintf("<%s>", v.Type())
}

func populated(v reflect.Value, pattern, shown string, skip map[string]bool, empty *[]string) {
	if skip[pattern] {
		return
	}
	label := shown
	if label == "" {
		label = "(値)"
	}
	if v.Type() == timeType {
		if asTime(v).IsZero() {
			*empty = append(*empty, label)
		}
		return
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			*empty = append(*empty, label)
			return
		}
		populated(v.Elem(), pattern, shown, skip, empty)
	case reflect.Struct:
		for i := range v.NumField() {
			p, s := child(pattern, shown, v.Type().Field(i).Name)
			populated(v.Field(i), p, s, skip, empty)
		}
	case reflect.Slice, reflect.Array, reflect.Map:
		if v.Len() == 0 {
			*empty = append(*empty, label)
			return
		}
		if v.Kind() == reflect.Map {
			for _, key := range v.MapKeys() {
				populated(v.MapIndex(key), pattern+"[]", fmt.Sprintf("%s[%v]", shown, key), skip, empty)
			}
			return
		}
		for i := range v.Len() {
			populated(v.Index(i), pattern+"[]", fmt.Sprintf("%s[%d]", shown, i), skip, empty)
		}
	default:
		if v.IsZero() {
			*empty = append(*empty, label)
		}
	}
}
