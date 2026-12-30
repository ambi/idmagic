package domain

// User CSV の方言。転送ポリシー、解析器、直列化器、可逆なセル変換は
// idmdomain の種別非依存な CSV 基盤が持ち、ここには User 固有の列の語彙、
// 属性セルの字句形、行計画の型だけを置く。

import (
	"fmt"
	"maps"
	"reflect"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
)

type UserCSVColumnMode string

const (
	UserCSVColumnWritable UserCSVColumnMode = "writable"
	UserCSVColumnReadOnly UserCSVColumnMode = "read_only"
	UserCSVColumnIdentity UserCSVColumnMode = "identity"
)

// UserCSVColumn is a machine-key column definition shared by import and export.
// Attribute is non-nil only for schema-backed attr:<key> (builtin extended
// attribute) or custom:<key> (tenant-defined attribute) columns.
type UserCSVColumn struct {
	Key       string
	Mode      UserCSVColumnMode
	Attribute *UserAttributeDef
}

type UserCSVSchema struct {
	columns map[string]UserCSVColumn
	ordered []UserCSVColumn
}

var builtinUserCSVColumns = []UserCSVColumn{
	{Key: "id", Mode: UserCSVColumnIdentity},
	{Key: "preferred_username", Mode: UserCSVColumnWritable},
	{Key: "name", Mode: UserCSVColumnWritable},
	{Key: "given_name", Mode: UserCSVColumnWritable},
	{Key: "family_name", Mode: UserCSVColumnWritable},
	{Key: "email", Mode: UserCSVColumnWritable},
	{Key: "email_verified", Mode: UserCSVColumnWritable},
	{Key: "roles", Mode: UserCSVColumnWritable},
	{Key: "required_actions", Mode: UserCSVColumnWritable},
	{Key: "mfa_enrolled", Mode: UserCSVColumnReadOnly},
	{Key: "status", Mode: UserCSVColumnReadOnly},
	{Key: "created_at", Mode: UserCSVColumnReadOnly},
	{Key: "updated_at", Mode: UserCSVColumnReadOnly},
}

// builtinUserCSVAttributeKeys is the set of builtin extended attribute keys
// (attributes.go builtinDefs) that resolve to attr:<key> columns instead of
// custom:<key>.
var builtinUserCSVAttributeKeys = func() map[string]struct{} {
	set := make(map[string]struct{}, len(builtinDefs))
	for _, d := range builtinDefs {
		set[d.Key] = struct{}{}
	}
	return set
}()

// NewUserCSVSchema builds the CSV column schema from the effective attribute
// defs (builtin extended attributes + tenant custom attributes, as returned
// by EffectiveUserAttributeSchemaReader). Builtin extended attributes resolve
// to attr:<key> columns; tenant-defined attributes resolve to custom:<key>.
func NewUserCSVSchema(defs []UserAttributeDef) (UserCSVSchema, error) {
	columns := make(map[string]UserCSVColumn, len(builtinUserCSVColumns)+len(defs))
	ordered := make([]UserCSVColumn, 0, len(builtinUserCSVColumns)+len(defs))
	for _, column := range builtinUserCSVColumns {
		columns[column.Key] = column
		ordered = append(ordered, column)
	}
	for _, def := range defs {
		if err := def.Validate(); err != nil {
			return UserCSVSchema{}, err
		}
		prefix := "custom:"
		if _, isBuiltin := builtinUserCSVAttributeKeys[def.Key]; isBuiltin {
			prefix = "attr:"
		}
		key := prefix + def.Key
		if _, exists := columns[key]; exists {
			return UserCSVSchema{}, fmt.Errorf("duplicate user CSV column %q", key)
		}
		copyDef := def
		column := UserCSVColumn{Key: key, Mode: UserCSVColumnWritable, Attribute: &copyDef}
		columns[key] = column
		ordered = append(ordered, column)
	}
	return UserCSVSchema{columns: columns, ordered: ordered}, nil
}

func (s UserCSVSchema) Column(key string) (UserCSVColumn, bool) {
	column, ok := s.columns[key]
	return column, ok
}

func (s UserCSVSchema) Columns() []UserCSVColumn {
	return append([]UserCSVColumn(nil), s.ordered...)
}

// Accepts は共有解析器へ渡す、この方言が受理する機械キーの判定である。
func (s UserCSVSchema) Accepts(key string) bool {
	_, ok := s.columns[key]
	return ok
}

type UserCSVIdentifier struct {
	ID                string
	PreferredUsername string
}

// UserCSVIdentifierOf は 1 行から User の識別子を読み出す。行の型は種別非依存
// なので、識別の規則は方言側の関数として持つ。
func UserCSVIdentifierOf(row idmdomain.CSVRow) (UserCSVIdentifier, idmdomain.CSVErrorCode) {
	id := UserCSVIdentifier{
		ID:                row.TrimmedCell("id"),
		PreferredUsername: row.TrimmedCell("preferred_username"),
	}
	if id.ID == "" && id.PreferredUsername == "" {
		return id, "missing_identifier"
	}
	return id, ""
}

// ParseUserCSVAttributeCell / FormatUserCSVAttributeCell は User 方言の入口であり、
// 字句形そのものは attribute_cell.go の共有実装が持つ。属性値の正規表記は
// 属性の型が決めるものであって、CSV の種別が決めるものではない。
func ParseUserCSVAttributeCell(raw string, def UserAttributeDef) (AttributeValue, bool, error) {
	return ParseAttributeCell(raw, def.Type, def.Required)
}

func FormatUserCSVAttributeCell(value AttributeValue, def UserAttributeDef) (string, error) {
	if err := ValidateAttributeValue(value, def); err != nil {
		return "", err
	}
	return FormatAttributeCell(value)
}

type UserImportAction string

const (
	UserImportCreate    UserImportAction = "created"
	UserImportUpdate    UserImportAction = "updated"
	UserImportUnchanged UserImportAction = "unchanged"
	UserImportRejected  UserImportAction = "rejected"
)

type UserImportRowPlan struct {
	Row        int
	Action     UserImportAction
	Identifier UserCSVIdentifier
	Before     *User
	User       *User
	Error      *idmdomain.CSVError
}

type UserImportPlan struct {
	Rows []UserImportRowPlan
}

type UserImportPlanSummary struct {
	TotalRows     int `json:"total_rows"`
	CreatedRows   int `json:"created_rows"`
	UpdatedRows   int `json:"updated_rows"`
	UnchangedRows int `json:"unchanged_rows"`
	RejectedRows  int `json:"rejected_rows"`
}

func (s *UserImportPlanSummary) Observe(row UserImportRowPlan) {
	s.TotalRows++
	switch row.Action {
	case UserImportCreate:
		s.CreatedRows++
	case UserImportUpdate:
		s.UpdatedRows++
	case UserImportUnchanged:
		s.UnchangedRows++
	case UserImportRejected:
		s.RejectedRows++
	}
}

// ApplyImportedChanges は、取り込みの計画が before から after へ変えた項目だけを current に当てる。
// 計画は取り込みの開始時の値から作るので、変えない項目は、その後に確定した current の値を保つ。
func ApplyImportedChanges(current *User, before, after User) {
	setIfChanged(&current.PreferredUsername, before.PreferredUsername, after.PreferredUsername)
	setIfChanged(&current.Name, before.Name, after.Name)
	setIfChanged(&current.GivenName, before.GivenName, after.GivenName)
	setIfChanged(&current.FamilyName, before.FamilyName, after.FamilyName)
	setIfChanged(&current.Email, before.Email, after.Email)
	setIfChanged(&current.EmailVerified, before.EmailVerified, after.EmailVerified)
	setIfChanged(&current.Roles, before.Roles, after.Roles)
	setIfChanged(&current.Lifecycle.RequiredActions, before.Lifecycle.RequiredActions, after.Lifecycle.RequiredActions)
	current.Attributes = mergeAttributeChanges(current.Attributes, before.Attributes, after.Attributes)
	current.UpdatedAt = after.UpdatedAt
}

func setIfChanged[T any](current *T, before, after T) {
	if !reflect.DeepEqual(before, after) {
		*current = after
	}
}

func mergeAttributeChanges(current, before, after map[string]AttributeValue) map[string]AttributeValue {
	merged := maps.Clone(current)
	if merged == nil {
		merged = map[string]AttributeValue{}
	}
	for key, value := range after {
		if old, ok := before[key]; !ok || !reflect.DeepEqual(old, value) {
			merged[key] = value
		}
	}
	for key := range before {
		if _, ok := after[key]; !ok {
			delete(merged, key)
		}
	}
	return merged
}
