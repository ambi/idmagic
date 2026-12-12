package domain_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	scimdomain "github.com/ambi/idmagic/backend/sourcing/internal/scim/domain"
)

// workEmail は IdMagic が保存したメールアドレスを返すときの emails の要素の列である。
func workEmail(value string) map[string]any {
	return map[string]any{"emails": scimdomain.ProjectedEmails(value)}
}

// valuePath は、親の属性の要素のどれかが角括弧の中の条件を満たすときに一致する。
//
//spec:covers RFC7644-VALUE-PATH: filter の emails[...] と members[...] が、副属性の許可表と caseExact に従って要素ごとに条件を評価すること
func TestParseFilterValuePath(t *testing.T) {
	cases := []struct {
		filter string
		allow  scimdomain.AttributeAllowlist
		match  []map[string]any
		miss   []map[string]any
	}{
		{
			filter: `emails[type eq "work" and value ew "@example.com"]`,
			allow:  scimdomain.UserFilterAttributes,
			match:  []map[string]any{workEmail("a@example.com"), workEmail("A@EXAMPLE.COM")},
			miss:   []map[string]any{workEmail("a@example.org"), {}, {"emails": []map[string]any{}}},
		},
		{
			// 二つの条件を別の要素がそれぞれ満たしても一致しない。
			filter: `emails[type eq "home" and value eq "h@example.com"]`,
			allow:  scimdomain.UserFilterAttributes,
			match:  []map[string]any{{"emails": []map[string]any{{"value": "h@example.com", "type": "home"}}}},
			miss:   []map[string]any{{"emails": []map[string]any{{"value": "h@example.com", "type": "work"}, {"value": "x@example.com", "type": "home"}}}},
		},
		{
			filter: `Emails[Primary eq true] and userName sw "a"`,
			allow:  scimdomain.UserFilterAttributes,
			match:  []map[string]any{{"username": "alice", "emails": scimdomain.ProjectedEmails("a@example.com")}},
			miss:   []map[string]any{{"username": "bob", "emails": scimdomain.ProjectedEmails("a@example.com")}},
		},
		{
			filter: `not (emails[value pr])`,
			allow:  scimdomain.UserFilterAttributes,
			match:  []map[string]any{{}, workEmail("")},
			miss:   []map[string]any{workEmail("a@example.com")},
		},
		{
			filter: `emails pr`,
			allow:  scimdomain.UserFilterAttributes,
			match:  []map[string]any{workEmail("a@example.com")},
			miss:   []map[string]any{{}, {"emails": []map[string]any{}}},
		},
		{
			filter: `urn:ietf:params:scim:schemas:core:2.0:User:emails[type eq "work"]`,
			allow:  scimdomain.UserFilterAttributes,
			match:  []map[string]any{workEmail("a@example.com")},
		},
		{
			// members の value は RFC 7643 §8.7.1 のスキーマで caseExact が偽である。
			filter: `members[value eq "AbC"]`,
			allow:  scimdomain.GroupFilterAttributes,
			match:  []map[string]any{{"members": []map[string]any{{"value": "x", "type": "User"}, {"value": "abc", "type": "User"}}}},
			miss:   []map[string]any{{"members": []map[string]any{{"value": "abd", "type": "User"}}}, {"members": []map[string]any{}}},
		},
		{
			filter: `members[type eq "user"]`,
			allow:  scimdomain.GroupFilterAttributes,
			match:  []map[string]any{{"members": []map[string]any{{"value": "x", "type": "User"}}}},
		},
	}
	for _, tc := range cases {
		expr, err := scimdomain.ParseFilter(tc.filter, tc.allow)
		if err != nil {
			t.Errorf("ParseFilter(%q) error = %v", tc.filter, err)
			continue
		}
		for _, attrs := range tc.match {
			if !expr.Matches(attrs) {
				t.Errorf("%q does not match %v", tc.filter, attrs)
			}
		}
		for _, attrs := range tc.miss {
			if expr.Matches(attrs) {
				t.Errorf("%q matches %v", tc.filter, attrs)
			}
		}
	}
}

// RFC 7644 Figure 1 の FILTER は valuePath の後に副属性を置かない。角括弧は複合の複数値属性にだけ付く。
//
//spec:covers RFC7644-VALUE-PATH-FILTER, RFC7644-VALUE-PATH-INVALID-FILTER, RFC7644-VALUE-PATH-LIMITS: filter の valuePath の後の副属性、角括弧の中の誤り、上限を超える入れ子を invalidFilter で拒否すること
func TestParseFilterValuePathRejections(t *testing.T) {
	for _, filter := range []string{
		`emails[type eq "work"].value eq "a@example.com"`,
		`emails eq "a@example.com"`,
		`emails[display eq "x"]`,
		`emails[type gt "work"]`,
		`emails[type[value eq "x"]]`,
		`emails[urn:ietf:params:scim:schemas:core:2.0:User:type eq "work"]`,
		`emails[emails.type eq "work"]`,
		`userName[value eq "x"]`,
		`emails[type eq "work"`,
		`emails[]`,
		`emails[type eq "work"]]`,
		`emails type eq "work"]`,
		`emails[` + strings.Repeat("(", scimdomain.MaxFilterDepth) + `type eq "work"` + strings.Repeat(")", scimdomain.MaxFilterDepth) + `]`,
	} {
		_, err := scimdomain.ParseFilter(filter, scimdomain.UserFilterAttributes)
		if _, isFilterErr := errors.AsType[*scimdomain.FilterError](err); !isFilterErr {
			t.Errorf("ParseFilter(%q) error = %v, want *FilterError", filter, err)
		}
	}
	if _, err := scimdomain.ParseFilter(`members[value eq "x"]`, scimdomain.UserFilterAttributes); err == nil {
		t.Error("members is not a User attribute")
	}
}

// filter が members を参照するかを、Group の照会がメンバーを読むかの判断に使う。
func TestFilterReferences(t *testing.T) {
	for filter, want := range map[string]bool{
		`members[value eq "x"]`:                        true,
		`displayName eq "a" or not (members[type pr])`: true,
		`displayName eq "a" and id eq "b"`:             false,
	} {
		expr, err := scimdomain.ParseFilter(filter, scimdomain.GroupFilterAttributes)
		if err != nil {
			t.Fatalf("ParseFilter(%q): %v", filter, err)
		}
		if got := scimdomain.FilterReferences(expr, "members"); got != want {
			t.Errorf("FilterReferences(%q, members) = %v, want %v", filter, got, want)
		}
	}
}

func scimTypeOf(err error) string {
	if mutationErr, ok := errors.AsType[*scimdomain.MutationError](err); ok {
		return mutationErr.ScimType
	}
	return ""
}

func patchBody(op, path string, value any) map[string]any {
	return map[string]any{"Operations": []any{map[string]any{"op": op, "path": path, "value": value}}}
}

// User の emails の valuePath を、保存したメールアドレスの射影に適用して射影し直す。
//
//spec:covers RFC7644-VALUE-PATH-PATCH-APPLY, RFC7644-VALUE-PATH-EMPTY-ELEMENT, RFC7644-VALUE-PATH-PRIMARY, RFC7644-VALUE-PATH-REMOVE-NO-MATCH, RFC7644-VALUE-PATH-CREATE-ON-NO-MATCH: emails の valuePath の add、replace、remove の適用、primary の付け替え、一致のない操作の作成と noTarget,
//spec:covers REQ-SOURCING-006: valuePath の操作を返す emails と同じ要素の列に適用し、同じ順位で射影し直すこと
func TestPatchSelectedEmails(t *testing.T) {
	cases := []struct {
		name    string
		current string
		op      string
		path    string
		value   any
		want    string
		// wantErr は期待する scimType である。空なら成功を期待する。
		wantErr string
	}{
		{name: "replace the work value", current: "old@example.com", op: "replace", path: `emails[type eq "work"].value`, value: "new@example.com", want: "new@example.com"},
		{name: "replace without an element creates the work element", current: "", op: "replace", path: `emails[type eq "work"].value`, value: "new@example.com", want: "new@example.com"},
		{name: "add without an element creates the work element", current: "", op: "add", path: `emails[type eq "work"].value`, value: "new@example.com", want: "new@example.com"},
		{name: "case-insensitive type", current: "old@example.com", op: "replace", path: `emails[Type eq "WORK"].Value`, value: "new@example.com", want: "new@example.com"},
		{name: "home element ranks below the primary work", current: "old@example.com", op: "replace", path: `emails[type eq "home"].value`, value: "home@example.com", want: "old@example.com"},
		{name: "home element is the only one without a stored address", current: "", op: "replace", path: `emails[type eq "home"].value`, value: "home@example.com", want: "home@example.com"},
		{name: "primary home resets the old primary", current: "old@example.com", op: "replace", path: `emails[type eq "home"]`, value: map[string]any{"value": "home@example.com", "type": "home", "primary": true}, want: "home@example.com"},
		{name: "primary sub-attribute resets the old primary", current: "old@example.com", op: "add", path: `emails[value eq "home@example.com"].primary`, value: true, want: "home@example.com"},
		{name: "replace drops sub-attributes the value omits", current: "old@example.com", op: "replace", path: `emails[type eq "work"]`, value: map[string]any{"value": "new@example.com"}, want: "new@example.com"},
		{name: "add merges into the element", current: "old@example.com", op: "add", path: `emails[type eq "work"]`, value: map[string]any{"display": "Old"}, want: "old@example.com"},
		{name: "remove the element", current: "old@example.com", op: "remove", path: `emails[type eq "work"]`, want: ""},
		{name: "remove the value sub-attribute removes the element", current: "old@example.com", op: "remove", path: `emails[type eq "work"].value`, want: ""},
		{name: "remove the type keeps the address", current: "old@example.com", op: "remove", path: `emails[type eq "work"].type`, want: "old@example.com"},
		{name: "remove without a match", current: "old@example.com", op: "remove", path: `emails[type eq "home"]`, want: "old@example.com"},
		{name: "remove without an address", current: "", op: "remove", path: `emails[type eq "work"]`, want: ""},
		{name: "or cannot create an element", current: "", op: "replace", path: `emails[type eq "work" or type eq "home"].value`, value: "x@example.com", wantErr: "noTarget"},
		{name: "co cannot create an element", current: "", op: "replace", path: `emails[value co "x"].value`, value: "x@example.com", wantErr: "noTarget"},
		{name: "pr cannot create an element", current: "", op: "replace", path: `emails[type pr].value`, value: "x@example.com", wantErr: "noTarget"},
		{name: "ne cannot create an element", current: "", op: "replace", path: `emails[type ne "home"].value`, value: "x@example.com", wantErr: "noTarget"},
		{name: "not cannot create an element", current: "", op: "replace", path: `emails[not (type eq "home")].value`, value: "x@example.com", wantErr: "noTarget"},
		{name: "conflicting equalities cannot create an element", current: "", op: "replace", path: `emails[type eq "work" and type eq "home"].value`, value: "x@example.com", wantErr: "noTarget"},
		{name: "repeated equal condition creates the element", current: "", op: "replace", path: `emails[type eq "work" and type eq "work"].value`, value: "x@example.com", want: "x@example.com"},
		{name: "empty value", current: "old@example.com", op: "replace", path: `emails[type eq "work"].value`, value: " ", wantErr: "invalidValue"},
		{name: "element value that is not an object", current: "old@example.com", op: "replace", path: `emails[type eq "work"]`, value: "x@example.com", wantErr: "invalidValue"},
		{name: "non-boolean primary in the element value", current: "", op: "replace", path: `emails[type eq "work"]`, value: map[string]any{"value": "x@example.com", "primary": "yes"}, wantErr: "invalidValue"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ops, err := scimdomain.ParseUserPatchOps("u1", patchBody(tc.op, tc.path, tc.value))
			if err == nil {
				if len(ops) != 1 {
					t.Fatalf("ParseUserPatchOps returned %d ops", len(ops))
				}
				var got string
				got, err = scimdomain.PatchSelectedEmails(tc.current, ops[0])
				if err == nil && tc.wantErr == "" && got != tc.want {
					t.Errorf("email = %q, want %q", got, tc.want)
				}
			}
			if scimTypeOf(err) != tc.wantErr {
				t.Errorf("error = %v, want scimType %q", err, tc.wantErr)
			}
		})
	}
}

// path の誤りを、角括弧の中の条件か path の形かで scimType を分けて拒否する。
//
//spec:covers RFC7644-VALUE-PATH-INVALID-FILTER, RFC7644-VALUE-PATH-INVALID-PATH, RFC7644-VALUE-PATH-PATCH-TARGETS, RFC7644-VALUE-PATH-LIMITS: 角括弧の中の誤りを invalidFilter、許可にない親の属性と副属性、閉じ括弧の後の誤り、members の valuePath への add と replace と副属性を invalidPath で拒否すること
func TestParsePatchValuePathRejections(t *testing.T) {
	user := []struct {
		op, path string
		value    any
		want     string
	}{
		{"replace", `emails[display eq "x"].value`, "x", "invalidFilter"},
		{"replace", `emails[type gt "work"].value`, "x", "invalidFilter"},
		{"replace", `emails[type eq].value`, "x", "invalidFilter"},
		{"replace", `emails[type eq "work" "x"].value`, "x", "invalidFilter"},
		{"replace", `emails[type[value eq "x"]].value`, "x", "invalidFilter"},
		{"replace", `emails[` + strings.Repeat("(", scimdomain.MaxFilterDepth) + `type eq "work"` + strings.Repeat(")", scimdomain.MaxFilterDepth) + `]`, map[string]any{}, "invalidFilter"},
		{"replace", `emails[type eq "work"`, "x", "invalidPath"},
		{"replace", `emails[type eq "work"].display`, "x", "invalidPath"},
		{"replace", `emails[type eq "work"].`, "x", "invalidPath"},
		{"replace", `emails[type eq "work"]value`, "x", "invalidPath"},
		{"replace", `emails[type eq "work"].value.x`, "x", "invalidPath"},
		{"replace", `phoneNumbers[type eq "work"].value`, "x", "invalidPath"},
		{"replace", `userName[value eq "x"]`, "x", "invalidPath"},
		{"replace", `urn:ietf:params:scim:schemas:core:2.0:User:emails[type eq "work"].value`, "x", "invalidPath"},
		{"replace", `emails[type eq "work"].value` + strings.Repeat(" ", scimdomain.MaxFilterLength), "x", "invalidPath"},
		{"replace", `emails[type eq "work"].value`, 1, "invalidValue"},
		{"replace", `emails[type eq "work"].type`, true, "invalidValue"},
		{"replace", `emails[type eq "work"].primary`, "true", "invalidValue"},
		{"add", `emails[type eq "work"]`, []any{}, "invalidValue"},
	}
	for _, tc := range user {
		_, err := scimdomain.ParseUserPatchOps("u1", patchBody(tc.op, tc.path, tc.value))
		if got := scimTypeOf(err); got != tc.want {
			t.Errorf("User %s %q: error = %v, want scimType %q", tc.op, tc.path, err, tc.want)
		}
	}
	group := []struct {
		op, path string
		want     string
	}{
		{"add", `members[value eq "x"]`, "invalidPath"},
		{"replace", `members[value eq "x"]`, "invalidPath"},
		{"remove", `members[value eq "x"].value`, "invalidPath"},
		{"remove", `members[display eq "x"]`, "invalidFilter"},
		{"remove", `members[value co "x"]`, "invalidFilter"},
		{"remove", `displayName[value eq "x"]`, "invalidPath"},
	}
	for _, tc := range group {
		_, err := scimdomain.ParseGroupPatchOps("g1", patchBody(tc.op, tc.path, []any{map[string]any{"value": "x"}}))
		if got := scimTypeOf(err); got != tc.want {
			t.Errorf("Group %s %q: error = %v, want scimType %q", tc.op, tc.path, err, tc.want)
		}
	}
}

// members の valuePath の remove は、条件を満たすメンバーの SCIM id だけを選ぶ。
//
//spec:covers RFC7644-VALUE-PATH-PATCH-APPLY: members の valuePath の remove が条件を満たすメンバーだけを選ぶこと
func TestSelectMembers(t *testing.T) {
	members := []map[string]any{
		{"value": "a", "type": "User"},
		{"value": "B", "type": "User"},
		{"value": "c", "type": "User"},
	}
	for path, want := range map[string][]string{
		`members[value eq "a" or value eq "c"]`: {"a", "c"},
		`members[value eq "b"]`:                 {"B"},
		`members[value eq "d"]`:                 {},
		`members[value ne "a"]`:                 {"B", "c"},
		`members[type eq "user"]`:               {"a", "B", "c"},
	} {
		ops, err := scimdomain.ParseGroupPatchOps("g1", patchBody("remove", path, nil))
		if err != nil {
			t.Fatalf("ParseGroupPatchOps(%q): %v", path, err)
		}
		if got := scimdomain.SelectMembers(members, ops[0].Selection); !slices.Equal(got, want) {
			t.Errorf("SelectMembers(%q) = %v, want %v", path, got, want)
		}
	}
}
