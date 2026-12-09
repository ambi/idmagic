package domain

import (
	"errors"
	"strings"
	"testing"
)

//spec:covers REQ-IDMANAGEMENT-113
func TestValidateNewRoleDefinition(t *testing.T) {
	cases := []struct {
		name, description string
		wantName          string
		valid             bool
	}{
		{name: " catalog:read ", wantName: "catalog:read", valid: true},
		{name: "a", wantName: "a", valid: true},
		{name: strings.Repeat("a", 120), wantName: strings.Repeat("a", 120), valid: true},
		{name: "x:!#$%&'()*+,-./;<=>?@[]^_`{|}~9Z", wantName: "x:!#$%&'()*+,-./;<=>?@[]^_`{|}~9Z", valid: true},
		{name: "", valid: false},
		{name: "   ", valid: false},
		{name: strings.Repeat("a", 121), valid: false},
		{name: "has space", valid: false},
		{name: ".leading-dot", valid: false},
		{name: `quote"`, valid: false},
		{name: `back\slash`, valid: false},
		{name: "ロール", valid: false},
		{name: "tab\tname", valid: false},
		{name: "ok", description: strings.Repeat("あ", 500), wantName: "ok", valid: true},
		{name: "ok", description: strings.Repeat("あ", 501), valid: false},
	}
	for _, tc := range cases {
		name, _, err := ValidateNewRoleDefinition(tc.name, tc.description)
		if tc.valid {
			if err != nil || name != tc.wantName {
				t.Errorf("ValidateNewRoleDefinition(%q) = %q, %v; want %q, nil", tc.name, name, err, tc.wantName)
			}
			continue
		}
		if !errors.Is(err, ErrInvalidRoleDefinition) {
			t.Errorf("ValidateNewRoleDefinition(%q, len %d) error = %v; want ErrInvalidRoleDefinition", tc.name, len(tc.description), err)
		}
	}
}

//spec:covers REQ-IDMANAGEMENT-113
func TestRoleNameConflictsIgnoresCase(t *testing.T) {
	existing := append(BuiltInRoleDefinitions("t1"), RoleDefinition{ID: "r1", TenantID: "t1", Name: "Catalog:Read"})
	for _, name := range []string{"Admin", "SYSTEM_ADMIN", "catalog:read"} {
		if !RoleNameConflicts(existing, name) {
			t.Errorf("RoleNameConflicts(%q) = false; want true", name)
		}
	}
	if RoleNameConflicts(existing, "catalog:write") {
		t.Error("RoleNameConflicts(catalog:write) = true; want false")
	}
}

//spec:covers REQ-IDMANAGEMENT-112
func TestBuiltInRoleDefinitions(t *testing.T) {
	defs := BuiltInRoleDefinitions("t1")
	if len(defs) != 2 || defs[0].Name != "admin" || defs[1].Name != "system_admin" {
		t.Fatalf("BuiltInRoleDefinitions = %+v; want admin and system_admin", defs)
	}
	for _, def := range defs {
		if !def.BuiltIn || def.TenantID != "t1" || def.ID != BuiltInRoleDefinitionIDPrefix+def.Name || def.Description == "" {
			t.Errorf("built-in definition %+v is incomplete", def)
		}
	}
}
