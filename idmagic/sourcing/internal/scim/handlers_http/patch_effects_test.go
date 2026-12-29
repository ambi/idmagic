package handlers_http_test

import (
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const enterpriseUserURN = "urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"

// scimPatchTarget は PATCH の効果を読む資源を 1 つ作り、その SCIM 上のパスを返す。
type scimPatchTarget struct {
	name   string
	create func(t *testing.T, h scimHarness, tokenStr string) string
}

func scimPatchTargets() []scimPatchTarget {
	return []scimPatchTarget{
		{name: "User", create: func(t *testing.T, h scimHarness, tokenStr string) string {
			t.Helper()
			return "/scim/v2/Users/" + createScimUserForTest(t, h.echo, tokenStr, map[string]any{
				"userName": "target@example.com",
				"name":     map[string]any{"givenName": "Tara", "familyName": "Get"},
				"emails":   []any{map[string]any{"value": "target@example.com", "primary": true}},
				"active":   true,
			})
		}},
		{name: "Group", create: func(t *testing.T, h scimHarness, tokenStr string) string {
			t.Helper()
			member := createScimUserForTest(t, h.echo, tokenStr, map[string]any{"userName": "member@example.com"})
			return "/scim/v2/Groups/" + createScimGroupForTest(t, h, tokenStr, map[string]any{
				"displayName": "Target",
				"members":     []map[string]any{{"value": member}},
			})
		}},
	}
}

// 各パスを置換した後に資源を読み直し、置換した属性だけが変わったことを読む。meta は
// 書き込みのたびに lastModified が進むので比較から外す。
//
//spec:covers EX-SOURCING-004-01: User の userName・name・active・emails と Group の displayName・members への replace が、読み直した資源のうち対象属性だけを変え、他の属性を変えない。
func TestScimPatchReplace_ChangesOnlyTheTargetAttribute(t *testing.T) {
	targets := scimPatchTargets()
	fixed := func(value any) func(*testing.T, scimHarness, string) any {
		return func(*testing.T, scimHarness, string) any { return value }
	}
	cases := []struct {
		target int
		path   string
		// value は置換値を返す。members の置換値は同じハーネスにいる User を指す必要がある。
		value func(t *testing.T, h scimHarness, tokenStr string) any
	}{
		{target: 0, path: "userName", value: fixed("renamed@example.com")},
		{target: 0, path: "name", value: fixed(map[string]any{"givenName": "Nora", "familyName": "Named"})},
		{target: 0, path: "active", value: fixed(false)},
		{target: 0, path: "emails", value: fixed([]any{map[string]any{"value": "replaced@example.com", "primary": true}})},
		{target: 1, path: "displayName", value: fixed("Renamed")},
		{target: 1, path: "members", value: func(t *testing.T, h scimHarness, tokenStr string) any {
			t.Helper()
			replacement := createScimUserForTest(t, h.echo, tokenStr, map[string]any{"userName": "replacement@example.com"})
			return []map[string]any{{"value": replacement}}
		}},
	}
	for _, tc := range cases {
		target := targets[tc.target]
		t.Run(target.name+" "+tc.path, func(t *testing.T) {
			h := newScimHarness(t)
			tokenStr := issueAllScimToken(t, h.apiTokens)
			resourcePath := target.create(t, h, tokenStr)
			value := tc.value(t, h, tokenStr)
			_, before := doScimGet(t, h.echo, tokenStr, resourcePath)

			rec, body := doScimJSON(t, h.echo, http.MethodPatch, tokenStr, resourcePath, patchOp("replace", tc.path, value))
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d body=%v", rec.Code, body)
			}
			_, after := doScimGet(t, h.echo, tokenStr, resourcePath)
			if reflect.DeepEqual(after[tc.path], before[tc.path]) {
				t.Errorf("%s = %v, want the replacement to be persisted", tc.path, after[tc.path])
			}
			for attr, value := range before {
				if attr == tc.path || attr == "meta" {
					continue
				}
				if !reflect.DeepEqual(after[attr], value) {
					t.Errorf("%s changed from %v to %v by a replace of %s", attr, value, after[attr], tc.path)
				}
			}
			for attr := range after {
				if _, existed := before[attr]; !existed {
					t.Errorf("%s = %v appeared by a replace of %s", attr, after[attr], tc.path)
				}
			}
		})
	}
}

// 拒否の応答と、拒否の後に読み直した資源が拒否の前と同じであることを対で読む。
//
//spec:covers EX-SOURCING-004-02: User と Group の許可リスト外のパスと存在しない属性のパスへの PATCH を 400 invalidPath で拒否し、読み直した資源が拒否の前と同じである。
//spec:covers EX-SOURCING-004-03: User と Group の id・meta・schemas への PATCH を 400 mutability で拒否し、読み直した資源が拒否の前と同じである。
//spec:covers EX-SOURCING-004-04: User と Group への add・replace・remove 以外の op を 400 invalidValue で拒否し、読み直した資源が拒否の前と同じである。
func TestScimPatch_RefusesUnsupportedPathsAndOpsAndLeavesTheResourceUnchanged(t *testing.T) {
	cases := []struct {
		name         string
		op           string
		path         map[string]string
		value        any
		wantScimType string
	}{
		{name: "path outside the allowlist", op: "replace", path: map[string]string{"User": "nickName", "Group": "description"}, value: "x", wantScimType: "invalidPath"},
		{name: "path to no attribute", op: "replace", path: map[string]string{"User": "noSuchAttribute", "Group": "noSuchAttribute"}, value: "x", wantScimType: "invalidPath"},
		{name: "readOnly id", op: "replace", path: map[string]string{"User": "id", "Group": "id"}, value: "taken-over", wantScimType: "mutability"},
		{name: "readOnly meta", op: "replace", path: map[string]string{"User": "meta", "Group": "meta"}, value: map[string]any{"resourceType": "Other"}, wantScimType: "mutability"},
		{name: "readOnly schemas", op: "replace", path: map[string]string{"User": "schemas", "Group": "schemas"}, value: []any{}, wantScimType: "mutability"},
		{name: "op delete", op: "delete", path: map[string]string{"User": "userName", "Group": "displayName"}, value: "x", wantScimType: "invalidValue"},
		{name: "op move", op: "move", path: map[string]string{"User": "userName", "Group": "displayName"}, value: "x", wantScimType: "invalidValue"},
	}
	for _, target := range scimPatchTargets() {
		for _, tc := range cases {
			t.Run(target.name+" "+tc.name, func(t *testing.T) {
				h := newScimHarness(t)
				tokenStr := issueAllScimToken(t, h.apiTokens)
				resourcePath := target.create(t, h, tokenStr)
				_, before := doScimGet(t, h.echo, tokenStr, resourcePath)

				rec, body := doScimJSON(t, h.echo, http.MethodPatch, tokenStr, resourcePath, patchOp(tc.op, tc.path[target.name], tc.value))
				if rec.Code != http.StatusBadRequest || body["scimType"] != tc.wantScimType {
					t.Fatalf("expected 400 %s, got %d body=%v", tc.wantScimType, rec.Code, body)
				}
				assertScimResourceUnchanged(t, h, tokenStr, resourcePath, before)
			})
		}
	}
}

// createScimGroupForTest は Group を SCIM の POST で作り、その SCIM id を返す。
func createScimGroupForTest(t *testing.T, h scimHarness, tokenStr string, body map[string]any) string {
	t.Helper()
	rec, created := doScimJSON(t, h.echo, http.MethodPost, tokenStr, "/scim/v2/Groups", body)
	if rec.Code != http.StatusCreated {
		t.Fatalf("setup: create group: expected 201, got %d body=%v", rec.Code, created)
	}
	id, _ := created["id"].(string)
	if id == "" {
		t.Fatalf("setup: create group: expected a server-assigned id, got %v", created)
	}
	return id
}

// pathlessPatchOp は path を持たない一つの操作の PATCH 本文を作る。Entra ID の無効化と同じく op の先頭を大文字で送る。
func pathlessPatchOp(op string, value any) map[string]any {
	return map[string]any{
		"schemas":    []string{"urn:ietf:params:scim:api:messages:2.0:PatchOp"},
		"Operations": []map[string]any{{"op": op, "value": value}},
	}
}

// path のない操作を送った後に資源を読み直し、value に挙げた属性だけが変わったことを読む。
//
//spec:covers RFC7644-PATCH-PATH-OPTIONAL: path を省いた add と replace を受け入れ、value の各メンバーを、その名前を path にした操作として適用する。
//spec:covers REQ-SOURCING-004: path を省いた操作の value の各メンバーを、path 付きの操作と同じ許可の一覧で適用し、ほかの属性を変えない。
func TestScimPatchWithoutPath_AppliesEachValueMemberAsItsPath(t *testing.T) {
	targets := scimPatchTargets()
	cases := []struct {
		name    string
		target  int
		op      string
		value   map[string]any
		changed []string
	}{
		{name: "User deactivation", target: 0, op: "Replace", value: map[string]any{"active": false}, changed: []string{"active"}},
		{name: "User userName and active", target: 0, op: "replace", value: map[string]any{"userName": "renamed@example.com", "active": false}, changed: []string{"userName", "active"}},
		{name: "User add of enterprise attributes", target: 0, op: "Add", value: map[string]any{
			enterpriseUserURN: map[string]any{"department": "Engineering", "employeeNumber": "701984"},
		}, changed: []string{enterpriseUserURN, "schemas"}},
		{name: "Group rename", target: 1, op: "Replace", value: map[string]any{"displayName": "Renamed"}, changed: []string{"displayName"}},
	}
	for _, tc := range cases {
		target := targets[tc.target]
		t.Run(tc.name, func(t *testing.T) {
			h := newScimHarness(t)
			tokenStr := issueAllScimToken(t, h.apiTokens)
			resourcePath := target.create(t, h, tokenStr)
			_, before := doScimGet(t, h.echo, tokenStr, resourcePath)

			rec, body := doScimJSON(t, h.echo, http.MethodPatch, tokenStr, resourcePath, pathlessPatchOp(tc.op, tc.value))
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d body=%v", rec.Code, body)
			}
			_, after := doScimGet(t, h.echo, tokenStr, resourcePath)
			for attr, want := range tc.value {
				if !reflect.DeepEqual(after[attr], want) {
					t.Errorf("%s = %v, want %v", attr, after[attr], want)
				}
			}
			for attr, value := range before {
				if attr == "meta" || slices.Contains(tc.changed, attr) {
					continue
				}
				if !reflect.DeepEqual(after[attr], value) {
					t.Errorf("%s changed from %v to %v by a pathless %s", attr, value, after[attr], tc.op)
				}
			}
		})
	}
}

// 拒否の応答と、拒否の後に読み直した資源が拒否の前と同じであることを対で読む。
//
//spec:covers RFC7644-PATCH-PATH-OPTIONAL-INVALID: path を省いた remove を noTarget で、空でないオブジェクトでない value を invalidValue で拒否する。
//spec:covers REQ-SOURCING-004: path を省いた操作の value の未対応の属性を invalidPath、読み取り専用の属性を mutability で拒否し、リソースを変えない。
func TestScimPatchWithoutPath_RefusesAndLeavesTheResourceUnchanged(t *testing.T) {
	cases := []struct {
		name         string
		op           string
		value        map[string]any
		wantScimType string
	}{
		{name: "remove", op: "remove", value: map[string]any{"User": map[string]any{"active": false}, "Group": map[string]any{"displayName": "x"}}, wantScimType: "noTarget"},
		{name: "string value", op: "replace", value: map[string]any{"User": "x", "Group": "x"}, wantScimType: "invalidValue"},
		{name: "empty object", op: "replace", value: map[string]any{"User": map[string]any{}, "Group": map[string]any{}}, wantScimType: "invalidValue"},
		{name: "null value", op: "add", value: map[string]any{"User": nil, "Group": nil}, wantScimType: "invalidValue"},
		{name: "attribute outside the allowlist", op: "replace", value: map[string]any{"User": map[string]any{"nickName": "x"}, "Group": map[string]any{"description": "x"}}, wantScimType: "invalidPath"},
		{name: "readOnly id beside a supported attribute", op: "replace", value: map[string]any{
			"User":  map[string]any{"active": false, "id": "taken-over"},
			"Group": map[string]any{"displayName": "Renamed", "id": "taken-over"},
		}, wantScimType: "mutability"},
		{name: "type-incompatible value", op: "replace", value: map[string]any{"User": map[string]any{"active": "false"}, "Group": map[string]any{"members": "x"}}, wantScimType: "invalidValue"},
		{name: "enterprise extension that is not an object", op: "add", value: map[string]any{"User": map[string]any{enterpriseUserURN: "Engineering"}}, wantScimType: "invalidValue"},
		{name: "enterprise extension on a Group", op: "add", value: map[string]any{"Group": map[string]any{enterpriseUserURN: map[string]any{"department": "Engineering"}}}, wantScimType: "invalidPath"},
	}
	for _, target := range scimPatchTargets() {
		for _, tc := range cases {
			value, applies := tc.value[target.name]
			if !applies {
				continue
			}
			t.Run(target.name+" "+tc.name, func(t *testing.T) {
				h := newScimHarness(t)
				tokenStr := issueAllScimToken(t, h.apiTokens)
				resourcePath := target.create(t, h, tokenStr)
				_, before := doScimGet(t, h.echo, tokenStr, resourcePath)

				rec, body := doScimJSON(t, h.echo, http.MethodPatch, tokenStr, resourcePath, pathlessPatchOp(tc.op, value))
				if rec.Code != http.StatusBadRequest || body["scimType"] != tc.wantScimType {
					t.Fatalf("expected 400 %s, got %d body=%v", tc.wantScimType, rec.Code, body)
				}
				assertScimResourceUnchanged(t, h, tokenStr, resourcePath, before)
			})
		}
	}
}

// Okta は Group の名前を変える replace の value に今の id を含めて送る。今と同じ id は変更ではないので、
// 残りのメンバーだけを適用する。大文字と小文字だけが違う id は別の値として拒否し、資源を変えない。
//
//spec:covers RFC7644-PATCH-PATH-OPTIONAL-ID, RFC7644-PATCH-PATH-OPTIONAL-READ-ONLY: value の id が対象の資源の今の id と大文字と小文字を含めて一致するときだけ無視して残りのメンバーを適用し、一致しない id は mutability で拒否する。
func TestScimPatchWithoutPath_IgnoresTheResourcesOwnID(t *testing.T) {
	cases := []struct {
		name     string
		idMember string
		change   bool
	}{
		{name: "own id beside a supported attribute", idMember: "id", change: true},
		{name: "own id under an upper-case member name", idMember: "ID", change: true},
		{name: "own id alone", idMember: "id", change: false},
	}
	// 各資源で、ほかの属性を巻き込まずに一つだけ変わる属性を選ぶ。User の displayName は name.formatted も変える。
	changes := map[string]map[string]any{"User": {"active": false}, "Group": {"displayName": "Renamed"}}
	for _, target := range scimPatchTargets() {
		change := changes[target.name]
		for _, tc := range cases {
			t.Run(target.name+" "+tc.name, func(t *testing.T) {
				h := newScimHarness(t)
				tokenStr := issueAllScimToken(t, h.apiTokens)
				resourcePath := target.create(t, h, tokenStr)
				_, before := doScimGet(t, h.echo, tokenStr, resourcePath)
				id, _ := before["id"].(string)

				value := map[string]any{tc.idMember: id}
				changed := map[string]any{}
				if tc.change {
					maps.Copy(value, change)
					changed = change
				}

				rec, body := doScimJSON(t, h.echo, http.MethodPatch, tokenStr, resourcePath, pathlessPatchOp("replace", value))
				if rec.Code != http.StatusOK {
					t.Fatalf("expected 200, got %d body=%v", rec.Code, body)
				}
				_, after := doScimGet(t, h.echo, tokenStr, resourcePath)
				for attr, value := range before {
					want, isChanged := changed[attr]
					if attr == "meta" {
						continue
					}
					if !isChanged {
						want = value
					}
					if !reflect.DeepEqual(after[attr], want) {
						t.Errorf("%s = %v, want %v", attr, after[attr], want)
					}
				}
			})
		}
		t.Run(target.name+" id differing only in case", func(t *testing.T) {
			h := newScimHarness(t)
			tokenStr := issueAllScimToken(t, h.apiTokens)
			resourcePath := target.create(t, h, tokenStr)
			_, before := doScimGet(t, h.echo, tokenStr, resourcePath)
			id, _ := before["id"].(string)
			other := strings.ToUpper(id)
			if other == id {
				t.Fatalf("setup: id %q has no letter to change the case of", id)
			}

			value := map[string]any{"id": other}
			maps.Copy(value, change)

			rec, body := doScimJSON(t, h.echo, http.MethodPatch, tokenStr, resourcePath, pathlessPatchOp("replace", value))
			if rec.Code != http.StatusBadRequest || body["scimType"] != "mutability" {
				t.Fatalf("expected 400 mutability, got %d body=%v", rec.Code, body)
			}
			assertScimResourceUnchanged(t, h, tokenStr, resourcePath, before)
		})
	}
}

// scimEmailValues は SCIM の User の emails の value を並べる。
func scimEmailValues(user map[string]any) []string {
	emails, _ := user["emails"].([]any)
	values := make([]string, 0, len(emails))
	for _, raw := range emails {
		email, _ := raw.(map[string]any)
		value, _ := email["value"].(string)
		values = append(values, value)
	}
	return values
}

// 一致する要素のない replace は、条件が要素を一つに決めるときだけ要素を作る。メールアドレスのない User の
// 作成直後に Entra ID が送る形と、条件から要素を作れない形を、同じ User の状態から比べる。
//
//spec:covers RFC7644-VALUE-PATH-CREATE-ON-NO-MATCH: 一致する要素のない add と replace は、eq を and でつないだ条件なら要素を作って適用し、そうでなければ noTarget で拒否して資源を変えない
func TestScimPatchValuePath_CreatesOrRefusesWithoutAMatch(t *testing.T) {
	cases := []struct {
		name string
		op   string
		path string
		// wantEmails は適用した後の emails の value である。nil なら noTarget の拒否を期待する。
		wantEmails []string
		value      any
	}{
		{name: "replace of a work sub-attribute", op: "Replace", path: `emails[type eq "work"].value`, value: "new@example.com", wantEmails: []string{"new@example.com"}},
		{name: "add of a work sub-attribute", op: "add", path: `emails[type eq "work"].value`, value: "new@example.com", wantEmails: []string{"new@example.com"}},
		{name: "replace of an element selected by two equalities", op: "replace", path: `emails[type eq "work" and primary eq true]`, value: map[string]any{"value": "new@example.com"}, wantEmails: []string{"new@example.com"}},
		{name: "or does not decide one element", op: "replace", path: `emails[type eq "work" or type eq "home"].value`, value: "new@example.com"},
		{name: "co does not decide one element", op: "replace", path: `emails[value co "example"].value`, value: "new@example.com"},
		{name: "not does not decide one element", op: "replace", path: `emails[not (type eq "home")].value`, value: "new@example.com"},
		{name: "two values for one sub-attribute", op: "replace", path: `emails[type eq "work" and type eq "home"].value`, value: "new@example.com"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newScimHarness(t)
			tokenStr := issueAllScimToken(t, h.apiTokens)
			resourcePath := "/scim/v2/Users/" + createScimUserForTest(t, h.echo, tokenStr, map[string]any{"userName": "no-email@example.com"})
			_, before := doScimGet(t, h.echo, tokenStr, resourcePath)

			rec, body := doScimJSON(t, h.echo, http.MethodPatch, tokenStr, resourcePath, patchOp(tc.op, tc.path, tc.value))
			if tc.wantEmails == nil {
				if rec.Code != http.StatusBadRequest || body["scimType"] != "noTarget" {
					t.Fatalf("expected 400 noTarget, got %d body=%v", rec.Code, body)
				}
				assertScimResourceUnchanged(t, h, tokenStr, resourcePath, before)
				return
			}
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d body=%v", rec.Code, body)
			}
			if _, after := doScimGet(t, h.echo, tokenStr, resourcePath); !slices.Equal(scimEmailValues(after), tc.wantEmails) {
				t.Errorf("emails = %v after the PATCH, want %v", after["emails"], tc.wantEmails)
			}
		})
	}
}

// 返す emails の一要素（type=work、primary=true）に操作を適用し、射影し直した結果を読む。
//
//spec:covers RFC7644-VALUE-PATH-PATCH-APPLY, RFC7644-VALUE-PATH-REMOVE-NO-MATCH: emails の valuePath の replace、add、remove が、一致した要素だけに適用され、一致のない remove は資源を変えずに成功すること,
//spec:covers REQ-SOURCING-006: emails の要素を選ぶ PATCH の結果を同じ順位で射影し直し、primary の既存の要素より後の home の要素は User.email を変えないこと
func TestScimPatchValuePath_AppliesToTheProjectedEmail(t *testing.T) {
	cases := []struct {
		name       string
		op         string
		path       string
		value      any
		wantEmails []string
	}{
		{name: "replace of the work value", op: "replace", path: `emails[type eq "work"].value`, value: "next@example.com", wantEmails: []string{"next@example.com"}},
		{name: "case-insensitive match on the value", op: "replace", path: `emails[value eq "TARGET@example.com"].value`, value: "next@example.com", wantEmails: []string{"next@example.com"}},
		{name: "replace of the whole element", op: "replace", path: `emails[primary eq true]`, value: map[string]any{"value": "next@example.com", "type": "work"}, wantEmails: []string{"next@example.com"}},
		{name: "remove of the selected element", op: "remove", path: `emails[type eq "work"]`, wantEmails: []string{}},
		{name: "remove of the value sub-attribute", op: "remove", path: `emails[type eq "work"].value`, wantEmails: []string{}},
		{name: "remove without a match", op: "remove", path: `emails[type eq "home"]`, wantEmails: []string{"target@example.com"}},
		{name: "home element ranks below the primary one", op: "replace", path: `emails[type eq "home"].value`, value: "home@example.com", wantEmails: []string{"target@example.com"}},
		{name: "a new primary element resets the old primary", op: "replace", path: `emails[type eq "home"]`, value: map[string]any{"value": "home@example.com", "type": "home", "primary": true}, wantEmails: []string{"home@example.com"}},
		{name: "remove of the type keeps the address", op: "remove", path: `emails[type eq "work"].type`, wantEmails: []string{"target@example.com"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newScimHarness(t)
			tokenStr := issueAllScimToken(t, h.apiTokens)
			resourcePath := scimPatchTargets()[0].create(t, h, tokenStr)
			_, before := doScimGet(t, h.echo, tokenStr, resourcePath)

			rec, body := doScimJSON(t, h.echo, http.MethodPatch, tokenStr, resourcePath, patchOp(tc.op, tc.path, tc.value))
			if rec.Code != http.StatusOK {
				t.Fatalf("expected 200, got %d body=%v", rec.Code, body)
			}
			_, after := doScimGet(t, h.echo, tokenStr, resourcePath)
			if got := scimEmailValues(after); !slices.Equal(got, tc.wantEmails) {
				t.Errorf("emails = %v after the PATCH, want %v", after["emails"], tc.wantEmails)
			}
			for attr, value := range before {
				if attr == "emails" || attr == "meta" {
					continue
				}
				if !reflect.DeepEqual(after[attr], value) {
					t.Errorf("%s changed from %v to %v by a PATCH of %s", attr, value, after[attr], tc.path)
				}
			}
		})
	}
}

// members の valuePath の remove は、条件を満たすメンバーだけを外す。三人のうち二人を名指し、残る一人を読む。
//
//spec:covers RFC7644-VALUE-PATH-PATCH-APPLY, RFC7644-VALUE-PATH-REMOVE-NO-MATCH: members の valuePath の remove が条件を満たすメンバーだけを外し、一致のない remove はメンバーを変えずに成功すること
func TestScimPatchValuePath_RemovesOnlyTheSelectedMembers(t *testing.T) {
	h := newScimHarness(t)
	tokenStr := issueAllScimToken(t, h.apiTokens)
	a := createScimUserForTest(t, h.echo, tokenStr, map[string]any{"userName": "a@example.com"})
	b := createScimUserForTest(t, h.echo, tokenStr, map[string]any{"userName": "b@example.com"})
	c := createScimUserForTest(t, h.echo, tokenStr, map[string]any{"userName": "c@example.com"})
	groupPath := "/scim/v2/Groups/" + createScimGroupForTest(t, h, tokenStr, map[string]any{
		"displayName": "Three",
		"members":     []map[string]any{{"value": a}, {"value": b}, {"value": c}},
	})

	rec, body := doScimJSON(t, h.echo, http.MethodPatch, tokenStr, groupPath, patchOp("remove", `members[value eq "`+a+`" or value eq "`+c+`"]`, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d body=%v", rec.Code, body)
	}
	if _, got := doScimGet(t, h.echo, tokenStr, groupPath); !sameMembers(memberValues(got), b) {
		t.Fatalf("members = %v after the PATCH, want only %s", memberValues(got), b)
	}

	rec, body = doScimJSON(t, h.echo, http.MethodPatch, tokenStr, groupPath, patchOp("remove", `members[value eq "`+a+`"]`, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("remove without a match: expected 200, got %d body=%v", rec.Code, body)
	}
	if _, got := doScimGet(t, h.echo, tokenStr, groupPath); !sameMembers(memberValues(got), b) {
		t.Fatalf("members = %v after a remove without a match, want %s kept", memberValues(got), b)
	}
}

// 拒否の応答と、拒否の後に読み直した資源が拒否の前と同じであることを対で読む。
//
//spec:covers RFC7644-VALUE-PATH-INVALID-FILTER, RFC7644-VALUE-PATH-INVALID-PATH: 角括弧の中の誤りを invalidFilter、許可にない親の属性と副属性、閉じ括弧の後の誤り、members の valuePath への add と replace を invalidPath で拒否し、資源を変えない
func TestScimPatchValuePath_RefusesMalformedPathsAndLeavesTheResourceUnchanged(t *testing.T) {
	cases := []struct {
		target       int
		name         string
		op           string
		path         string
		value        any
		wantScimType string
	}{
		{target: 0, name: "sub-attribute outside the allowlist in the filter", op: "replace", path: `emails[display eq "x"].value`, value: "x@example.com", wantScimType: "invalidFilter"},
		{target: 0, name: "unsupported operator in the filter", op: "replace", path: `emails[type gt "work"].value`, value: "x@example.com", wantScimType: "invalidFilter"},
		{target: 0, name: "malformed filter", op: "replace", path: `emails[type eq].value`, value: "x@example.com", wantScimType: "invalidFilter"},
		{target: 0, name: "nested value path", op: "replace", path: `emails[type[value eq "x"]].value`, value: "x@example.com", wantScimType: "invalidFilter"},
		{target: 0, name: "unclosed bracket", op: "replace", path: `emails[type eq "work"`, value: "x@example.com", wantScimType: "invalidPath"},
		{target: 0, name: "sub-attribute outside the allowlist after the bracket", op: "replace", path: `emails[type eq "work"].display`, value: "x", wantScimType: "invalidPath"},
		{target: 0, name: "trailing input after the bracket", op: "replace", path: `emails[type eq "work"]value`, value: "x", wantScimType: "invalidPath"},
		{target: 0, name: "unsupported multi-valued attribute", op: "replace", path: `phoneNumbers[type eq "work"].value`, value: "x", wantScimType: "invalidPath"},
		{target: 0, name: "single-valued attribute", op: "replace", path: `userName[value eq "x"]`, value: "x", wantScimType: "invalidPath"},
		{target: 0, name: "non-string value sub-attribute", op: "replace", path: `emails[type eq "work"].value`, value: 42, wantScimType: "invalidValue"},
		{target: 0, name: "non-boolean primary sub-attribute", op: "replace", path: `emails[type eq "work"].primary`, value: "yes", wantScimType: "invalidValue"},
		{target: 0, name: "element that is not an object", op: "replace", path: `emails[type eq "work"]`, value: "x@example.com", wantScimType: "invalidValue"},
		{target: 1, name: "add to selected members", op: "add", path: `members[type eq "User"]`, value: []any{map[string]any{"value": "x"}}, wantScimType: "invalidPath"},
		{target: 1, name: "replace of selected members", op: "replace", path: `members[type eq "User"]`, value: []any{map[string]any{"value": "x"}}, wantScimType: "invalidPath"},
		{target: 1, name: "sub-attribute of selected members", op: "remove", path: `members[type eq "User"].value`, wantScimType: "invalidPath"},
		{target: 1, name: "sub-attribute outside the allowlist in the members filter", op: "remove", path: `members[display eq "x"]`, wantScimType: "invalidFilter"},
	}
	targets := scimPatchTargets()
	for _, tc := range cases {
		target := targets[tc.target]
		t.Run(target.name+" "+tc.name, func(t *testing.T) {
			h := newScimHarness(t)
			tokenStr := issueAllScimToken(t, h.apiTokens)
			resourcePath := target.create(t, h, tokenStr)
			_, before := doScimGet(t, h.echo, tokenStr, resourcePath)

			rec, body := doScimJSON(t, h.echo, http.MethodPatch, tokenStr, resourcePath, patchOp(tc.op, tc.path, tc.value))
			if rec.Code != http.StatusBadRequest || body["scimType"] != tc.wantScimType {
				t.Fatalf("expected 400 %s, got %d body=%v", tc.wantScimType, rec.Code, body)
			}
			assertScimResourceUnchanged(t, h, tokenStr, resourcePath, before)
		})
	}
}
