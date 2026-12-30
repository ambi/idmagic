// Package testing_invariants は、永続化の共有契約で、不変条件に反する状態を保存先が拒否することを確かめる。
//
// 有効な状態から一か所だけを壊した状態を列挙し、型の Validate が拒むものをすべて保存に掛ける。規則は Validate だけが
// 持つので、契約に書き写さない。規則を足すと、試す違反も増える。
//
// 静的検査 persistence-invariants は、書き込みが Validate を呼ぶことを確かめるが、呼ぶ順序と結果の扱いは見ない。
// ここでは、保存が Validate のエラーを返し、保存済みの状態を変えないことを確かめる。
//
// 組み合わせて初めて壊れる条件は、有効な状態が条件の両側の項目を持つときだけ試せる。条件ごとの違反は
// ドメインの単体テストで確かめる。
package testing_invariants

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

// Validated は、不変条件を持つ型のポインタである。
type Validated[T any] interface {
	*T
	Validate() error
}

// RequireRejected は、保存済みの valid を一か所ずつ壊し、Validate が拒む状態の保存がすべて Validate のエラーで失敗し、
// 保存済みの状態を変えないことを確かめる。load は、保存済みの valid を読み戻す。違反を一つも作れないときと、valid が保存されていないときは失敗する。
//
// 保存先が入力の値を使わずに決める項目（文脈から決まる TenantID など）は、壊しても保存が成功するので、理由とともに
// except で外す。
func RequireRejected[T any, P Validated[T]](tb testing.TB, valid T, save func(P) error, load func() (P, error), except ...testing_roundtrip.Exempt) {
	tb.Helper()
	if err := P(&valid).Validate(); err != nil {
		tb.Fatalf("壊す前の %T が不変条件を満たさない: %v", valid, err)
	}
	before, err := load()
	if err != nil || before == nil {
		tb.Fatalf("壊す前の %T を読み戻せない。先に保存する: (%v, %v)", valid, before, err)
	}
	baseline := cloneOf[T](before)
	var failures []string
	violations := 0
	for _, m := range mutationsOf(tb, valid, except) {
		broken := cloneOf(&valid)
		m.apply(reflect.ValueOf(&broken).Elem())
		want := P(&broken).Validate()
		if want == nil {
			continue
		}
		violations++
		// save は受け取った値を書き換えることがあるので、エラーは先に読んでおく。
		if err := save(&broken); err == nil {
			failures = append(failures, fmt.Sprintf("%s: 保存に成功した。Validate は %q を返す", m, want))
		} else if !strings.Contains(err.Error(), want.Error()) {
			failures = append(failures, fmt.Sprintf("%s: Validate の %q ではなく %q で失敗した", m, want, err))
		}
		after, err := load()
		if err != nil || after == nil {
			tb.Fatalf("%s の保存の後に、保存済みの状態を読み戻せない: (%v, %v)", m, after, err)
		}
		if changed := testing_roundtrip.Diff(baseline, *after); len(changed) > 0 {
			tb.Fatalf("%s の保存が、保存済みの状態を変えた:\n  %s", m, strings.Join(changed, "\n  "))
		}
	}
	if violations == 0 {
		tb.Fatalf("%T の違反を一つも作れない。検査が何も試していない", valid)
	}
	if len(failures) > 0 {
		tb.Fatalf("不変条件に反する %T の保存を拒否しない:\n  %s", valid, strings.Join(failures, "\n  "))
	}
}

// mutation は、有効な状態の一か所を壊す操作である。
type mutation struct {
	path, change string
	// at は、壊す箇所を値の根から順にたどる。
	at  []func(reflect.Value) reflect.Value
	set func(reflect.Value)
}

func (m mutation) String() string { return m.path + ": " + m.change }

func (m mutation) apply(root reflect.Value) {
	for _, step := range m.at {
		root = step(root)
	}
	m.set(root)
}

func mutationsOf(tb testing.TB, valid any, except []testing_roundtrip.Exempt) []mutation {
	tb.Helper()
	var all []mutation
	enumerate(reflect.ValueOf(valid), "", nil, &all)
	for _, e := range except {
		if strings.TrimSpace(e.Reason) == "" {
			tb.Fatalf("例外 %q に理由がない", e.Path)
		}
		kept := all[:0:0]
		for _, m := range all {
			if m.path != e.Path && !strings.HasPrefix(m.path, e.Path+".") && !strings.HasPrefix(m.path, e.Path+"[]") {
				kept = append(kept, m)
			}
		}
		if len(kept) == len(all) {
			tb.Fatalf("例外 %q は %T の項目を指さない", e.Path, valid)
		}
		all = kept
	}
	return all
}

var timeType = reflect.TypeFor[time.Time]()

// outsideEnum は、どの列挙にも、URL やメールアドレスや UUID の書式にも当たらない値である。
const outsideEnum = "not a declared value"

// overlong は、契約が定めるどの文字列の上限も超える長さである。
const overlong = 1 << 16

func enumerate(v reflect.Value, path string, at []func(reflect.Value) reflect.Value, all *[]mutation) {
	add := func(change string, set func(reflect.Value)) {
		*all = append(*all, mutation{path: path, change: change, at: at, set: set})
	}
	into := func(step func(reflect.Value) reflect.Value) []func(reflect.Value) reflect.Value {
		return append(slices.Clip(at), step)
	}
	if path != "" && !v.IsZero() {
		change := "空にする"
		if v.Kind() == reflect.Pointer {
			change = "nil にする"
		}
		add(change, func(v reflect.Value) { v.SetZero() })
	}
	switch v.Kind() {
	case reflect.String:
		add("宣言にない値にする", func(v reflect.Value) { v.SetString(outsideEnum) })
		add("上限を超える長さにする", func(v reflect.Value) { v.SetString(strings.Repeat("a", overlong)) })
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		add("負にする", func(v reflect.Value) { v.SetInt(-1) })
	case reflect.Bool:
		if !v.Bool() {
			add("真にする", func(v reflect.Value) { v.SetBool(true) })
		}
	case reflect.Pointer:
		if v.IsNil() {
			add("空の値で埋める", func(v reflect.Value) { v.Set(reflect.New(v.Type().Elem())) })
			return
		}
		enumerate(v.Elem(), path, into(reflect.Value.Elem), all)
	case reflect.Struct:
		if v.Type() == timeType {
			return
		}
		for i := range v.NumField() {
			field := v.Type().Field(i)
			if !field.IsExported() {
				continue
			}
			name := field.Name
			if path != "" {
				name = path + "." + name
			}
			enumerate(v.Field(i), name, into(func(v reflect.Value) reflect.Value { return v.Field(i) }), all)
		}
	case reflect.Slice:
		add("空の要素だけにする", func(v reflect.Value) { v.Set(reflect.MakeSlice(v.Type(), 1, 1)) })
		if v.Len() > 0 {
			enumerate(v.Index(0), path+"[]", into(func(v reflect.Value) reflect.Value { return v.Index(0) }), all)
		}
	case reflect.Map:
		add("空の要素だけにする", func(v reflect.Value) {
			m := reflect.MakeMap(v.Type())
			m.SetMapIndex(reflect.Zero(v.Type().Key()), reflect.Zero(v.Type().Elem()))
			v.Set(m)
		})
	}
}

func cloneOf[T any](value *T) T {
	var out T
	reflect.ValueOf(&out).Elem().Set(clone(reflect.ValueOf(value).Elem()))
	return out
}

// clone は、ポインタ、スライス、マップの先まで写した、書き換えられる値を返す。
func clone(v reflect.Value) reflect.Value {
	out := reflect.New(v.Type()).Elem()
	out.Set(v)
	switch v.Kind() {
	case reflect.Pointer:
		if !v.IsNil() {
			out.Set(clone(v.Elem()).Addr())
		}
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type() != timeType && v.Type().Field(i).IsExported() {
				out.Field(i).Set(clone(v.Field(i)))
			}
		}
	case reflect.Slice:
		if !v.IsNil() {
			out.Set(reflect.MakeSlice(v.Type(), v.Len(), v.Len()))
			for i := range v.Len() {
				out.Index(i).Set(clone(v.Index(i)))
			}
		}
	case reflect.Map:
		if !v.IsNil() {
			out.Set(reflect.MakeMapWithSize(v.Type(), v.Len()))
			for _, key := range v.MapKeys() {
				out.SetMapIndex(key, clone(v.MapIndex(key)))
			}
		}
	}
	return out
}
