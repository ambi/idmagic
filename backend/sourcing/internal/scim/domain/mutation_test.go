package domain_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	scimdomain "github.com/ambi/idmagic/backend/sourcing/internal/scim/domain"
)

// ParseUserWrite: userName は必須 (RFC7643-CORE-RESOURCES)。
// interfaces.CreateScimUser / UpdateScimUser
func TestParseUserWriteRequiresUserName(t *testing.T) {
	_, err := scimdomain.ParseUserWrite(map[string]any{})
	if err == nil {
		t.Fatal("expected error for missing userName")
	}
	var mutErr *scimdomain.MutationError
	if !isMutationError(err, &mutErr) {
		t.Fatalf("expected *domain.MutationError, got %T: %v", err, err)
	}
	if mutErr.ScimType != "invalidValue" {
		t.Errorf("ScimType = %q, want invalidValue", mutErr.ScimType)
	}
}

//spec:covers REQ-SOURCING-025: 名前の優先順位、明示的な空、null と省略を区別し、選択されない属性を含めて型を検証する。
func TestParseUserWriteCanonicalName(t *testing.T) {
	for _, test := range []struct {
		name string
		body map[string]any
		want string
	}{
		{"display only", map[string]any{"displayName": "Display"}, "Display"},
		{"formatted only", map[string]any{"name": map[string]any{"formatted": "Formatted"}}, "Formatted"},
		{"formatted wins", map[string]any{"displayName": "Display", "name": map[string]any{"formatted": "Formatted"}}, "Formatted"},
		{"explicit empty wins", map[string]any{"displayName": "Display", "name": map[string]any{"formatted": ""}}, ""},
		{"null formatted is unassigned", map[string]any{"displayName": "Display", "name": map[string]any{"formatted": nil}}, "Display"},
		{"null name is unassigned", map[string]any{"displayName": "Display", "name": nil}, "Display"},
		{"null display", map[string]any{"displayName": nil}, ""},
		{"empty display", map[string]any{"displayName": ""}, ""},
		{"both omitted", map[string]any{}, ""},
		{"both null", map[string]any{"displayName": nil, "name": map[string]any{"formatted": nil}}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			test.body["userName"] = "name-projection"
			write, err := scimdomain.ParseUserWrite(test.body)
			if err != nil || write.Formatted != test.want {
				t.Fatalf("name=%q error=%v, want %q", write.Formatted, err, test.want)
			}
		})
	}
	for _, body := range []map[string]any{
		{"displayName": 42},
		{"displayName": true},
		{"displayName": []any{"Display"}},
		{"displayName": map[string]any{"value": "Display"}},
		{"displayName": 42, "name": map[string]any{"formatted": "Valid"}},
		{"displayName": "Valid", "name": map[string]any{"formatted": 42}},
	} {
		body["userName"] = "invalid-name"
		write, err := scimdomain.ParseUserWrite(body)
		var mutation *scimdomain.MutationError
		if !errors.As(err, &mutation) || mutation.ScimType != "invalidValue" || write != (scimdomain.UserWrite{}) {
			t.Errorf("input=%v write=%+v error=%v, want invalidValue and no partial write", body, write, err)
		}
	}
}

// 省略した mutable 属性は既定値にリセットされる (PUT full-replace semantics)。
func TestParseUserWriteDefaultsOmittedAttributes(t *testing.T) {
	w, err := scimdomain.ParseUserWrite(map[string]any{"userName": "bjensen"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if w.UserName != "bjensen" {
		t.Errorf("UserName = %q, want bjensen", w.UserName)
	}
	if w.GivenName != "" || w.FamilyName != "" || w.Formatted != "" || w.Email != "" {
		t.Errorf("expected omitted attributes to default empty, got %+v", w)
	}
	if !w.Active {
		t.Errorf("expected Active to default true, got false")
	}
}

// 明示された値は defaults を上書きする。
func TestParseUserWriteExplicitValues(t *testing.T) {
	body := map[string]any{
		"userName": "bjensen",
		"name": map[string]any{
			"givenName":  "Barbara",
			"familyName": "Jensen",
			"formatted":  "Barbara Jensen",
		},
		"emails": []any{
			map[string]any{"value": "bjensen@example.com", "primary": true},
		},
		"active": false,
	}
	w, err := scimdomain.ParseUserWrite(body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if w.GivenName != "Barbara" || w.FamilyName != "Jensen" || w.Formatted != "Barbara Jensen" {
		t.Errorf("unexpected name fields: %+v", w)
	}
	if w.Email != "bjensen@example.com" {
		t.Errorf("Email = %q, want bjensen@example.com", w.Email)
	}
	if w.Active {
		t.Error("expected Active=false to be honored")
	}
}

// canonical email へ投影する。
//
//spec:covers REQ-SOURCING-006: SCIM multi-valued emails は primary、work、wire order の順で
//spec:covers EX-SOURCING-006-03, EX-SOURCING-006-04: primary がなければ大文字小文字を問わず最初の work を、work もなければ通信上で最初の要素を正規メールアドレスに選ぶ。
func TestProjectCanonicalEmailPriority(t *testing.T) {
	tests := []struct {
		name   string
		emails []any
		want   string
	}{
		{
			name: "primary wins over earlier work",
			emails: []any{
				map[string]any{"value": "work@example.com", "type": "work"},
				map[string]any{"value": "primary@example.com", "type": "home", "primary": true},
			},
			want: "primary@example.com",
		},
		{
			name: "work is case insensitive fallback",
			emails: []any{
				map[string]any{"value": "home@example.com", "type": "home"},
				map[string]any{"value": "work@example.com", "type": "WoRk"},
			},
			want: "work@example.com",
		},
		{
			name: "wire order is final fallback",
			emails: []any{
				map[string]any{"value": "first@example.com", "type": "home"},
				map[string]any{"value": "second@example.com", "type": "other"},
			},
			want: "first@example.com",
		},
		{name: "empty list clears canonical email", emails: []any{}, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := scimdomain.ProjectCanonicalEmail(tt.emails)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("ProjectCanonicalEmail() = %q, want %q", got, tt.want)
			}
		})
	}
}

//spec:covers REQ-SOURCING-006: 選ばれない element も含めて配列全体を先に検証する。
func TestProjectCanonicalEmailRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name   string
		emails []any
	}{
		{name: "multiple primary", emails: []any{
			map[string]any{"value": "one@example.com", "primary": true},
			map[string]any{"value": "two@example.com", "primary": true},
		}},
		{name: "non object element", emails: []any{"one@example.com"}},
		{name: "missing value", emails: []any{map[string]any{"type": "work"}}},
		{name: "blank value", emails: []any{map[string]any{"value": "  "}}},
		{name: "non string value", emails: []any{map[string]any{"value": 42}}},
		{name: "non string type", emails: []any{map[string]any{"value": "one@example.com", "type": 42}}},
		{name: "non boolean primary", emails: []any{map[string]any{"value": "one@example.com", "primary": "true"}}},
		{name: "invalid unselected element", emails: []any{
			map[string]any{"value": "primary@example.com", "primary": true},
			map[string]any{"value": 42},
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := scimdomain.ProjectCanonicalEmail(tt.emails)
			assertMutationError(t, err, "invalidValue")
		})
	}
}

//spec:covers REQ-SOURCING-006: POST/PUT body の未対応 complex core 属性は、値があれば silent に捨てず拒否する。
func TestParseUserWriteRejectsUnsupportedComplexAttributes(t *testing.T) {
	values := map[string]any{
		"element":      []any{map[string]any{"value": "+1 555 0100"}},
		"null element": []any{nil},
		"empty object": map[string]any{},
		"string":       "",
	}
	for _, attr := range []string{"phoneNumbers", "addresses"} {
		for name, value := range values {
			t.Run(attr+" "+name, func(t *testing.T) {
				_, err := scimdomain.ParseUserWrite(map[string]any{"userName": "bjensen", attr: value})
				assertMutationError(t, err, "invalidValue")
			})
		}
	}
}

// RFC 7643 §2.5 は未割り当て、null、空の配列を同じ状態とみなす。
//
//spec:covers REQ-SOURCING-006: POST/PUT body の null と空の配列の phoneNumbers、addresses を、属性を省いた body と同じに解析する。
func TestParseUserWriteTreatsUnassignedUnsupportedAttributesAsOmitted(t *testing.T) {
	omitted, err := scimdomain.ParseUserWrite(map[string]any{"userName": "bjensen"})
	if err != nil {
		t.Fatal(err)
	}
	for _, attr := range []string{"phoneNumbers", "addresses"} {
		for name, value := range map[string]any{"null": nil, "empty array": []any{}} {
			t.Run(attr+" "+name, func(t *testing.T) {
				got, err := scimdomain.ParseUserWrite(map[string]any{"userName": "bjensen", attr: value})
				if err != nil {
					t.Fatalf("ParseUserWrite: %v", err)
				}
				if !reflect.DeepEqual(got, omitted) {
					t.Errorf("ParseUserWrite = %+v, want %+v as if %s were omitted", got, omitted, attr)
				}
			})
		}
	}
}

// POST/PUT body から解析する。manager は value オブジェクトと文字列の両方を許可する。
//
//spec:covers REQ-SOURCING-007: enterprise extension の employeeNumber/department/manager を
func TestParseUserWriteEnterpriseExtension(t *testing.T) {
	t.Run("value object form", func(t *testing.T) {
		body := map[string]any{
			"userName": "bjensen",
			scimdomain.EnterpriseUserSchemaURN: map[string]any{
				"employeeNumber": "701984",
				"department":     "Tour Operations",
				"manager":        map[string]any{"value": "scim_manager1"},
			},
		}
		w, err := scimdomain.ParseUserWrite(body)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if w.EmployeeNumber != "701984" || w.Department != "Tour Operations" || w.ManagerValue != "scim_manager1" {
			t.Errorf("unexpected enterprise extension fields: %+v", w)
		}
	})

	t.Run("manager as bare string (Entra quirk)", func(t *testing.T) {
		body := map[string]any{
			"userName": "bjensen",
			scimdomain.EnterpriseUserSchemaURN: map[string]any{
				"manager": "scim_manager1",
			},
		}
		w, err := scimdomain.ParseUserWrite(body)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if w.ManagerValue != "scim_manager1" {
			t.Errorf("ManagerValue = %q, want scim_manager1", w.ManagerValue)
		}
	})

	t.Run("omitted extension defaults empty", func(t *testing.T) {
		w, err := scimdomain.ParseUserWrite(map[string]any{"userName": "bjensen"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if w.EmployeeNumber != "" || w.Department != "" || w.ManagerValue != "" {
			t.Errorf("expected omitted enterprise extension to default empty, got %+v", w)
		}
	})
}

//spec:covers REQ-SOURCING-007: 不正な enterprise extension は invalidValue で拒否する。
func TestParseUserWriteRejectsInvalidEnterpriseExtension(t *testing.T) {
	tests := []struct {
		name string
		ext  any
	}{
		{"extension not an object", "not-an-object"},
		{"employeeNumber not a string", map[string]any{"employeeNumber": 42}},
		{"department not a string", map[string]any{"department": 42}},
		{"manager missing value", map[string]any{"manager": map[string]any{}}},
		{"manager blank string", map[string]any{"manager": "  "}},
		{"manager wrong type", map[string]any{"manager": 42}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := map[string]any{
				"userName":                         "bjensen",
				scimdomain.EnterpriseUserSchemaURN: tt.ext,
			}
			_, err := scimdomain.ParseUserWrite(body)
			assertMutationError(t, err, "invalidValue")
		})
	}
}

//spec:covers REQ-SOURCING-006: PATCH emails は domain validation 中に canonical value へ解決する。
func TestParseUserPatchOpsProjectsCanonicalEmail(t *testing.T) {
	body := map[string]any{
		"Operations": []any{map[string]any{
			"op":   "replace",
			"path": "emails",
			"value": []any{
				map[string]any{"value": "home@example.com", "type": "home"},
				map[string]any{"value": "work@example.com", "type": "work"},
			},
		}},
	}
	ops, err := scimdomain.ParseUserPatchOps(testResourceID, body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got, ok := ops[0].Value.(string); !ok || got != "work@example.com" {
		t.Fatalf("projected Value = %#v, want work@example.com", ops[0].Value)
	}
}

//spec:covers RFC7644-PATCH: PATCH は allowlist に閉じた path だけを受け付ける。
func TestParseUserPatchOpsAllowedPath(t *testing.T) {
	body := map[string]any{
		"Operations": []any{
			map[string]any{"op": "replace", "path": "active", "value": false},
		},
	}
	ops, err := scimdomain.ParseUserPatchOps(testResourceID, body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ops) != 1 || ops[0].Attr != scimdomain.UserAttrActive || ops[0].Op != "replace" {
		t.Fatalf("unexpected ops: %+v", ops)
	}
}

// 未対応 path は invalidPath。
func TestParseUserPatchOpsRejectsUnknownPath(t *testing.T) {
	body := map[string]any{
		"Operations": []any{
			map[string]any{"op": "replace", "path": "nickName", "value": "x"},
		},
	}
	_, err := scimdomain.ParseUserPatchOps(testResourceID, body)
	assertMutationError(t, err, "invalidPath")
}

// readOnly 属性 (id/meta/schemas) への書込みは mutability。
func TestParseUserPatchOpsRejectsReadOnlyPath(t *testing.T) {
	for _, path := range []string{"id", "meta", "schemas"} {
		body := map[string]any{
			"Operations": []any{
				map[string]any{"op": "replace", "path": path, "value": "x"},
			},
		}
		_, err := scimdomain.ParseUserPatchOps(testResourceID, body)
		assertMutationError(t, err, "mutability")
	}
}

// add/replace/remove 以外の op は invalidValue。
func TestParseUserPatchOpsRejectsUnknownOp(t *testing.T) {
	body := map[string]any{
		"Operations": []any{
			map[string]any{"op": "delete", "path": "active", "value": true},
		},
	}
	_, err := scimdomain.ParseUserPatchOps(testResourceID, body)
	assertMutationError(t, err, "invalidValue")
}

// 完全パスの両方を受け付ける。
//
//spec:covers REQ-SOURCING-007: enterprise extension PATCH path は bare 名と URN 修飾済みの
func TestParseUserPatchOpsEnterpriseExtensionPaths(t *testing.T) {
	tests := []struct {
		name string
		path string
		attr scimdomain.UserAttr
	}{
		{"bare employeeNumber", "employeeNumber", scimdomain.UserAttrEmployeeNumber},
		{"urn-qualified employeeNumber", scimdomain.EnterpriseUserSchemaURN + ":employeeNumber", scimdomain.UserAttrEmployeeNumber},
		{"bare department", "department", scimdomain.UserAttrDepartment},
		{"urn-qualified department", scimdomain.EnterpriseUserSchemaURN + ":department", scimdomain.UserAttrDepartment},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := map[string]any{
				"Operations": []any{
					map[string]any{"op": "replace", "path": tt.path, "value": "x"},
				},
			}
			ops, err := scimdomain.ParseUserPatchOps(testResourceID, body)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(ops) != 1 || ops[0].Attr != tt.attr {
				t.Fatalf("unexpected ops: %+v", ops)
			}
		})
	}
}

// scim id 文字列へ投影する。
//
//spec:covers REQ-SOURCING-007: PATCH manager は value オブジェクトと文字列の両方を canonical
func TestParseUserPatchOpsProjectsManagerValue(t *testing.T) {
	t.Run("value object form", func(t *testing.T) {
		body := map[string]any{
			"Operations": []any{
				map[string]any{"op": "replace", "path": "manager", "value": map[string]any{"value": "scim_manager1"}},
			},
		}
		ops, err := scimdomain.ParseUserPatchOps(testResourceID, body)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got, ok := ops[0].Value.(string); !ok || got != "scim_manager1" || ops[0].Attr != scimdomain.UserAttrManager {
			t.Fatalf("unexpected op: %+v", ops[0])
		}
	})

	t.Run("bare string form", func(t *testing.T) {
		body := map[string]any{
			"Operations": []any{
				map[string]any{"op": "replace", "path": scimdomain.EnterpriseUserSchemaURN + ":manager", "value": "scim_manager1"},
			},
		}
		ops, err := scimdomain.ParseUserPatchOps(testResourceID, body)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if got, ok := ops[0].Value.(string); !ok || got != "scim_manager1" {
			t.Fatalf("unexpected op: %+v", ops[0])
		}
	})

	t.Run("remove does not require a value", func(t *testing.T) {
		body := map[string]any{
			"Operations": []any{
				map[string]any{"op": "remove", "path": "manager"},
			},
		}
		ops, err := scimdomain.ParseUserPatchOps(testResourceID, body)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(ops) != 1 || ops[0].Attr != scimdomain.UserAttrManager || ops[0].Op != "remove" {
			t.Fatalf("unexpected ops: %+v", ops)
		}
	})

	t.Run("invalid manager value is invalidValue", func(t *testing.T) {
		body := map[string]any{
			"Operations": []any{
				map[string]any{"op": "replace", "path": "manager", "value": map[string]any{}},
			},
		}
		_, err := scimdomain.ParseUserPatchOps(testResourceID, body)
		assertMutationError(t, err, "invalidValue")
	})
}

// active の value は bool でなければならない。
func TestParseUserPatchOpsRejectsWrongValueType(t *testing.T) {
	body := map[string]any{
		"Operations": []any{
			map[string]any{"op": "replace", "path": "active", "value": "yes"},
		},
	}
	_, err := scimdomain.ParseUserPatchOps(testResourceID, body)
	assertMutationError(t, err, "invalidValue")
}

// ParseGroupWrite: displayName は必須。
func TestParseGroupWriteRequiresDisplayName(t *testing.T) {
	_, err := scimdomain.ParseGroupWrite(map[string]any{})
	assertMutationError(t, err, "invalidValue")
}

// members を省略すると空集合になる (PUT full-replace)。
func TestParseGroupWriteDefaultsMembersEmpty(t *testing.T) {
	w, err := scimdomain.ParseGroupWrite(map[string]any{"displayName": "Engineering"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if w.DisplayName != "Engineering" {
		t.Errorf("DisplayName = %q, want Engineering", w.DisplayName)
	}
	if len(w.MemberScimIDs) != 0 {
		t.Errorf("expected empty members, got %v", w.MemberScimIDs)
	}
}

func TestParseGroupWriteMembers(t *testing.T) {
	body := map[string]any{
		"displayName": "Engineering",
		"members": []any{
			map[string]any{"value": "scim_u1"},
			map[string]any{"value": "scim_u2"},
		},
	}
	w, err := scimdomain.ParseGroupWrite(body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(w.MemberScimIDs) != 2 || w.MemberScimIDs[0] != "scim_u1" || w.MemberScimIDs[1] != "scim_u2" {
		t.Errorf("unexpected members: %v", w.MemberScimIDs)
	}
}

//spec:covers REQ-SOURCING-005: Group member は type 省略または User だけを受け付ける。
func TestParseGroupWriteMemberType(t *testing.T) {
	t.Run("accepts case insensitive User", func(t *testing.T) {
		w, err := scimdomain.ParseGroupWrite(map[string]any{
			"displayName": "Engineering",
			"members":     []any{map[string]any{"value": "scim_u1", "type": "uSeR"}},
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(w.MemberScimIDs) != 1 || w.MemberScimIDs[0] != "scim_u1" {
			t.Fatalf("unexpected members: %v", w.MemberScimIDs)
		}
	})

	for _, memberType := range []any{"Group", 42} {
		t.Run("rejects unsupported type", func(t *testing.T) {
			_, err := scimdomain.ParseGroupWrite(map[string]any{
				"displayName": "Engineering",
				"members":     []any{map[string]any{"value": "scim_g1", "type": memberType}},
			})
			assertMutationError(t, err, "invalidValue")
		})
	}
}

//spec:covers REQ-SOURCING-005: PATCH も mutation 適用前に全 member type を検証する。
func TestParseGroupPatchOpsRejectsGroupMemberType(t *testing.T) {
	body := map[string]any{
		"Operations": []any{map[string]any{
			"op":    "add",
			"path":  "members",
			"value": []any{map[string]any{"value": "scim_g1", "type": "Group"}},
		}},
	}
	_, err := scimdomain.ParseGroupPatchOps(testResourceID, body)
	assertMutationError(t, err, "invalidValue")
}

// Group PATCH は displayName / members だけを受け付ける。
func TestParseGroupPatchOpsAllowedPath(t *testing.T) {
	body := map[string]any{
		"Operations": []any{
			map[string]any{"op": "add", "path": "members", "value": []any{
				map[string]any{"value": "scim_u1"},
			}},
		},
	}
	ops, err := scimdomain.ParseGroupPatchOps(testResourceID, body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(ops) != 1 || ops[0].Attr != scimdomain.GroupAttrMembers || ops[0].Op != "add" {
		t.Fatalf("unexpected ops: %+v", ops)
	}
}

func TestParseGroupPatchOpsRejectsUnknownPath(t *testing.T) {
	body := map[string]any{
		"Operations": []any{
			map[string]any{"op": "replace", "path": "description", "value": "x"},
		},
	}
	_, err := scimdomain.ParseGroupPatchOps(testResourceID, body)
	assertMutationError(t, err, "invalidPath")
}

func TestParseGroupPatchOpsRejectsReadOnlyPath(t *testing.T) {
	body := map[string]any{
		"Operations": []any{
			map[string]any{"op": "replace", "path": "meta", "value": "x"},
		},
	}
	_, err := scimdomain.ParseGroupPatchOps(testResourceID, body)
	assertMutationError(t, err, "mutability")
}

func assertMutationError(t *testing.T, err error, wantScimType string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var mutErr *scimdomain.MutationError
	if !isMutationError(err, &mutErr) {
		t.Fatalf("expected *domain.MutationError, got %T: %v", err, err)
	}
	if mutErr.ScimType != wantScimType {
		t.Errorf("ScimType = %q, want %q", mutErr.ScimType, wantScimType)
	}
}

func isMutationError(err error, target **scimdomain.MutationError) bool {
	return errors.As(err, target)
}

// path を省いた操作は、value の各メンバーを path 付きの操作と同じ一件の検査へ通し、決定的な順に並べる。
//
//spec:covers RFC7644-PATCH-PATH-OPTIONAL, RFC7644-PATCH-PATH-OPTIONAL-ENTERPRISE: path を省いた add と replace の value の各メンバーと、Enterprise 拡張の URN の下の各メンバーを、path 付きの操作へ展開する。
//spec:covers REQ-SOURCING-004: path を省いた value の displayName と name は、作成と置換と同じく null でない name.formatted を優先する。
func TestParseUserPatchOpsWithoutPathExpandsTheValue(t *testing.T) {
	pathless := func(value any) map[string]any {
		return map[string]any{"Operations": []any{map[string]any{"op": "Replace", "value": value}}}
	}
	for _, test := range []struct {
		name  string
		value map[string]any
		want  []scimdomain.UserPatchOp
	}{
		{"single attribute", map[string]any{"active": false}, []scimdomain.UserPatchOp{
			{Op: "replace", Attr: scimdomain.UserAttrActive, Value: false},
		}},
		{"members in name order", map[string]any{"userName": "u", "active": true, "name.givenName": "G"}, []scimdomain.UserPatchOp{
			{Op: "replace", Attr: scimdomain.UserAttrActive, Value: true},
			{Op: "replace", Attr: scimdomain.UserAttrGivenName, Value: "G"},
			{Op: "replace", Attr: scimdomain.UserAttrUserName, Value: "u"},
		}},
		{"enterprise extension members", map[string]any{
			scimdomain.EnterpriseUserSchemaURN: map[string]any{"manager": map[string]any{"value": "m"}, "department": "D"},
		}, []scimdomain.UserPatchOp{
			{Op: "replace", Attr: scimdomain.UserAttrDepartment, Value: "D"},
			{Op: "replace", Attr: scimdomain.UserAttrManager, Value: "m"},
		}},
		{"formatted wins over displayName", map[string]any{
			"name": map[string]any{"formatted": "Formatted"}, "displayName": "Display",
		}, []scimdomain.UserPatchOp{
			{Op: "replace", Attr: scimdomain.UserAttrFormatted, Value: "Display"},
			{Op: "replace", Attr: scimdomain.UserAttrName, Value: map[string]any{"formatted": "Formatted"}},
		}},
		{"explicit empty formatted wins", map[string]any{
			"name.formatted": "", "displayName": "Display",
		}, []scimdomain.UserPatchOp{
			{Op: "replace", Attr: scimdomain.UserAttrFormatted, Value: "Display"},
			{Op: "replace", Attr: scimdomain.UserAttrFormatted, Value: ""},
		}},
		{"displayName wins over an unassigned formatted", map[string]any{
			"name": map[string]any{"givenName": "G", "formatted": nil}, "displayName": "Display",
		}, []scimdomain.UserPatchOp{
			{Op: "replace", Attr: scimdomain.UserAttrName, Value: map[string]any{"givenName": "G", "formatted": nil}},
			{Op: "replace", Attr: scimdomain.UserAttrFormatted, Value: "Display"},
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			ops, err := scimdomain.ParseUserPatchOps(testResourceID, pathless(test.value))
			if err != nil || !reflect.DeepEqual(ops, test.want) {
				t.Fatalf("ops=%+v error=%v, want %+v", ops, err, test.want)
			}
		})
	}
}

//spec:covers RFC7644-PATCH-PATH-OPTIONAL-INVALID, RFC7644-PATCH-PATH-OPTIONAL-READ-ONLY: path を省いた remove を noTarget で、空でないオブジェクトでない value を invalidValue で拒否する。
func TestParsePatchOpsWithoutPathRefusals(t *testing.T) {
	for _, test := range []struct {
		name         string
		op           map[string]any
		wantScimType string
	}{
		{"remove", map[string]any{"op": "remove"}, "noTarget"},
		{"remove with a value", map[string]any{"op": "remove", "value": map[string]any{"displayName": "x"}}, "noTarget"},
		{"missing value", map[string]any{"op": "add"}, "invalidValue"},
		{"array value", map[string]any{"op": "add", "value": []any{map[string]any{"displayName": "x"}}}, "invalidValue"},
		{"empty object", map[string]any{"op": "replace", "value": map[string]any{}}, "invalidValue"},
		{"readOnly member", map[string]any{"op": "replace", "value": map[string]any{"displayName": "x", "meta": map[string]any{}}}, "mutability"},
		{"null path is omitted", map[string]any{"op": "remove", "path": nil}, "noTarget"},
		{"empty path is not omitted", map[string]any{"op": "replace", "path": "", "value": map[string]any{"displayName": "x"}}, "invalidPath"},
	} {
		body := map[string]any{"Operations": []any{test.op}}
		_, userErr := scimdomain.ParseUserPatchOps(testResourceID, body)
		_, groupErr := scimdomain.ParseGroupPatchOps(testResourceID, body)
		for kind, err := range map[string]error{"User": userErr, "Group": groupErr} {
			var mutation *scimdomain.MutationError
			if !errors.As(err, &mutation) || mutation.ScimType != test.wantScimType {
				t.Errorf("%s %s: error=%v, want %s", kind, test.name, err, test.wantScimType)
			}
		}
	}
}

func TestParseGroupPatchOpsWithoutPathExpandsTheValue(t *testing.T) {
	members := []any{map[string]any{"value": "u1"}}
	ops, err := scimdomain.ParseGroupPatchOps(testResourceID, map[string]any{"Operations": []any{
		map[string]any{"op": "add", "value": map[string]any{"members": members, "displayName": "G"}},
	}})
	want := []scimdomain.GroupPatchOp{
		{Op: "add", Attr: scimdomain.GroupAttrDisplayName, Value: "G"},
		{Op: "add", Attr: scimdomain.GroupAttrMembers, Value: members},
	}
	if err != nil || !reflect.DeepEqual(ops, want) {
		t.Fatalf("ops=%+v error=%v, want %+v", ops, err, want)
	}
}

// testResourceID は PATCH の対象の資源の SCIM の id として解析へ渡す値である。
const testResourceID = "abf4dd94-a4c0-4f67-89c9-76b03340cb9b"

// Okta が Group の名前の変更で送る形。今と同じ id のメンバーは無視し、残りを path 付きの操作へ展開する。
//
//spec:covers RFC7644-PATCH-PATH-OPTIONAL-ID, RFC7644-PATCH-PATH-OPTIONAL-READ-ONLY: value の id が対象の資源の今の id と大文字と小文字を含めて一致するときだけ無視して残りのメンバーを適用し、一致しない id は mutability で拒否する。
func TestParsePatchOpsWithoutPathDropsTheResourcesOwnID(t *testing.T) {
	pathless := func(value map[string]any) map[string]any {
		return map[string]any{"Operations": []any{map[string]any{"op": "replace", "value": value}}}
	}
	groupOps, err := scimdomain.ParseGroupPatchOps(testResourceID, pathless(map[string]any{"id": testResourceID, "displayName": "Test SCIMv2"}))
	wantGroup := []scimdomain.GroupPatchOp{{Op: "replace", Attr: scimdomain.GroupAttrDisplayName, Value: "Test SCIMv2"}}
	if err != nil || !reflect.DeepEqual(groupOps, wantGroup) {
		t.Errorf("Group ops=%+v error=%v, want %+v", groupOps, err, wantGroup)
	}
	userOps, err := scimdomain.ParseUserPatchOps(testResourceID, pathless(map[string]any{"Id": testResourceID, "active": false}))
	wantUser := []scimdomain.UserPatchOp{{Op: "replace", Attr: scimdomain.UserAttrActive, Value: false}}
	if err != nil || !reflect.DeepEqual(userOps, wantUser) {
		t.Errorf("User ops=%+v error=%v, want %+v", userOps, err, wantUser)
	}

	onlyOwnID := pathless(map[string]any{"id": testResourceID})
	if ops, err := scimdomain.ParseUserPatchOps(testResourceID, onlyOwnID); err != nil || len(ops) != 0 {
		t.Errorf("User own id alone: ops=%+v error=%v, want no operation", ops, err)
	}
	if ops, err := scimdomain.ParseGroupPatchOps(testResourceID, onlyOwnID); err != nil || len(ops) != 0 {
		t.Errorf("Group own id alone: ops=%+v error=%v, want no operation", ops, err)
	}

	for name, id := range map[string]any{
		"another id":                  "taken-over",
		"id differing only in case":   strings.ToUpper(testResourceID),
		"id with surrounding spaces":  " " + testResourceID,
		"id that is not a string":     42.0,
		"id that is null":             nil,
		"id as a single-element list": []any{testResourceID},
	} {
		t.Run(name, func(t *testing.T) {
			body := pathless(map[string]any{"id": id, "displayName": "x"})
			_, userErr := scimdomain.ParseUserPatchOps(testResourceID, body)
			assertMutationError(t, userErr, "mutability")
			_, groupErr := scimdomain.ParseGroupPatchOps(testResourceID, body)
			assertMutationError(t, groupErr, "mutability")
		})
	}

	// path に id を名指した操作は、今と同じ値でも拒否する。
	withPath := map[string]any{"Operations": []any{map[string]any{"op": "replace", "path": "id", "value": testResourceID}}}
	_, err = scimdomain.ParseGroupPatchOps(testResourceID, withPath)
	assertMutationError(t, err, "mutability")
}
