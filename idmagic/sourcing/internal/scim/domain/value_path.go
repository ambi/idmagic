package domain

import (
	"errors"
	"maps"
	"slices"
	"strings"
)

// ValueSelection は PATCH の path の valuePath [subAttr] である (RFC 7644 §3.5.2 Figure 7)。
// 複合の複数値属性の要素のうち、角括弧の中の条件を満たすものを選ぶ (RFC7644-VALUE-PATH)。
type ValueSelection struct {
	filter FilterExpr
	// SubAttr は閉じ括弧の後の副属性の小文字の名前であり、要素全体を指すときは "" である。
	SubAttr string
	// template は条件が eq を and でつないだ形のときに、条件を満たす要素の副属性の値である。
	// 条件から要素を一つに決められなければ nil である。
	template map[string]any
}

// Matches は要素 (小文字の副属性の名前をキーにした写像) が条件を満たすかを返す。
func (s *ValueSelection) Matches(element map[string]any) bool {
	return s.filter.Matches(element)
}

// newElement は、一致する要素がないときに作る要素を返す。条件から作れなければ ok は偽である。
func (s *ValueSelection) newElement() (element map[string]any, ok bool) {
	if s.template == nil {
		return nil, false
	}
	return maps.Clone(s.template), true
}

// isValuePath は path が valuePath の形 (角括弧を含む) かを返す。
func isValuePath(path string) bool {
	return strings.Contains(path, "[")
}

// parseValueSelection は path を allow の複合の複数値属性への valuePath [subAttr] として読む。
// 角括弧の中の誤りは invalidFilter、それ以外の形の誤りと、subAttrs にない副属性は invalidPath である。
func parseValueSelection(path string, allow AttributeAllowlist, subAttrs []string) (*ValueSelection, error) {
	if len(path) > MaxFilterLength {
		return nil, newMutationError("invalidPath", "path exceeds maximum length of %d", MaxFilterLength)
	}
	open := strings.IndexByte(path, '[')
	attrRaw := path[:open]
	spec, ok := allow[strings.ToLower(attrRaw)]
	if !ok || spec.Sub == nil {
		return nil, newMutationError("invalidPath", "attribute %q is not a supported value path", attrRaw)
	}

	p := &parser{lex: newLexer(path[open:]), allow: allow}
	if err := p.advance(); err != nil {
		return nil, filterMutationError(err)
	}
	inner, err := p.parseValueFilter(attrRaw, spec, 0)
	if err != nil {
		return nil, filterMutationError(err)
	}
	switch p.cur.kind {
	case tokRBracket:
	case tokEOF:
		return nil, newMutationError("invalidPath", `path %q has no closing "]"`, path)
	default:
		return nil, newMutationError("invalidFilter", "unexpected input in the value filter of path %q", path)
	}

	rest := string(p.lex.input[p.lex.pos:])
	sel := &ValueSelection{filter: inner, template: eqTemplate(inner)}
	if rest == "" {
		return sel, nil
	}
	subAttr, isSubAttr := strings.CutPrefix(rest, ".")
	sel.SubAttr = strings.ToLower(subAttr)
	if !isSubAttr || !slices.Contains(subAttrs, sel.SubAttr) {
		return nil, newMutationError("invalidPath", "%q after the value filter of path %q is not a supported sub-attribute", rest, path)
	}
	return sel, nil
}

// filterMutationError は角括弧の中の解析の誤りを PATCH の scimType にする。RFC 7644 §3.12 の表は、
// PATCH の path の filter の誤りに invalidFilter を挙げる。
func filterMutationError(err error) error {
	if filterErr, ok := errors.AsType[*FilterError](err); ok {
		return newMutationError("invalidFilter", "%s", filterErr.Error())
	}
	return err
}

// eqTemplate は、expr が eq の比較を and でつないだ形なら、各副属性の値の写像を返す。
// or、not、pr、eq 以外の比較を含むか、同じ副属性に異なる値を求めるなら nil を返す。
func eqTemplate(expr FilterExpr) map[string]any {
	template := map[string]any{}
	var collect func(FilterExpr) bool
	collect = func(e FilterExpr) bool {
		switch e := e.(type) {
		case *andExpr:
			return collect(e.left) && collect(e.right)
		case *compareExpr:
			if e.op != "eq" {
				return false
			}
			var value any = e.str
			if e.kind == AttrBoolean {
				value = e.b
			}
			if existing, seen := template[e.attr]; seen && !sameTemplateValue(existing, value, e.caseExact) {
				return false
			}
			template[e.attr] = value
			return true
		}
		return false
	}
	if !collect(expr) {
		return nil
	}
	return template
}

// sameTemplateValue は二つの eq の値を、その副属性の比較の規則で比べる。
func sameTemplateValue(a, b any, caseExact bool) bool {
	as, aIsString := a.(string)
	bs, bIsString := b.(string)
	if aIsString && bIsString && !caseExact {
		return strings.EqualFold(as, bs)
	}
	return a == b
}

// ProjectedEmails は、保存した正規のメールアドレスを SCIM の emails の要素の列として返す
// (REQ-SOURCING-006)。メールアドレスがなければ空の列である。応答、filter、PATCH の valuePath は
// この同じ列を見る。
func ProjectedEmails(email string) []map[string]any {
	if strings.TrimSpace(email) == "" {
		return []map[string]any{}
	}
	return []map[string]any{{"value": email, "type": "work", "primary": true}}
}

// emailPatchSubAttrs は User の emails の valuePath の後に置ける副属性である。
var emailPatchSubAttrs = []string{"value", "type", "primary"}

// PatchSelectedEmails は、保存したメールアドレスの射影 (ProjectedEmails) に、emails の
// valuePath を持つ一つの操作を適用し、結果の要素の列から射影し直した正規のメールアドレスを返す
// (RFC7644-VALUE-PATH、REQ-SOURCING-006)。
func PatchSelectedEmails(email string, op UserPatchOp) (string, error) {
	sel := op.Selection
	elements := ProjectedEmails(email)
	var matched []int
	for i, element := range elements {
		if sel.Matches(element) {
			matched = append(matched, i)
		}
	}

	if op.Op == "remove" {
		removeWhole := sel.SubAttr == "" || sel.SubAttr == "value"
		kept := elements[:0]
		for i, element := range elements {
			switch {
			case !slices.Contains(matched, i):
			case removeWhole:
				continue
			default:
				delete(element, sel.SubAttr)
			}
			kept = append(kept, element)
		}
		return projectEmails(kept)
	}

	if len(matched) == 0 {
		element, ok := sel.newElement()
		if !ok {
			return "", newMutationError("noTarget", "no emails element matches the path and its filter does not describe one")
		}
		elements = append(elements, element)
		matched = []int{len(elements) - 1}
	}
	// 要素全体への操作の値がオブジェクトであることは validateEmailSelectionValue が確かめている。
	elementValue, _ := op.Value.(map[string]any)
	for _, i := range matched {
		switch {
		case sel.SubAttr != "":
			elements[i][sel.SubAttr] = op.Value
		case op.Op == "replace":
			elements[i] = maps.Clone(elementValue)
		default:
			maps.Copy(elements[i], elementValue)
		}
	}
	// RFC 7644 §3.5.2.3 の例のとおり、primary を真にした要素のほかは primary を偽にする。
	if setsPrimary(sel, op.Value) {
		for i, element := range elements {
			if !slices.Contains(matched, i) && element["primary"] == true {
				element["primary"] = false
			}
		}
	}
	return projectEmails(elements)
}

func setsPrimary(sel *ValueSelection, value any) bool {
	if sel.SubAttr == "primary" {
		return value == true
	}
	element, _ := value.(map[string]any)
	return sel.SubAttr == "" && element["primary"] == true
}

func projectEmails(elements []map[string]any) (string, error) {
	emails := make([]any, len(elements))
	for i, element := range elements {
		emails[i] = element
	}
	return ProjectCanonicalEmail(emails)
}

// validateEmailSelectionValue は emails の valuePath への add と replace の値の型を確かめる。
func validateEmailSelectionValue(sel *ValueSelection, value any) error {
	var ok bool
	switch sel.SubAttr {
	case "":
		_, ok = value.(map[string]any)
	case "primary":
		_, ok = value.(bool)
	default:
		_, ok = value.(string)
	}
	if !ok {
		return newMutationError("invalidValue", "value has the wrong type for emails[...]%s", strings.TrimSuffix("."+sel.SubAttr, "."))
	}
	return nil
}

// SelectMembers は、Group の今のメンバーの要素 (value は User の SCIM id、type は User) のうち、
// 選択に一致するものの SCIM id を返す (RFC7644-VALUE-PATH)。
func SelectMembers(members []map[string]any, sel *ValueSelection) []string {
	selected := []string{}
	for _, member := range members {
		if sel.Matches(member) {
			id, _ := member["value"].(string)
			selected = append(selected, id)
		}
	}
	return selected
}
