package domain

// IdManagement モジュールの User / 属性モデル。
// 組み込み属性カタログと claim 射影は attributes.go が持つ。フィールドの検証規則は
// 本パッケージが所有し、`shared/spec` の汎用の規則だけを再利用する。

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	idmdomain "github.com/ambi/idmagic/backend/idmanagement/domain"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// attrKeyPattern は 属性キー命名規則: snake_case、英字始まり。
var attrKeyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)

// User は IdP の最小コア。識別・認証・表示名・RBAC・ライフサイクルだけを型付きで
// 持ち、それ以外のプロフィール属性 (OIDC §5.1 optional claim / 組織属性 / tenant
// 定義 custom) は Attributes に sparse に格納する。テナントは実際に使う
// 属性しか持たないため、固定カラム/フィールドの肥大を避けられる。
type User struct {
	ID                string                    `json:"id"`
	TenantID          string                    `json:"tenant_id"`
	PreferredUsername string                    `json:"preferred_username"`
	PasswordHash      string                    `json:"password_hash"`
	Name              *string                   `json:"name,omitempty"`
	GivenName         *string                   `json:"given_name,omitempty"`
	FamilyName        *string                   `json:"family_name,omitempty"`
	Email             *string                   `json:"email,omitempty"`
	EmailVerified     bool                      `json:"email_verified"`
	MfaEnrolled       bool                      `json:"mfa_enrolled"`
	Roles             []string                  `json:"roles"`
	Lifecycle         UserLifecycle             `json:"lifecycle"`
	Attributes        map[string]AttributeValue `json:"attributes,omitempty"`
	CreatedAt         time.Time                 `json:"created_at"`
	UpdatedAt         time.Time                 `json:"updated_at"`
}

func (u User) Validate() error {
	if err := spec.All(
		spec.Required("ID", u.ID),
		spec.Required("PreferredUsername", u.PreferredUsername, spec.Chars(1, spec.LengthName)),
		spec.OptionalPtr("Name", u.Name, spec.CharsAtMost(spec.LengthDisplayName)),
		spec.OptionalPtr("GivenName", u.GivenName, spec.CharsAtMost(spec.LengthName)),
		spec.OptionalPtr("FamilyName", u.FamilyName, spec.CharsAtMost(spec.LengthName)),
		spec.OptionalPtr("Email", u.Email, spec.CharsAtMost(spec.LengthEmail), spec.Email()),
		spec.Required("CreatedAt", u.CreatedAt),
		spec.Required("UpdatedAt", u.UpdatedAt),
	); err != nil {
		return err
	}
	if err := u.Lifecycle.Validate(); err != nil {
		return err
	}
	for key, v := range u.Attributes {
		if err := v.Validate(); err != nil {
			return fmt.Errorf("attribute %q: %w", key, err)
		}
	}
	return nil
}

// IsDeleted は User が tombstone 状態 (status == Deleted) かを返す。
func (u User) IsDeleted() bool { return u.Lifecycle.EffectiveStatus() == idmdomain.UserStatusDeleted }

// HoldsQuota は User がテナントの User の使用量を占めるかを返す。完全削除の使用量の減算を
// 終えていない Tombstone は、再実行が後で減算するので、まだ占める。
func (u User) HoldsQuota() bool {
	pending := u.Lifecycle.PendingPurge
	return !u.IsDeleted() || (pending != nil && pending.Step == PurgeStepReleaseUsage)
}

// IsSoftDeleted は User が削除予約状態 (status == PendingDeletion) かを返す。PII は
// 温存されるが認証は Disabled / Deleted と同じく拒否される (IsActive が false)。
func (u User) IsSoftDeleted() bool {
	return u.Lifecycle.EffectiveStatus() == idmdomain.UserStatusPendingDeletion
}

// IsActive は認証を許可してよい状態 (status == Active) かを返す。
// Disabled / Locked / Staged / Suspended / Deleted はすべて非アクティブ。
func (u User) IsActive() bool { return u.Lifecycle.EffectiveStatus() == idmdomain.UserStatusActive }

// LocaleAttribute は OIDC 組み込み属性 locale の値を返す。通知の locale 解決の第 1 段
// (NotificationLocaleResolution)。属性が無い / 型が String でない / 値が無い場合は
// 「未設定」として空文字列を返し、解決を次の段へ落とす。
func (u User) LocaleAttribute() string {
	value, ok := u.Attributes["locale"]
	if !ok || value.Type != idmdomain.AttributeTypeString || value.String == nil {
		return ""
	}
	return strings.TrimSpace(*value.String)
}

// DisplayName は通知の宛名などに使う「人が読める名前」。name → given_name family_name →
// preferred_username の順に落とし、必ず非空を返す (宛名が消えたメールを送らない)。
func (u User) DisplayName() string {
	if u.Name != nil && strings.TrimSpace(*u.Name) != "" {
		return strings.TrimSpace(*u.Name)
	}
	var parts []string
	for _, part := range []*string{u.GivenName, u.FamilyName} {
		if part != nil && strings.TrimSpace(*part) != "" {
			parts = append(parts, strings.TrimSpace(*part))
		}
	}
	if len(parts) > 0 {
		return strings.Join(parts, " ")
	}
	return u.PreferredUsername
}

// UserLifecycle は User の運用ライフサイクル属性。status は状態機械 UserLifecycle
// (states セクション) と一致する唯一の真実。status_changed_at が現在の状態に
// なった時刻 (旧 disabled_at / deleted_at を統合)。
type UserLifecycle struct {
	Status            idmdomain.UserStatus       `json:"status"`
	StatusChangedAt   *time.Time                 `json:"status_changed_at,omitempty"`
	LastLoginAt       *time.Time                 `json:"last_login_at,omitempty"`
	PasswordChangedAt *time.Time                 `json:"password_changed_at,omitempty"`
	RequiredActions   []idmdomain.RequiredAction `json:"required_actions,omitempty"`
	// PendingPurge は、完全削除を終えていない Tombstone にだけ付く。
	PendingPurge *PendingPurge `json:"pending_purge,omitempty"`
}

// PendingPurge は、Tombstone を保存した後の完全削除の手順のうち、次に行うものと、
// UserDeleted に記録する最初の要求の操作者と理由を持つ。完全削除の再実行は、ここから再開する。
type PendingPurge struct {
	Step        PurgeStep `json:"step"`
	ActorUserID string    `json:"actor_user_id"`
	Reason      string    `json:"reason,omitempty"`
}

// PurgeStep は、完全削除の手順のうち冪等でないものの区切りである。
type PurgeStep string

const (
	// PurgeStepReleaseUsage は、関連する記録を消し、テナントの User の使用量を一つ減らす。
	PurgeStepReleaseUsage PurgeStep = "release_usage"
	// PurgeStepAnnounce は、UserDeleted を発行し、下流のプロビジョニングへ通知する。
	PurgeStepAnnounce PurgeStep = "announce"
)

func (s PurgeStep) Valid() bool {
	return s == PurgeStepReleaseUsage || s == PurgeStepAnnounce
}

// EffectiveStatus は未設定 (zero-value) を既定の Active として解決する。
// SCL の `status: { default: Active }` と整合し、新規構築 User を Active 扱いにする。
func (l UserLifecycle) EffectiveStatus() idmdomain.UserStatus {
	if l.Status == "" {
		return idmdomain.UserStatusActive
	}
	return l.Status
}

func (l UserLifecycle) Validate() error {
	if l.Status != "" && !l.Status.Valid() {
		return fmt.Errorf("user status %q is not in enum", l.Status)
	}
	for _, a := range l.RequiredActions {
		if !a.Valid() {
			return fmt.Errorf("required action %q is not in enum", a)
		}
	}
	if l.PendingPurge != nil {
		if l.Status != idmdomain.UserStatusDeleted {
			return fmt.Errorf("pending purge on a user in status %q", l.Status)
		}
		if !l.PendingPurge.Step.Valid() {
			return fmt.Errorf("purge step %q is not in enum", l.PendingPurge.Step)
		}
	}
	return nil
}

// AttributeValue は属性 1 件の値 (sum type)。Type が示すフィールドだけが設定される。
// OIDC 標準クレームの組み込み属性と tenant 定義 custom 属性で共通。
type AttributeValue struct {
	Type        idmdomain.AttributeType `json:"type"`
	String      *string                 `json:"string,omitempty"`
	Number      *float64                `json:"number,omitempty"`
	Boolean     *bool                   `json:"boolean,omitempty"`
	Date        *string                 `json:"date,omitempty"` // ISO 8601 date
	StringArray []string                `json:"string_array,omitempty"`
}

func (v AttributeValue) Validate() error {
	if !v.Type.Valid() {
		return fmt.Errorf("attribute type %q is not in enum", v.Type)
	}
	set := 0
	matches := false
	check := func(present bool, t idmdomain.AttributeType) {
		if present {
			set++
			if v.Type == t {
				matches = true
			}
		}
	}
	check(v.String != nil, idmdomain.AttributeTypeString)
	check(v.Number != nil, idmdomain.AttributeTypeNumber)
	check(v.Boolean != nil, idmdomain.AttributeTypeBoolean)
	check(v.Date != nil, idmdomain.AttributeTypeDate)
	check(v.StringArray != nil, idmdomain.AttributeTypeStringArray)
	if set != 1 || !matches {
		return fmt.Errorf("attribute value must set exactly the one field matching type %q", v.Type)
	}
	return nil
}

// JSONValue は属性値を OIDC claim へ載せる JSON ネイティブ値に変換する。型と
// 中身が食い違う / 値が無い場合は nil を返し、呼び出し側が claim を省略できる。
func (v AttributeValue) JSONValue() any {
	switch v.Type {
	case idmdomain.AttributeTypeString:
		if v.String != nil {
			return *v.String
		}
	case idmdomain.AttributeTypeNumber:
		if v.Number != nil {
			return *v.Number
		}
	case idmdomain.AttributeTypeBoolean:
		if v.Boolean != nil {
			return *v.Boolean
		}
	case idmdomain.AttributeTypeDate:
		if v.Date != nil {
			return *v.Date
		}
	case idmdomain.AttributeTypeStringArray:
		if v.StringArray != nil {
			return v.StringArray
		}
	}
	return nil
}

// UserAttributeDef は属性 1 件の定義。組み込みカタログ
// (BuiltinUserAttributeDefs) と tenant 定義 (TenantUserAttributeSchema) の両方で使う。
type UserAttributeDef struct {
	Key            string                  `json:"key"`
	Label          string                  `json:"label,omitempty"` // 利用者向けの日本語表示名 (任意)
	Type           idmdomain.AttributeType `json:"type"`
	MultiValued    bool                    `json:"multi_valued"`
	Required       bool                    `json:"required"`
	EditableByUser bool                    `json:"editable_by_user"`
	WriteAuthority AttributeWriteAuthority `json:"write_authority,omitempty"`
	// Unique は、同じテナントの削除されていないほかの User と同じ値を持てないことを表す。
	// 単一の値の string の属性だけに付けられ、CaseInsensitive が false の場合は完全一致で比べる。
	Unique          bool                     `json:"unique"`
	CaseInsensitive bool                     `json:"case_insensitive,omitempty"`
	ClaimName       *string                  `json:"claim_name,omitempty"` // OIDC claim 名 (露出時)
	OIDCScope       *string                  `json:"oidc_scope,omitempty"` // 露出を解禁する OIDC scope
	Visibility      idmdomain.AttrVisibility `json:"visibility"`
	PII             bool                     `json:"pii"` // 省略時は PII 扱い (hash 化) が安全側 default
}

func (d UserAttributeDef) Validate() error {
	if d.WriteAuthority != "" && d.WriteAuthority != AttributeAuthorityUpstream && d.WriteAuthority != AttributeAuthorityLocal {
		return fmt.Errorf("attribute %q: invalid write authority %q", d.Key, d.WriteAuthority)
	}
	if d.WriteAuthority == AttributeAuthorityLocal && coreUserAttribute(d.Key) {
		return fmt.Errorf("attribute %q: core attributes cannot be local-only", d.Key)
	}
	if err := spec.All(
		spec.Required("Key", d.Key,
			spec.Must(attrKeyPattern.MatchString, "attribute key must be snake_case starting with a letter")),
		spec.Required("Type", d.Type, spec.Must(idmdomain.AttributeType.Valid, "attribute type is not in enum")),
		spec.Optional("Label", d.Label, spec.CharsAtMost(spec.LengthName)),
		spec.OptionalPtr("ClaimName", d.ClaimName, spec.Chars(1, spec.LengthName)),
		// scope 名は語彙的な識別子なので Handle の区分に寄せる。
		spec.OptionalPtr("OIDCScope", d.OIDCScope, spec.Chars(1, spec.LengthHandle)),
		spec.Required("Visibility", d.Visibility,
			spec.Must(idmdomain.AttrVisibility.Valid, "attribute visibility is not in enum")),
	); err != nil {
		return err
	}
	if d.Unique && (d.Type != idmdomain.AttributeTypeString || d.MultiValued) {
		return fmt.Errorf("attribute %q: unique requires a single-valued string attribute", d.Key)
	}
	if d.CaseInsensitive && !d.Unique {
		return fmt.Errorf("attribute %q: case_insensitive requires unique", d.Key)
	}
	return nil
}

// UniqueValue は一意性の表と検索で使う一つの比較キーを返す。
func (u User) UniqueValue(def UserAttributeDef) (string, bool) {
	value, ok := u.UniqueAttributeValues([]string{def.Key})[def.Key]
	if def.CaseInsensitive {
		value = idmdomain.NameKey(value)
	}
	return value, ok && value != ""
}

// UniqueAttributeValues は、keys の属性のうち、User が空でない文字列の値を持つものを返す。
// 削除した User は値を持たないものとして扱い、その値をほかの User に譲る。
func (u User) UniqueAttributeValues(keys []string) map[string]string {
	if u.IsDeleted() {
		return nil
	}
	values := map[string]string{}
	for _, key := range keys {
		if v, ok := u.Attributes[key]; ok && v.Type == idmdomain.AttributeTypeString && v.String != nil && *v.String != "" {
			values[key] = *v.String
		}
	}
	return values
}

// TenantUserAttributeSchema は tenant 単位の custom 属性定義集合。
// 組み込み属性は BuiltinUserAttributeDefs() がコードで持ち、本集合は tenant 固有分のみ。
// tenant 削除時に cascade する。
type TenantUserAttributeSchema struct {
	TenantID   string             `json:"tenant_id"`
	Attributes []UserAttributeDef `json:"attributes"`
	CreatedAt  time.Time          `json:"created_at"`
	UpdatedAt  time.Time          `json:"updated_at"`
}

func (s TenantUserAttributeSchema) Validate() error {
	builtin := map[string]bool{}
	for _, d := range BuiltinUserAttributeDefs() {
		builtin[d.Key] = true
	}
	seen := map[string]bool{}
	for _, d := range s.Attributes {
		if err := d.Validate(); err != nil {
			return err
		}
		if builtin[d.Key] {
			return fmt.Errorf("custom attribute %q collides with a builtin attribute", d.Key)
		}
		if seen[d.Key] {
			return fmt.Errorf("duplicate custom attribute key %q", d.Key)
		}
		seen[d.Key] = true
	}
	return nil
}

// UniqueKeys は、組み込みとテナント定義のうち unique と定義した属性のキーを返す。スキーマのない
// テナントでは、ゼロ値の TenantUserAttributeSchema が組み込みのキーを返す。
func (s TenantUserAttributeSchema) UniqueKeys() []string {
	var keys []string
	for _, d := range s.EffectiveDefs() {
		if d.Unique {
			keys = append(keys, d.Key)
		}
	}
	return keys
}

func (s TenantUserAttributeSchema) UniqueDefs() []UserAttributeDef {
	var defs []UserAttributeDef
	for _, d := range s.EffectiveDefs() {
		if d.Unique {
			defs = append(defs, d)
		}
	}
	return defs
}

// LoginIdentifier は代替サインイン名として使える一件のカスタム属性を返す。
func (s TenantUserAttributeSchema) LoginIdentifier(key string) (UserAttributeDef, bool) {
	for _, def := range s.Attributes {
		if def.Key == key && def.Unique && def.CaseInsensitive && !def.EditableByUser && !def.MultiValued && def.Type == idmdomain.AttributeTypeString {
			return def, true
		}
	}
	return UserAttributeDef{}, false
}

// EffectiveDefs は組み込み属性 + tenant custom 属性を結合した実効定義を返す。
func (s TenantUserAttributeSchema) EffectiveDefs() []UserAttributeDef {
	defs := BuiltinUserAttributeDefs()
	return append(defs, s.Attributes...)
}

// ValidateAttributeValue は属性値 1 件を定義に対して検証する (required は見ない)。
// 値自体の整合・型の一致・multi_valued の整合を確認する。
func ValidateAttributeValue(value AttributeValue, def UserAttributeDef) error {
	if err := value.Validate(); err != nil {
		return err
	}
	if value.Type != def.Type {
		return fmt.Errorf("expects type %q, got %q", def.Type, value.Type)
	}
	if def.MultiValued != (def.Type == idmdomain.AttributeTypeStringArray) {
		return fmt.Errorf("multi_valued/type mismatch")
	}
	return nil
}

// ValidateAttributes は User.Attributes を実効属性定義に対して検証する。
// 未定義 key の拒否、型の一致、multi_valued の整合、required の充足を見る。
func ValidateAttributes(values map[string]AttributeValue, defs []UserAttributeDef) error {
	byKey := make(map[string]UserAttributeDef, len(defs))
	for _, d := range defs {
		byKey[d.Key] = d
	}
	for key, v := range values {
		def, ok := byKey[key]
		if !ok {
			return fmt.Errorf("attribute %q is not defined", key)
		}
		if err := ValidateAttributeValue(v, def); err != nil {
			return fmt.Errorf("attribute %q: %w", key, err)
		}
	}
	for _, def := range defs {
		if def.Required {
			if _, ok := values[def.Key]; !ok {
				return fmt.Errorf("required attribute %q is missing", def.Key)
			}
		}
	}
	return nil
}
