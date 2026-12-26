package domain

import (
	"errors"
	"strings"
	"testing"
)

// TestDataExportTargetKind_Valid: scenario
// "管理者はリソースをフィルタして CSV に安全にエクスポートできる" の対象種別。
func TestDataExportTargetKind_Valid(t *testing.T) {
	for _, k := range []DataExportTargetKind{ExportTargetUser, ExportTargetGroup, ExportTargetGroupMembership} {
		if !k.Valid() {
			t.Errorf("DataExportTargetKind(%q).Valid() = false, want true", k)
		}
	}
	if DataExportTargetKind("password_dump").Valid() {
		t.Error("unknown target kind must be invalid")
	}
}

// TestValidateExportColumns: model DataExportRequest の列は対象種別の
// allowlist の部分集合に限る (scenario extension "allowlist 外の key" → invalid_columns)。
func TestValidateExportColumns(t *testing.T) {
	if err := ValidateExportColumns(ExportTargetUser, []string{"preferred_username", "email"}); err != nil {
		t.Fatalf("valid subset rejected: %v", err)
	}
	if err := ValidateExportColumns(ExportTargetUser, nil); !errors.Is(err, ErrInvalidExportColumns) {
		t.Errorf("empty columns: got %v, want ErrInvalidExportColumns", err)
	}
	// sensitive/allowlist 外の列は常に拒否される (password_hash は allowlist に存在しない)。
	if err := ValidateExportColumns(ExportTargetUser, []string{"preferred_username", "password_hash"}); !errors.Is(err, ErrInvalidExportColumns) {
		t.Errorf("allowlist 外の列: got %v, want ErrInvalidExportColumns", err)
	}
	if err := ValidateExportColumns(ExportTargetUser, []string{"email", "email"}); !errors.Is(err, ErrInvalidExportColumns) {
		t.Errorf("duplicate columns: got %v, want ErrInvalidExportColumns", err)
	}
	if err := ValidateExportColumns(DataExportTargetKind("bogus"), []string{"id"}); !errors.Is(err, ErrInvalidExportTarget) {
		t.Errorf("unknown target: got %v, want ErrInvalidExportTarget", err)
	}
}

// TestColumnsForTarget_NoSensitiveColumns: allowlist に sensitive 値の列を
// 一切含めない。
func TestColumnsForTarget_NoSensitiveColumns(t *testing.T) {
	banned := []string{"password", "password_hash", "secret", "token", "recovery", "mfa_secret", "totp"}
	for _, kind := range []DataExportTargetKind{ExportTargetUser, ExportTargetGroup, ExportTargetGroupMembership} {
		cols, ok := ColumnsForTarget(kind)
		if !ok || len(cols) == 0 {
			t.Fatalf("ColumnsForTarget(%q) empty", kind)
		}
		for _, c := range cols {
			for _, b := range banned {
				if strings.Contains(c.Key, b) {
					t.Errorf("target %q exposes sensitive column %q", kind, c.Key)
				}
			}
		}
	}
}
