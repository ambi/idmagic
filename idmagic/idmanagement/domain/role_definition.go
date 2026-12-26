package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// RoleDefinition はテナントが User と Group に割り当てられるロールの定義である。
// User と Group は定義の ID ではなく Name を保存し、その文字列が roles クレームになる。
type RoleDefinition struct {
	ID          string
	TenantID    string
	Name        string
	Description string
	BuiltIn     bool
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

const (
	// MaxRoleDefinitions は組み込みの定義を含む、テナントあたりの定義の上限である。
	MaxRoleDefinitions = 1000
	// MaxRoleNameLength と MaxRoleDescriptionLength は新しく作る定義の上限である。
	MaxRoleNameLength        = 120
	MaxRoleDescriptionLength = 500
	// BuiltInRoleDefinitionIDPrefix に名前を続けた値が組み込みの定義の ID である。
	BuiltInRoleDefinitionIDPrefix = "builtin:"
)

// ErrInvalidRoleDefinition は名前の規則か説明の長さに合わない定義の作成と更新で返る。
var ErrInvalidRoleDefinition = errors.New("invalid role definition")

// builtInRoles は製品が説明を持つ組み込みの定義を名前の昇順に並べたものである。
var builtInRoles = []struct{ name, description string }{
	{"admin", "テナント全体の管理権限。管理コンソールと管理 API でテナントのすべての設定と利用者を変更できる。"},
	{"system_admin", "制御面の管理権限。制御面テナントの利用者だけが持ち、テナントの作成と管理を行える。"},
}

// BuiltInRoleDefinitions は tenantID の一覧に含める組み込みの定義を返す。組み込みの定義は保存しない。
func BuiltInRoleDefinitions(tenantID string) []RoleDefinition {
	out := make([]RoleDefinition, len(builtInRoles))
	for i, role := range builtInRoles {
		out[i] = RoleDefinition{
			ID: BuiltInRoleDefinitionIDPrefix + role.name, TenantID: tenantID,
			Name: role.name, Description: role.description, BuiltIn: true,
		}
	}
	return out
}

// IsBuiltInRoleDefinitionID は id が組み込みの定義を指すかを返す。
func IsBuiltInRoleDefinitionID(id string) bool {
	for _, role := range builtInRoles {
		if id == BuiltInRoleDefinitionIDPrefix+role.name {
			return true
		}
	}
	return false
}

// ValidateNewRoleDefinition は新しく作る定義の名前と説明を検査し、前後の空白を除いた値を返す。
// 名前の規則は Microsoft Entra ID の App role の value と同じである。導入前から保存されていた
// ロールの取り込みはこの検査を通さない。
func ValidateNewRoleDefinition(name, description string) (string, string, error) {
	name = strings.TrimSpace(name)
	description = strings.TrimSpace(description)
	if name == "" || len(name) > MaxRoleNameLength {
		return "", "", fmt.Errorf("%w: name must be 1 to %d characters", ErrInvalidRoleDefinition, MaxRoleNameLength)
	}
	if name[0] == '.' {
		return "", "", fmt.Errorf("%w: name must not start with a dot", ErrInvalidRoleDefinition)
	}
	for i := 0; i < len(name); i++ {
		if !roleNameByte(name[i]) {
			return "", "", fmt.Errorf("%w: name contains a character outside the allowed set", ErrInvalidRoleDefinition)
		}
	}
	if err := ValidateRoleDescription(description); err != nil {
		return "", "", err
	}
	return name, description, nil
}

// ValidateRoleDescription は説明の長さを文字数で検査する。
func ValidateRoleDescription(description string) error {
	if utf8.RuneCountInString(description) > MaxRoleDescriptionLength {
		return fmt.Errorf("%w: description must be at most %d characters", ErrInvalidRoleDefinition, MaxRoleDescriptionLength)
	}
	return nil
}

func roleNameByte(b byte) bool {
	switch {
	case 'a' <= b && b <= 'z', 'A' <= b && b <= 'Z', '0' <= b && b <= '9':
		return true
	}
	return strings.IndexByte(":!#$%&'()*+,-./;<=>?@[]^_`{|}~", b) >= 0
}

// RoleNameConflicts は name が既存の定義のどれかと大文字と小文字を区別せずに一致するかを返す。
// 名前は ASCII に限るので、ASCII の畳み込みで比べる。
func RoleNameConflicts(existing []RoleDefinition, name string) bool {
	for _, def := range existing {
		if strings.EqualFold(def.Name, name) {
			return true
		}
	}
	return false
}
