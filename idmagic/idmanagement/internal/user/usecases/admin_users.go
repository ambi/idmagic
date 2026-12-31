package usecases

// 管理者向け User ライフサイクル操作 (Create / Update / Disable / Enable)。
// SCL の IdManagement モジュールが所有する admin インターフェース群:
// CreateAdminUser / UpdateAdminUser / DisableAdminUser / EnableAdminUser。

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	agentusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/agent/usecases"
	idmports "github.com/ambi/idmagic/idmagic/idmanagement/internal/ports"
	idmusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/kernel"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

var (
	ErrUsernameConflict = errors.New("preferred username already exists")
	// ErrSelfDeleteForbidden は admin / system_admin が自身を削除しようとした場合に
	// 返る (自爆防止)。
	ErrSelfDeleteForbidden = errors.New("admins cannot delete themselves")
	// ErrSelfDisableForbidden は admin / system_admin が自身を無効化しようとした
	// 場合に返る。delete 側 (ErrSelfDeleteForbidden) と対称な自爆防止で、誤操作で
	// 自身の管理画面アクセスを即時遮断する事故を防ぐ。enable 方向には適用しない。
	ErrSelfDisableForbidden = errors.New("admins cannot disable themselves")
	// ErrInvalidAttribute は attributes が実効スキーマ (組み込み ∪ tenant) に
	// 適合しない場合に返る。
	ErrInvalidAttribute = errors.New("attribute does not conform to schema")
	ErrInvalidUsername  = errors.New("preferred username must not be empty")
)

// checkEmailFormat は、User の検証で拒否される形式のメールアドレスを、入力の誤りとして先に拒否する。
// 空文字はアドレスを持たない指定である。長さの超過は、上限の違反として User の検証に任せる。
func checkEmailFormat(email *string) error {
	if email == nil || *email == "" || utf8.RuneCountInString(*email) > spec.LengthEmail || spec.IsEmailAddress(*email) {
		return nil
	}
	return ErrInvalidEmail
}

// deletedPasswordHashSentinel は tombstone 用に PasswordHash へ設定する
// 非ハッシュ形式の値。Argon2id のフォーマットと一致しないため、どんなパスワードでも
// 認証に通らないが、`z.String().Required()` の schema 制約は満たす。
const deletedPasswordHashSentinel = "$deleted$"

type AdminUserDeps struct {
	UserRepo       userports.UserRepository
	GroupRepo      groupports.GroupRepository
	AttrSchemaRepo userports.TenantUserAttributeSchemaRepository
	// RoleDefinitions はロールの書き込みが新しく加えるロールを照らす定義の保存先である。nil なら組み込みの
	// 定義だけを割り当てられる。
	RoleDefinitions      idmports.RoleDefinitionRepository
	ConsentRepo          userports.ConsentPurger
	RefreshStore         userports.UserRecordsPurger
	DeviceCodeStore      userports.UserRecordsPurger
	ApprovalRequestStore userports.UserRecordsPurger
	SessionStore         userports.SessionPurger
	UserCredentials      userports.UserCredentialPurger
	// TrustedDevices は無効化と削除の予約で信頼済みデバイスをすべて失効させる。nil なら未配線として何もしない。
	TrustedDevices          userports.UserDeviceRevoker
	PasswordHasher          userports.PasswordHasher
	PasswordHistoryRepo     userports.PasswordHistoryWriter
	ValidateInitialPassword func(ctx context.Context, password string, identifiers ...string) error
	Emit                    func(spec.DomainEvent) error
	// Revocation は、User と所有する Agent を止めたイベントでアクセスを失効させる。止める操作に必須である。
	Revocation userports.AccessRevocationReactor
	// SoftDeleteGraceSeconds は soft-delete の猶予期間 (秒)。0 のとき
	// UserSoftDeleteGracePeriodSeconds を既定として使う。テストで短縮するために注入する。
	SoftDeleteGraceSeconds int
	// AgentRepo は、User を止めたときにその User が所有する Agent を無効化するために使う。
	// nil なら未配線として何もしない。
	AgentRepo agentports.AgentRepository
	// ProvisioningNotifier は User mutation を outbound Provisioning
	// へ通知する境界 port。nil のとき outbound provisioning は未配線として
	// 何もしない。
	ProvisioningNotifier userports.ProvisioningNotifier
	// QuotaRepo enforces the tenant's Hard Quota on users.
	// nil skips enforcement (wiring gaps in tests/tools); production bootstrap
	// always sets it.
	QuotaRepo tenantports.QuotaRepository
}

// notifyProvisioning is a best-effort call to deps.ProvisioningNotifier: a nil
// notifier or a notification error must not fail the admin operation that
// already committed. This is
// decision 4's scoped simplification: the incremental sync recovers a lost
// notification.
func notifyProvisioning(ctx context.Context, deps AdminUserDeps, tenantID, userID string, trigger userports.ProvisioningTrigger, now time.Time) {
	if deps.ProvisioningNotifier == nil {
		return
	}
	if err := deps.ProvisioningNotifier.NotifyUserMutation(ctx, tenantID, userID, trigger, now); err != nil {
		logging.Error(ctx, "provisioning: capture notification failed", "error", err, "user_id", userID)
	}
}

// graceSeconds は soft-delete の実効猶予期間 (秒) を返す。未指定 (0) なら既定値。
func (d AdminUserDeps) graceSeconds() int {
	if d.SoftDeleteGraceSeconds > 0 {
		return d.SoftDeleteGraceSeconds
	}
	return UserSoftDeleteGracePeriodSeconds
}

type CreateUserInput struct {
	ActorUserID       string
	PreferredUsername string
	Password          string
	Name              *string
	Email             *string
	EmailVerified     bool
	Roles             []string
	Now               time.Time
}

func CreateUser(ctx context.Context, deps AdminUserDeps, in CreateUserInput) (*userdomain.User, error) {
	username := strings.TrimSpace(in.PreferredUsername)
	if username == "" {
		return nil, ErrInvalidUsername
	}
	if err := checkEmailFormat(normalizeEmail(in.Email)); err != nil {
		return nil, err
	}
	tenantID := tenantports.TenantID(ctx)
	// テナントのポリシーの解決と検証は認証情報の所有者へ委ねる。ロールを拒否する前には
	// ハッシュを作らず、複数の違反がある場合も従来の拒否順を保つ。
	if deps.ValidateInitialPassword == nil {
		return nil, errors.New("initial password validator is required")
	}
	if err := deps.ValidateInitialPassword(ctx, in.Password, passwordIdentifiers(username, in.Email)...); err != nil {
		return nil, err
	}
	roles, err := idmusecases.NormalizeRoles(in.Roles)
	if err != nil {
		return nil, err
	}
	if err := idmusecases.ValidateRoleAssignment(tenantID, nil, roles); err != nil {
		return nil, err
	}
	defined, err := idmusecases.LoadDefinedRoles(ctx, deps.RoleDefinitions, tenantID)
	if err != nil {
		return nil, err
	}
	if err := defined.ValidateAssignment(nil, roles); err != nil {
		return nil, err
	}
	passwordHash, err := deps.PasswordHasher.Hash(in.Password)
	if err != nil {
		return nil, err
	}
	return createUser(ctx, deps, newUser{
		User: userdomain.User{
			TenantID: tenantID, PreferredUsername: username, PasswordHash: passwordHash,
			Name: in.Name, Email: normalizeEmail(in.Email), EmailVerified: in.EmailVerified, Roles: roles,
		},
		ActorUserID:         in.ActorUserID,
		PasswordHistoryHash: passwordHash,
		// 初期パスワードは管理者が知っているので、本人に変えさせる (REQ-IDMANAGEMENT-042)。
		RequiredActions: []idmdomain.RequiredAction{idmdomain.RequiredActionUpdatePassword},
	}, idmusecases.NormalizedNow(in.Now))
}

// saveUserChange は、固定した最新の User に、before から after へ変わったプロフィールの項目だけを当てて保存し、
// after を保存後の値にする。check があれば、当てる前に最新の User の条件を確かめる。
func saveUserChange(ctx context.Context, deps AdminUserDeps, before, after *userdomain.User, check func(*userdomain.User) error) error {
	saved, err := deps.UserRepo.Update(ctx, after.ID, func(current *userdomain.User) (bool, error) {
		if current.TenantID != after.TenantID {
			return false, idmusecases.ErrUserNotFound
		}
		if check != nil {
			if err := check(current); err != nil {
				return false, err
			}
		}
		if before.PreferredUsername != after.PreferredUsername {
			current.PreferredUsername = after.PreferredUsername
		}
		if !idmusecases.EqualOptionalString(before.Name, after.Name) {
			current.Name = after.Name
		}
		if !idmusecases.EqualOptionalString(before.GivenName, after.GivenName) {
			current.GivenName = after.GivenName
		}
		if !idmusecases.EqualOptionalString(before.FamilyName, after.FamilyName) {
			current.FamilyName = after.FamilyName
		}
		// 読んだ後に確定した古いアドレスの確認を、新しいアドレスの確認として扱わない。
		if !idmusecases.EqualOptionalString(before.Email, after.Email) {
			current.Email = after.Email
			current.EmailVerified = after.EmailVerified
		}
		if before.EmailVerified != after.EmailVerified {
			current.EmailVerified = after.EmailVerified
		}
		if !slices.Equal(before.Roles, after.Roles) {
			current.Roles = after.Roles
		}
		if !reflect.DeepEqual(before.Attributes, after.Attributes) {
			current.Attributes = after.Attributes
		}
		current.UpdatedAt = after.UpdatedAt
		*after = *current
		return true, after.Validate()
	})
	if err != nil {
		return err
	}
	if saved == nil {
		return missingUserError(check)
	}
	*after = *saved
	return nil
}

// missingUserError は、読んだ後に User が消えていたときのエラーを返す。条件付きの要求なら、条件の不成立とする。
func missingUserError(check func(*userdomain.User) error) error {
	if check != nil {
		return kernel.ErrPreconditionFailed
	}
	return idmusecases.ErrUserNotFound
}

type UpdateUserInput struct {
	CheckCurrent      func(*userdomain.User) error
	ActorUserID       string
	Sub               string
	PreferredUsername *string
	Name              *string
	GivenName         *string
	FamilyName        *string
	Email             *string
	EmailVerified     *bool
	Roles             *[]string
	// Attributes は指定時に attributes 全体を置換する (実効スキーマで検証)。
	Attributes *map[string]userdomain.AttributeValue
	Now        time.Time
}

func UpdateUser(ctx context.Context, deps AdminUserDeps, in UpdateUserInput) (*userdomain.User, error) {
	return updateUser(ctx, deps, in, false)
}

func updateUser(ctx context.Context, deps AdminUserDeps, in UpdateUserInput, fromUpstream bool) (*userdomain.User, error) {
	user, err := deps.UserRepo.FindBySub(ctx, in.Sub)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, idmusecases.ErrUserNotFound
	}
	if user.TenantID != tenantports.TenantID(ctx) {
		return nil, idmusecases.ErrUserNotFound
	}
	updated := *user
	changed := []string{}
	if in.PreferredUsername != nil {
		username := strings.TrimSpace(*in.PreferredUsername)
		if username == "" {
			return nil, ErrInvalidUsername
		}
		if username != user.PreferredUsername {
			if err := ensureUserIdentityAvailable(ctx, deps.UserRepo, user.TenantID, user.ID, username, nil); err != nil {
				return nil, err
			}
			updated.PreferredUsername = username
			changed = append(changed, "preferred_username")
		}
	}
	if in.Name != nil && !idmusecases.EqualOptionalString(user.Name, in.Name) {
		updated.Name = in.Name
		changed = append(changed, "name")
	}
	if in.GivenName != nil && !idmusecases.EqualOptionalString(user.GivenName, in.GivenName) {
		updated.GivenName = in.GivenName
		changed = append(changed, "given_name")
	}
	if in.FamilyName != nil && !idmusecases.EqualOptionalString(user.FamilyName, in.FamilyName) {
		updated.FamilyName = in.FamilyName
		changed = append(changed, "family_name")
	}
	if in.Attributes != nil {
		defs, err := effectiveUserAttributeDefs(ctx, deps.AttrSchemaRepo, user.TenantID)
		if err != nil {
			return nil, err
		}
		if err := userdomain.ValidateAttributes(*in.Attributes, defs); err != nil {
			return nil, errors.Join(ErrInvalidAttribute, err)
		}
		if fromUpstream {
			if err := userdomain.ValidateUpstreamAttributeChanges(user.Attributes, *in.Attributes, defs); err != nil {
				return nil, errors.Join(ErrInvalidAttribute, err)
			}
		}
		updated.Attributes = *in.Attributes
		changed = append(changed, changedAttributeFields(user.Attributes, updated.Attributes)...)
	}
	if in.Email != nil && !idmusecases.EqualOptionalString(user.Email, in.Email) {
		if err := checkEmailFormat(in.Email); err != nil {
			return nil, err
		}
		if err := ensureUserIdentityAvailable(ctx, deps.UserRepo, user.TenantID, user.ID, "", in.Email); err != nil {
			return nil, err
		}
		updated.Email = in.Email
		changed = append(changed, "email")
		// 所有を確かめていない新しいアドレスを確認済みとして扱わない。管理者が同じ要求で指定した値は下で優先する。
		updated.EmailVerified = false
	}
	if in.EmailVerified != nil {
		updated.EmailVerified = *in.EmailVerified
	}
	if updated.EmailVerified != user.EmailVerified {
		changed = append(changed, "email_verified")
	}
	if in.Roles != nil {
		roles, err := idmusecases.NormalizeRoles(*in.Roles)
		if err != nil {
			return nil, err
		}
		if err := idmusecases.ValidateRoleAssignment(user.TenantID, user.Roles, roles); err != nil {
			return nil, err
		}
		defined, err := idmusecases.LoadDefinedRoles(ctx, deps.RoleDefinitions, user.TenantID)
		if err != nil {
			return nil, err
		}
		if err := defined.ValidateAssignment(user.Roles, roles); err != nil {
			return nil, err
		}
		if !slices.Equal(roles, user.Roles) {
			updated.Roles = roles
			changed = append(changed, "roles")
		}
	}
	if len(changed) == 0 {
		if in.CheckCurrent != nil {
			current, err := deps.UserRepo.Update(ctx, user.ID, func(current *userdomain.User) (bool, error) { return false, in.CheckCurrent(current) })
			if err == nil && current == nil {
				return nil, kernel.ErrPreconditionFailed
			}
			return current, err
		}
		return &updated, nil
	}
	now := idmusecases.NormalizedNow(in.Now)
	updated.UpdatedAt = now
	if err := updated.Validate(); err != nil {
		return nil, err
	}
	if err := saveUserChange(ctx, deps, user, &updated, in.CheckCurrent); err != nil {
		return nil, err
	}
	if err := syncDynamicGroups(ctx, deps, &updated, now); err != nil {
		return nil, err
	}
	if err := idmusecases.AdminEmit(deps.Emit, &idmdomain.UserUpdated{
		At: now, TenantID: user.TenantID, ActorUserID: in.ActorUserID, TargetUserID: user.ID, ChangedFields: changed,
	}); err != nil {
		return nil, err
	}
	notifyProvisioning(ctx, deps, user.TenantID, user.ID, userports.ProvisioningUserAttributesChanged, now)
	return &updated, nil
}

func SetUserDisabled(
	ctx context.Context,
	deps AdminUserDeps,
	actorUserID, targetUserID string,
	disabled bool,
	now time.Time,
) (*userdomain.User, error) {
	user, err := deps.UserRepo.FindBySub(ctx, targetUserID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, idmusecases.ErrUserNotFound
	}
	if user.TenantID != tenantports.TenantID(ctx) {
		return nil, idmusecases.ErrUserNotFound
	}
	now = idmusecases.NormalizedNow(now)
	target := idmdomain.UserStatusActive
	if disabled {
		target = idmdomain.UserStatusDisabled
	}
	// 読んだ後に確定した削除の予約やパスワードの変更を戻さないよう、固定した最新の行で可否を判断し、状態だけを変える。
	changed := false
	updated, err := deps.UserRepo.Update(ctx, user.ID, func(current *userdomain.User) (bool, error) {
		if current.TenantID != user.TenantID {
			return false, idmusecases.ErrUserNotFound
		}
		if current.Lifecycle.Status == idmdomain.UserStatusPendingDeletion {
			return false, ErrUserPendingDeletion
		}
		if disabled && actorUserID == current.ID && hasPrivilegedRole(current.Roles) {
			return false, ErrSelfDisableForbidden
		}
		if current.Lifecycle.Status == target {
			return false, nil
		}
		current.Lifecycle.Status = target
		current.Lifecycle.StatusChangedAt = &now
		current.UpdatedAt = now
		changed = true
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, idmusecases.ErrUserNotFound
	}
	if !changed {
		if disabled {
			// 前回の伝播が途中で失敗していても、無効化の再実行で残った作用を終える。
			at := stoppedAt(updated)
			if err := resumeUserStop(ctx, deps, updated, actorUserID, &idmdomain.UserDisabled{At: at, TenantID: updated.TenantID, ActorUserID: actorUserID, TargetUserID: updated.ID}, now); err != nil {
				return nil, err
			}
		}
		return updated, nil
	}
	if err := syncDynamicGroups(ctx, deps, updated, now); err != nil {
		return nil, err
	}
	var emitErr error
	trigger := userports.ProvisioningUserEnabled
	if disabled {
		trigger = userports.ProvisioningUserDisabled
		emitErr = idmusecases.EmitRevoking(ctx, deps.Emit, deps.Revocation, &idmdomain.UserDisabled{At: now, TenantID: updated.TenantID, ActorUserID: actorUserID, TargetUserID: targetUserID})
	} else {
		emitErr = idmusecases.AdminEmit(deps.Emit, &idmdomain.UserEnabled{At: now, TenantID: updated.TenantID, ActorUserID: actorUserID, TargetUserID: targetUserID})
	}
	if emitErr != nil {
		return nil, emitErr
	}
	notifyProvisioning(ctx, deps, updated.TenantID, updated.ID, trigger, now)
	if disabled {
		if err := stopUserEffects(ctx, deps, updated.TenantID, updated.ID, actorUserID, now); err != nil {
			return nil, err
		}
	}
	return updated, nil
}

// stopUserEffects は、User を止める操作（無効化と削除の予約）が状態の確定の後に伴わせる作用である。
// 記憶済みの端末を失効させ (REQ-AUTHENTICATION-028)、所有する Agent を無効化する (REQ-IDMANAGEMENT-081)。
// 既に止まった User への再実行も呼ぶので、前回の途中で失敗した作用を再実行で完了できる。
//
// 端末を残さないのは、ログイン自体は止まった User を弾くが、再有効化や予約からの復元で
// 止める前の信頼が生き返らないようにするためである。
func stopUserEffects(ctx context.Context, deps AdminUserDeps, tenantID, userID, actorUserID string, now time.Time) error {
	if err := revokeTrustedDevices(ctx, deps, tenantID, userID, now); err != nil {
		return err
	}
	return disableOwnedAgents(ctx, deps, tenantID, userID, actorUserID, now)
}

// resumeUserStop は、すでに止まった User への再実行で、前回に終わらなかった作用を終える。停止のイベントは
// 状態を変えた要求が発行するので、stopped は失効の反応だけに渡す。
func resumeUserStop(ctx context.Context, deps AdminUserDeps, user *userdomain.User, actorUserID string, stopped spec.DomainEvent, now time.Time) error {
	if err := syncDynamicGroups(ctx, deps, user, now); err != nil {
		return err
	}
	if err := idmusecases.ReactToRevocation(ctx, deps.Revocation, stopped); err != nil {
		return err
	}
	return stopUserEffects(ctx, deps, user.TenantID, user.ID, actorUserID, now)
}

// stoppedAt は User の状態を変えた時刻を返す。変えた時刻を持たない User では、最後に保存した時刻とする。
func stoppedAt(user *userdomain.User) time.Time {
	if user.Lifecycle.StatusChangedAt != nil {
		return *user.Lifecycle.StatusChangedAt
	}
	return user.UpdatedAt
}

// disableOwnedAgents は、止めた User が所有する Active の Agent を無効化する。
// 所有者が組織を去った後も Agent が動き続けないようにする (REQ-IDMANAGEMENT-081)。
func disableOwnedAgents(ctx context.Context, deps AdminUserDeps, tenantID, userID, actorUserID string, now time.Time) error {
	if deps.AgentRepo == nil {
		return nil
	}
	return agentusecases.DisableAgentsOwnedBy(ctx, agentusecases.AgentOwnerDeps{AgentRepo: deps.AgentRepo, Emit: deps.Emit, Revocation: deps.Revocation}, tenantID, userID, actorUserID, now)
}

// revokeTrustedDevices は止めた User の記憶済みの端末をすべて失効させる。
// 失効したすべての端末のイベントを発行してから、発行の最初のエラーを返す。
func revokeTrustedDevices(
	ctx context.Context,
	deps AdminUserDeps,
	tenantID, targetUserID string,
	now time.Time,
) error {
	if deps.TrustedDevices == nil {
		return nil
	}
	events, err := deps.TrustedDevices.RevokeAllForUser(ctx, tenantID, targetUserID, spec.TrustedDeviceAccountDisabled, now)
	if err != nil {
		return err
	}
	var emitErr error
	for _, event := range events {
		if err := idmusecases.AdminEmit(deps.Emit, event); err != nil && emitErr == nil {
			emitErr = err
		}
	}
	return emitErr
}

// ErrInvalidRequiredAction は RequiredAction enum に無い値が指定された場合に返る。
var ErrInvalidRequiredAction = errors.New("required action is not in enum")

// SetUserRequiredAction は対象ユーザに次回ログイン時の強制アクションを付与する
// (admin 専用)。既に付与済みの場合は冪等に no-op で返す。
func SetUserRequiredAction(
	ctx context.Context,
	deps AdminUserDeps,
	actorUserID, targetUserID string,
	action idmdomain.RequiredAction,
	now time.Time,
) (*userdomain.User, error) {
	return setUserRequiredAction(ctx, deps, actorUserID, targetUserID, action, true, now)
}

func setUserRequiredAction(ctx context.Context, deps AdminUserDeps, actorUserID, targetUserID string, action idmdomain.RequiredAction, required bool, now time.Time) (*userdomain.User, error) {
	if !action.Valid() {
		return nil, ErrInvalidRequiredAction
	}
	user, err := loadTenantUser(ctx, deps, targetUserID)
	if err != nil {
		return nil, err
	}
	now = idmusecases.NormalizedNow(now)
	// 読んだ後に確定した無効化やパスワードの変更を戻さないよう、固定した最新の行の必須操作だけを変える。
	changed := false
	updated, err := deps.UserRepo.Update(ctx, user.ID, func(current *userdomain.User) (bool, error) {
		if current.TenantID != user.TenantID {
			return false, idmusecases.ErrUserNotFound
		}
		if slices.Contains(current.Lifecycle.RequiredActions, action) == required {
			return false, nil
		}
		if required {
			current.Lifecycle.RequiredActions = append(slices.Clone(current.Lifecycle.RequiredActions), action)
		} else {
			current.Lifecycle.RequiredActions = removeRequiredAction(current.Lifecycle.RequiredActions, action)
		}
		current.UpdatedAt = now
		changed = true
		return true, current.Validate()
	})
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, idmusecases.ErrUserNotFound
	}
	if !changed {
		return updated, nil
	}
	var event spec.DomainEvent = &idmdomain.UserRequiredActionCleared{At: now, TenantID: updated.TenantID, ActorUserID: actorUserID, TargetUserID: targetUserID, Action: string(action)}
	if required {
		event = &idmdomain.UserRequiredActionSet{At: now, TenantID: updated.TenantID, ActorUserID: actorUserID, TargetUserID: targetUserID, Action: string(action)}
	}
	if err := idmusecases.AdminEmit(deps.Emit, event); err != nil {
		return nil, err
	}
	return updated, nil
}

// ClearUserRequiredAction は強制アクションを解除する (admin 専用)。
// 未付与の場合は冪等に no-op で返す。本人のパスワード変更に伴う自動解除は
// clearRequiredAction (change_password.go) を使う。
func ClearUserRequiredAction(
	ctx context.Context,
	deps AdminUserDeps,
	actorUserID, targetUserID string,
	action idmdomain.RequiredAction,
	now time.Time,
) (*userdomain.User, error) {
	return setUserRequiredAction(ctx, deps, actorUserID, targetUserID, action, false, now)
}

// loadTenantUser は現在のテナント内の user を取得する。存在しない / 別テナントなら
// idmusecases.ErrUserNotFound。admin user 操作の共通プレリュード。
func loadTenantUser(ctx context.Context, deps AdminUserDeps, sub string) (*userdomain.User, error) {
	user, err := deps.UserRepo.FindBySub(ctx, sub)
	if err != nil {
		return nil, err
	}
	if user == nil || user.TenantID != tenantports.TenantID(ctx) {
		return nil, idmusecases.ErrUserNotFound
	}
	return user, nil
}

// removeRequiredAction は action を除いた新しいスライスを返す (元を破壊しない)。
func removeRequiredAction(actions []idmdomain.RequiredAction, action idmdomain.RequiredAction) []idmdomain.RequiredAction {
	out := make([]idmdomain.RequiredAction, 0, len(actions))
	for _, a := range actions {
		if a != action {
			out = append(out, a)
		}
	}
	return out
}

func changedAttributeFields(before, after map[string]userdomain.AttributeValue) []string {
	keys := make(map[string]struct{}, len(before)+len(after))
	for key := range before {
		keys[key] = struct{}{}
	}
	for key := range after {
		keys[key] = struct{}{}
	}
	changed := make([]string, 0, len(keys))
	for key := range keys {
		if !reflect.DeepEqual(before[key], after[key]) {
			changed = append(changed, key)
		}
	}
	slices.Sort(changed)
	return changed
}

// DeleteUserInput は DeleteUser use case 入力。
type DeleteUserInput struct {
	CheckCurrent func(*userdomain.User) error
	ActorUserID  string
	Sub          string
	Reason       string
	Now          time.Time
}

// DeleteUser は User を Tombstone へ匿名化し、関連する記録を消し、使用量を減らし、UserDeleted を発行する。
//
// Tombstone は、残りの手順を PendingPurge に記録して先に保存する。匿名化の後に失敗した完全削除は、
// 再実行が記録された手順から再開し、UserDeleted には最初の要求の操作者と理由を記録する。
// 完全削除を終えた User には何もせず nil を返す。actor.Sub == target.Sub かつ target が
// admin / system_admin role を持つ場合は ErrSelfDeleteForbidden を返す。
func DeleteUser(ctx context.Context, deps AdminUserDeps, in DeleteUserInput) error {
	user, err := deps.UserRepo.FindBySubIncludingDeleted(ctx, in.Sub)
	if err != nil {
		return err
	}
	if user == nil {
		return idmusecases.ErrUserNotFound
	}
	if user.TenantID != tenantports.TenantID(ctx) {
		return idmusecases.ErrUserNotFound
	}
	now := idmusecases.NormalizedNow(in.Now)
	if user.IsDeleted() && in.CheckCurrent != nil {
		return kernel.ErrPreconditionFailed
	}
	if user.IsDeleted() {
		if user.Lifecycle.PendingPurge == nil {
			return nil
		}
		return finishPurge(ctx, deps, user, now)
	}
	if in.ActorUserID == user.ID && hasPrivilegedRole(user.Roles) {
		return ErrSelfDeleteForbidden
	}
	if deps.UserCredentials == nil {
		return errors.New("user credential purger is required")
	}
	// 読んだ後に確定した変更で判断し直すよう、固定した最新の行から Tombstone を作る。
	tombstone, err := deps.UserRepo.Update(ctx, user.ID, func(current *userdomain.User) (bool, error) {
		if in.CheckCurrent != nil {
			if err := in.CheckCurrent(current); err != nil {
				return false, err
			}
		}
		if in.ActorUserID == current.ID && hasPrivilegedRole(current.Roles) {
			return false, ErrSelfDeleteForbidden
		}
		*current = *anonymizeUser(current, now)
		current.Lifecycle.PendingPurge = &userdomain.PendingPurge{
			Step: userdomain.PurgeStepReleaseUsage, ActorUserID: in.ActorUserID, Reason: in.Reason,
		}
		return true, current.Validate()
	})
	if err != nil {
		return err
	}
	if tombstone != nil {
		return finishPurge(ctx, deps, tombstone, now)
	}
	if in.CheckCurrent != nil {
		return kernel.ErrPreconditionFailed
	}
	// 読んだ後に別の完全削除が Tombstone にしていれば、残った手順だけを行う。
	tombstone, err = deps.UserRepo.FindBySubIncludingDeleted(ctx, in.Sub)
	if err != nil {
		return err
	}
	if tombstone == nil {
		return idmusecases.ErrUserNotFound
	}
	if tombstone.Lifecycle.PendingPurge == nil {
		return nil
	}
	return finishPurge(ctx, deps, tombstone, now)
}

// finishPurge は、Tombstone の PendingPurge が示す手順から完全削除を終える。関連する記録の削除は何度行っても
// 同じ結果になる。使用量の減算は、手順を進めた呼び出しだけが行い、失敗したら手順を戻す。UserDeleted は、
// 発行した後に手順を終えるので、発行の直後に止まると再実行がもう一度発行するが、失われることはない。
func finishPurge(ctx context.Context, deps AdminUserDeps, tombstone *userdomain.User, now time.Time) error {
	pending := *tombstone.Lifecycle.PendingPurge
	if pending.Step == userdomain.PurgeStepReleaseUsage {
		if err := disableOwnedAgents(ctx, deps, tombstone.TenantID, tombstone.ID, pending.ActorUserID, now); err != nil {
			return err
		}
		if err := cascadeDeleteForSub(ctx, deps, tombstone.TenantID, tombstone.ID); err != nil {
			return err
		}
		advanced, err := deps.UserRepo.AdvancePurge(ctx, tombstone.ID, userdomain.PurgeStepReleaseUsage, userdomain.PurgeStepAnnounce)
		if err != nil || !advanced {
			// 進められなければ、同時に進んだ別の完全削除が残りの手順を行う。
			return err
		}
		if deps.QuotaRepo != nil {
			if err := deps.QuotaRepo.Decrement(ctx, tombstone.TenantID, tenancydomain.ResourceUsers, 1); err != nil {
				_, revertErr := deps.UserRepo.AdvancePurge(context.WithoutCancel(ctx), tombstone.ID, userdomain.PurgeStepAnnounce, userdomain.PurgeStepReleaseUsage)
				return errors.Join(err, revertErr)
			}
		}
	}
	if err := idmusecases.EmitRevoking(ctx, deps.Emit, deps.Revocation, &idmdomain.UserDeleted{
		At: now, TenantID: tombstone.TenantID, ActorUserID: pending.ActorUserID, TargetUserID: tombstone.ID, Reason: pending.Reason,
	}); err != nil {
		return err
	}
	notifyProvisioning(ctx, deps, tombstone.TenantID, tombstone.ID, userports.ProvisioningUserDeleted, now)
	_, err := deps.UserRepo.AdvancePurge(ctx, tombstone.ID, userdomain.PurgeStepAnnounce, "")
	return err
}

func hasPrivilegedRole(roles []string) bool {
	return slices.Contains(roles, "admin") || slices.Contains(roles, "system_admin")
}

// UserSoftDeleteGracePeriodSeconds は SoftDelete (PendingDeletion) から自動 Purge
// までの既定猶予期間 (秒)。SCL objectives.UserSoftDeleteGracePeriod (30 日) と一致する。
const UserSoftDeleteGracePeriodSeconds = 30 * 24 * 60 * 60

// 保持期限の削除が猶予期間を過ぎた PendingDeletion の User を完全削除するときに、
// UserDeleted へ記録する操作者と理由。
const (
	autoPurgeActor  = "system"
	autoPurgeReason = "auto_purge"
)

var (
	// ErrUserPendingDeletion は削除予約中の User の無効化と再有効化で返る。削除予約を
	// 取り消せるのは、猶予期間を確かめる RestoreUser だけである。
	ErrUserPendingDeletion = errors.New("user is pending deletion")
	// ErrUserNotPendingDeletion は Restore 対象が PendingDeletion でない場合に返る。
	ErrUserNotPendingDeletion = errors.New("user is not pending deletion")
	// ErrRestoreGracePeriodExpired は猶予期間を過ぎた user の Restore で返る。
	ErrRestoreGracePeriodExpired = errors.New("soft-delete grace period has expired")
)

// SoftDeleteUserInput は soft-delete (削除予約) の入力。
type SoftDeleteUserInput struct {
	CheckCurrent func(*userdomain.User) error
	ActorUserID  string
	Sub          string
	Reason       string
	Now          time.Time
}

// SoftDeleteUser は user を PendingDeletion に遷移させ UserSoftDeleted を emit する。
// PII / Consent / RefreshToken / Session は温存し (cascade しない)、猶予期間内は
// RestoreUser で Active に復元できる。記憶済みの端末は無効化と同じく失効させ、復元しても戻さない。
// 既に PendingDeletion なら状態もイベントも変えず、止める作用の残りだけを完了する。
// actor.Sub == target.Sub かつ admin / system_admin role の場合は ErrSelfDeleteForbidden。
func SoftDeleteUser(ctx context.Context, deps AdminUserDeps, in SoftDeleteUserInput) error {
	user, err := loadTenantUser(ctx, deps, in.Sub)
	if err != nil {
		return err
	}
	if in.ActorUserID == user.ID && hasPrivilegedRole(user.Roles) {
		return ErrSelfDeleteForbidden
	}
	now := idmusecases.NormalizedNow(in.Now)
	// 読んだ後に確定した完全削除、別の予約、パスワードの変更を戻さないよう、固定した最新の行で判断し、状態だけを変える。
	changed := false
	updated, err := deps.UserRepo.Update(ctx, user.ID, func(current *userdomain.User) (bool, error) {
		if current.TenantID != user.TenantID {
			return false, idmusecases.ErrUserNotFound
		}
		if in.ActorUserID == current.ID && hasPrivilegedRole(current.Roles) {
			return false, ErrSelfDeleteForbidden
		}
		if in.CheckCurrent != nil {
			if err := in.CheckCurrent(current); err != nil {
				return false, err
			}
		}
		if current.Lifecycle.EffectiveStatus() == idmdomain.UserStatusPendingDeletion {
			return false, nil
		}
		current.Lifecycle.Status = idmdomain.UserStatusPendingDeletion
		current.Lifecycle.StatusChangedAt = &now
		current.UpdatedAt = now
		changed = true
		return true, current.Validate()
	})
	if err != nil {
		return err
	}
	if updated == nil {
		return missingUserError(in.CheckCurrent)
	}
	if !changed {
		// 前回の伝播が途中で失敗していても、削除の予約の再実行で残った作用を終える。
		return resumeUserStop(ctx, deps, updated, in.ActorUserID, &idmdomain.UserSoftDeleted{
			At: stoppedAt(updated), TenantID: updated.TenantID, ActorUserID: in.ActorUserID, TargetUserID: updated.ID, Reason: in.Reason,
		}, now)
	}
	if err := syncDynamicGroups(ctx, deps, updated, now); err != nil {
		return err
	}
	if err := idmusecases.EmitRevoking(ctx, deps.Emit, deps.Revocation, &idmdomain.UserSoftDeleted{
		At: now, TenantID: updated.TenantID, ActorUserID: in.ActorUserID, TargetUserID: updated.ID, Reason: in.Reason,
	}); err != nil {
		return err
	}
	notifyProvisioning(ctx, deps, updated.TenantID, updated.ID, userports.ProvisioningUserDeleted, now)
	return stopUserEffects(ctx, deps, updated.TenantID, updated.ID, in.ActorUserID, now)
}

// RestoreUser は PendingDeletion の user を Active に戻し UserRestored を emit する。
// PII / credential は温存されたままなのでログインは通常どおり再開する。PendingDeletion
// でない場合は ErrUserNotPendingDeletion、猶予期間を過ぎている場合は
// ErrRestoreGracePeriodExpired を返す。自分自身 (admin/system_admin) は reject する。
func RestoreUser(
	ctx context.Context, deps AdminUserDeps, actorUserID, targetUserID string, now time.Time,
) (*userdomain.User, error) {
	user, err := loadTenantUser(ctx, deps, targetUserID)
	if err != nil {
		return nil, err
	}
	now = idmusecases.NormalizedNow(now)
	// 読んだ後に確定した完全削除やパスワードの変更を戻さないよう、固定した最新の行で可否を判断し、状態だけを変える。
	updated, err := deps.UserRepo.Update(ctx, user.ID, func(current *userdomain.User) (bool, error) {
		if current.TenantID != user.TenantID {
			return false, idmusecases.ErrUserNotFound
		}
		if actorUserID == current.ID && hasPrivilegedRole(current.Roles) {
			return false, ErrSelfDeleteForbidden
		}
		if current.Lifecycle.EffectiveStatus() != idmdomain.UserStatusPendingDeletion {
			return false, ErrUserNotPendingDeletion
		}
		if softDeleteExpired(current, now, deps.graceSeconds()) {
			return false, ErrRestoreGracePeriodExpired
		}
		current.Lifecycle.Status = idmdomain.UserStatusActive
		current.Lifecycle.StatusChangedAt = &now
		current.UpdatedAt = now
		return true, nil
	})
	if err != nil {
		return nil, err
	}
	if updated == nil {
		return nil, idmusecases.ErrUserNotFound
	}
	if err := syncDynamicGroups(ctx, deps, updated, now); err != nil {
		return nil, err
	}
	if err := idmusecases.AdminEmit(deps.Emit, &idmdomain.UserRestored{
		At: now, TenantID: updated.TenantID, ActorUserID: actorUserID, TargetUserID: updated.ID,
	}); err != nil {
		return nil, err
	}
	// 下流では、削除の予約を DeprovisionPolicy に従って無効化、削除、予約のどれかにしている。
	// 再有効化として通知すれば、Provisioning がそのどれからも有効な User へ戻す。
	notifyProvisioning(ctx, deps, updated.TenantID, updated.ID, userports.ProvisioningUserEnabled, now)
	return updated, nil
}

// PurgeExpiredSoftDeleted は、文脈のテナントで猶予期間を過ぎた PendingDeletion の User を
// 操作者 system、理由 auto_purge で完全削除し、匿名化の後に失敗した完全削除を再開する。
// Batch の保持期限の削除が呼ぶ。一人の失敗で残りを止めず、失敗をまとめて返す。
func PurgeExpiredSoftDeleted(ctx context.Context, deps AdminUserDeps, now time.Time) error {
	now = idmusecases.NormalizedNow(now)
	candidates, err := deps.UserRepo.ListPurgeCandidates(ctx, tenantports.TenantID(ctx))
	if err != nil {
		return err
	}
	grace := deps.graceSeconds()
	var failures []error
	for _, user := range candidates {
		resumable := user.IsDeleted() && user.Lifecycle.PendingPurge != nil
		expired := user.Lifecycle.EffectiveStatus() == idmdomain.UserStatusPendingDeletion && softDeleteExpired(user, now, grace)
		if !resumable && !expired {
			continue
		}
		in := DeleteUserInput{ActorUserID: autoPurgeActor, Sub: user.ID, Reason: autoPurgeReason, Now: now}
		if !resumable {
			// 候補を選んだ後に復元された User は消さない。
			in.CheckCurrent = func(current *userdomain.User) error {
				if current.Lifecycle.EffectiveStatus() != idmdomain.UserStatusPendingDeletion || !softDeleteExpired(current, now, grace) {
					return kernel.ErrPreconditionFailed
				}
				return nil
			}
		}
		if err := DeleteUser(ctx, deps, in); err != nil && !errors.Is(err, kernel.ErrPreconditionFailed) {
			failures = append(failures, fmt.Errorf("purge user %s: %w", user.ID, err))
		}
	}
	return errors.Join(failures...)
}

// softDeleteExpired は PendingDeletion の user が猶予期間を過ぎたかを返す。
// status_changed_at が無い場合は期限切れ扱いにしない (安全側)。
func softDeleteExpired(user *userdomain.User, now time.Time, graceSeconds int) bool {
	changed := user.Lifecycle.StatusChangedAt
	if changed == nil {
		return false
	}
	return now.After(changed.Add(time.Duration(graceSeconds) * time.Second))
}

// effectiveUserAttributeDefs は組み込み属性 + tenant 固有 schema を結合した実効定義を返す。
// AttrSchemaRepo 未配線 (nil) の場合は組み込み属性のみで検証する。
func effectiveUserAttributeDefs(
	ctx context.Context, repo userports.TenantUserAttributeSchemaRepository, tenantID string,
) ([]userdomain.UserAttributeDef, error) {
	defs := userdomain.BuiltinUserAttributeDefs()
	if repo == nil {
		return defs, nil
	}
	schema, err := repo.FindByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if schema != nil {
		defs = append(defs, schema.Attributes...)
	}
	return defs, nil
}

func anonymizeUser(user *userdomain.User, now time.Time) *userdomain.User {
	tombstone := *user
	tombstone.PreferredUsername = "deleted:" + user.ID
	tombstone.PasswordHash = deletedPasswordHashSentinel
	tombstone.Name = nil
	tombstone.GivenName = nil
	tombstone.FamilyName = nil
	tombstone.Email = nil
	tombstone.EmailVerified = false
	tombstone.MfaEnrolled = false
	tombstone.Roles = []string{}
	tombstone.Attributes = nil
	tombstone.UpdatedAt = now
	tombstone.Lifecycle = userdomain.UserLifecycle{Status: idmdomain.UserStatusDeleted, StatusChangedAt: &now}
	return &tombstone
}

func cascadeDeleteForSub(ctx context.Context, deps AdminUserDeps, tenantID, sub string) error {
	if deps.ConsentRepo != nil {
		unrevoked, err := deps.ConsentRepo.DeleteAllForSub(ctx, sub)
		if err != nil {
			return err
		}
		// 撤回していない同意は consents の枠を占めていた。削除の直後に減らし、削除が確定してから
		// 減算までの窓を短くする。窓で失敗すると、再実行の削除は 0 件を返すので枠は戻らない。
		if deps.QuotaRepo != nil && unrevoked > 0 {
			if err := deps.QuotaRepo.Decrement(ctx, tenantID, tenancydomain.ResourceConsents, unrevoked); err != nil {
				return err
			}
		}
	}
	if deps.RefreshStore != nil {
		if err := deps.RefreshStore.DeleteAllForSub(ctx, sub); err != nil {
			return err
		}
	}
	if deps.SessionStore != nil {
		if err := deps.SessionStore.DeleteAllForSub(ctx, sub); err != nil {
			return err
		}
	}
	if deps.UserCredentials == nil {
		return errors.New("user credential purger is required")
	}
	if err := deps.UserCredentials.PurgeUserCredentials(ctx, sub); err != nil {
		return err
	}
	if deps.DeviceCodeStore != nil {
		if err := deps.DeviceCodeStore.DeleteAllForSub(ctx, sub); err != nil {
			return err
		}
	}
	if deps.ApprovalRequestStore != nil {
		if err := deps.ApprovalRequestStore.DeleteAllForSub(ctx, sub); err != nil {
			return err
		}
	}
	return nil
}

// passwordIdentifiers は、初回のパスワードに含めてはならない識別子を返す。
func passwordIdentifiers(username string, email *string) []string {
	identifiers := []string{username}
	if email != nil {
		identifiers = append(identifiers, *email)
	}
	return identifiers
}
