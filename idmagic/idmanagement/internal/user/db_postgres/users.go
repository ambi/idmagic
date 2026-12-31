package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// UserRepository (IdManagement)。クエリは sqlc 生成;
// Pool は DBTX を構造的に満たす。
type UserRepository struct {
	Pool sharedpg.DB
	// RecordStopInTx は、User を止める変更と同じトランザクションで失効を記録する。失効の所有者を知らずに
	// 済むよう、組み立て地点が結ぶ。nil なら記録しない。
	RecordStopInTx func(ctx context.Context, tx pgx.Tx, event spec.DomainEvent) error
	// HistoryInTx は、初期パスワードの履歴を User と同じトランザクションで書く先を作る。履歴の所有者が渡す。
	HistoryInTx func(pgx.Tx) userports.PasswordHistoryWriter
}

var errPasswordHistoryUnwired = errors.New("user repository: creating a user with a password requires a transactional password history writer")

// stopEvent は、user の状態が止まった状態なら、状態を変えた時刻の停止のイベントを返す。
func stopEvent(user *userdomain.User) spec.DomainEvent {
	at := user.UpdatedAt
	if user.Lifecycle.StatusChangedAt != nil {
		at = *user.Lifecycle.StatusChangedAt
	}
	switch user.Lifecycle.EffectiveStatus() {
	case idmdomain.UserStatusDisabled:
		return &idmdomain.UserDisabled{At: at, TenantID: user.TenantID, TargetUserID: user.ID}
	case idmdomain.UserStatusPendingDeletion:
		return &idmdomain.UserSoftDeleted{At: at, TenantID: user.TenantID, TargetUserID: user.ID}
	case idmdomain.UserStatusActive, idmdomain.UserStatusDeleted:
	}
	return nil
}

func escapeLikePattern(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func userFromRow(row *User) (*userdomain.User, error) {
	u := &userdomain.User{
		ID:                row.ID,
		TenantID:          row.TenantID,
		PreferredUsername: row.PreferredUsername,
		PasswordHash:      row.PasswordHash,
		EmailVerified:     row.EmailVerified,
		MfaEnrolled:       row.MfaEnrolled,
		CreatedAt:         row.CreatedAt,
		UpdatedAt:         row.UpdatedAt,
	}
	if row.Name.Valid {
		u.Name = &row.Name.String
	}
	if row.GivenName.Valid {
		u.GivenName = &row.GivenName.String
	}
	if row.FamilyName.Valid {
		u.FamilyName = &row.FamilyName.String
	}
	if row.Email.Valid {
		u.Email = &row.Email.String
	}
	if err := json.Unmarshal(row.Roles, &u.Roles); err != nil {
		return nil, err
	}
	if len(row.Lifecycle) > 0 {
		if err := json.Unmarshal(row.Lifecycle, &u.Lifecycle); err != nil {
			return nil, err
		}
	}
	if len(row.Attributes) > 0 {
		if err := json.Unmarshal(row.Attributes, &u.Attributes); err != nil {
			return nil, err
		}
	}
	return u, u.Validate()
}

func textOrNil(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}

// FindBySub は UUID でない sub を、存在しない User として扱う。トークンや SET から届く値である。
func (r *UserRepository) FindBySub(ctx context.Context, sub string) (*userdomain.User, error) {
	if !sharedpg.IsUUIDText(sub) {
		return nil, nil
	}
	row, err := New(r.Pool).FindUserBySub(ctx, sub)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return userFromRow(row)
}

func (r *UserRepository) FindBySubIncludingDeleted(ctx context.Context, sub string) (*userdomain.User, error) {
	if !sharedpg.IsUUIDText(sub) {
		return nil, nil
	}
	row, err := New(r.Pool).FindUserBySubIncludingDeleted(ctx, sub)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return userFromRow(row)
}

func (r *UserRepository) FindByUsername(ctx context.Context, tenantID, username string) (*userdomain.User, error) {
	row, err := New(r.Pool).FindUserByUsername(ctx, FindUserByUsernameParams{
		TenantID: tenantID, PreferredUsernameKey: idmdomain.NameKey(username),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return userFromRow(row)
}

func (r *UserRepository) FindByLoginIdentifier(ctx context.Context, tenantID, attributeKey, identifier string) (*userdomain.User, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*userdomain.User, error) {
		q := New(tx)
		if err := q.LockUniqueAttributeValuesShared(ctx, tenantID); err != nil {
			return nil, err
		}
		schema, err := findUserAttributeSchema(ctx, q, tenantID)
		if err != nil || schema == nil {
			return nil, err
		}
		def, valid := schema.LoginIdentifier(attributeKey)
		if !valid {
			return nil, nil
		}
		want := idmdomain.NameKey(identifier)
		id, err := q.FindUniqueAttributeUserID(ctx, FindUniqueAttributeUserIDParams{TenantID: tenantID, AttributeKey: attributeKey, Value: want})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		row, err := q.FindUserBySub(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		u, err := userFromRow(row)
		if err != nil {
			return nil, err
		}
		value, ok := u.UniqueValue(def)
		if u.TenantID != tenantID || !ok || value != want {
			return nil, nil
		}
		return u, nil
	})
}

func (r *UserRepository) FindByEmail(ctx context.Context, tenantID, email string) (*userdomain.User, error) {
	key := idmdomain.EmailKey(email)
	if key == "" {
		return nil, nil
	}
	row, err := New(r.Pool).FindUserByEmail(ctx, FindUserByEmailParams{
		TenantID: tenantID, EmailKey: pgtype.Text{String: key, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return userFromRow(row)
}

func (r *UserRepository) ListRoleNames(ctx context.Context, tenantID string) ([]string, error) {
	return New(r.Pool).ListRoleNames(ctx, tenantID)
}

func (r *UserRepository) FindAll(ctx context.Context, tenantID string) ([]*userdomain.User, error) {
	rows, err := New(r.Pool).ListUsersByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]*userdomain.User, 0, len(rows))
	for _, row := range rows {
		u, err := userFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, nil
}

func (r *UserRepository) ListPurgeCandidates(ctx context.Context, tenantID string) ([]*userdomain.User, error) {
	return usersFromRows(New(r.Pool).ListUserPurgeCandidates(ctx, tenantID))
}

// ListPage implements ports.UserRepository.ListPage: keyset
// pagination ordered by (preferred_username, id) ascending, strictly after
// the given keyset ("", "" for the first page).
func (r *UserRepository) ListPage(ctx context.Context, tenantID, afterUsername, afterID string, limit int) ([]*userdomain.User, error) {
	q := New(r.Pool)
	var rows []*User
	var err error
	if afterUsername == "" && afterID == "" {
		rows, err = q.ListUsersByTenantPage(ctx, ListUsersByTenantPageParams{
			TenantID: tenantID,
			Limit:    int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	} else {
		rows, err = q.ListUsersByTenantPageAfter(ctx, ListUsersByTenantPageAfterParams{
			TenantID:      tenantID,
			AfterUsername: afterUsername,
			AfterID:       afterID,
			PageLimit:     int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	}
	if err != nil {
		return nil, err
	}
	out := make([]*userdomain.User, 0, len(rows))
	for _, row := range rows {
		u, err := userFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, nil
}

func (r *UserRepository) ListPageBefore(ctx context.Context, tenantID, beforeUsername, beforeID string, limit int) ([]*userdomain.User, error) {
	q := New(r.Pool)
	var rows []*User
	var err error
	if beforeUsername == "" && beforeID == "" {
		rows, err = q.ListUsersByTenantPageEnd(ctx, ListUsersByTenantPageEndParams{TenantID: tenantID, PageLimit: int32(limit)}) //nolint:gosec // caller clamps limit to a small positive bound
	} else {
		rows, err = q.ListUsersByTenantPageBefore(ctx, ListUsersByTenantPageBeforeParams{
			TenantID: tenantID, BeforeUsername: beforeUsername, BeforeID: beforeID,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	}
	if err != nil {
		return nil, err
	}
	slices.Reverse(rows)
	out := make([]*userdomain.User, 0, len(rows))
	for _, row := range rows {
		u, err := userFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, nil
}

func (r *UserRepository) ListPageFiltered(ctx context.Context, tenantID, query string, status *idmdomain.UserStatus, afterUsername, afterID string, limit int) ([]*userdomain.User, error) {
	q := New(r.Pool)
	filterStatus := ""
	if status != nil {
		filterStatus = string(*status)
	}
	var rows []*User
	var err error
	if afterUsername == "" && afterID == "" {
		rows, err = q.ListUsersByTenantPageFiltered(ctx, ListUsersByTenantPageFilteredParams{
			TenantID: tenantID, FilterQuery: escapeLikePattern(query), FilterStatus: filterStatus,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	} else {
		rows, err = q.ListUsersByTenantPageAfterFiltered(ctx, ListUsersByTenantPageAfterFilteredParams{
			TenantID: tenantID, FilterQuery: escapeLikePattern(query), FilterStatus: filterStatus,
			AfterUsername: afterUsername, AfterID: afterID,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	}
	return usersFromRows(rows, err)
}

func (r *UserRepository) ListPageBeforeFiltered(ctx context.Context, tenantID, query string, status *idmdomain.UserStatus, beforeUsername, beforeID string, limit int) ([]*userdomain.User, error) {
	filterStatus := ""
	if status != nil {
		filterStatus = string(*status)
	}
	q := New(r.Pool)
	var rows []*User
	var err error
	if beforeUsername == "" && beforeID == "" {
		rows, err = q.ListUsersByTenantPageEndFiltered(ctx, ListUsersByTenantPageEndFilteredParams{
			TenantID: tenantID, FilterQuery: escapeLikePattern(query), FilterStatus: filterStatus,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	} else {
		rows, err = q.ListUsersByTenantPageBeforeFiltered(ctx, ListUsersByTenantPageBeforeFilteredParams{
			TenantID: tenantID, FilterQuery: escapeLikePattern(query), FilterStatus: filterStatus,
			BeforeUsername: beforeUsername, BeforeID: beforeID,
			PageLimit: int32(limit), //nolint:gosec // caller clamps limit to a small positive bound
		})
	}
	if err == nil {
		slices.Reverse(rows)
	}
	return usersFromRows(rows, err)
}

func (r *UserRepository) Count(ctx context.Context, tenantID string) (int64, error) {
	return New(r.Pool).CountUsersByTenant(ctx, tenantID)
}

func (r *UserRepository) CountHoldingQuota(ctx context.Context, tenantID string) (int64, error) {
	return New(r.Pool).CountUsersHoldingQuota(ctx, tenantID)
}

func (r *UserRepository) CountFiltered(ctx context.Context, tenantID, query string, status *idmdomain.UserStatus) (int64, error) {
	filterStatus := ""
	if status != nil {
		filterStatus = string(*status)
	}
	return New(r.Pool).CountUsersByTenantFiltered(ctx, CountUsersByTenantFilteredParams{
		TenantID: tenantID, FilterQuery: escapeLikePattern(query), FilterStatus: filterStatus,
	})
}

func usersFromRows(rows []*User, err error) ([]*userdomain.User, error) {
	if err != nil {
		return nil, err
	}
	out := make([]*userdomain.User, 0, len(rows))
	for _, row := range rows {
		user, err := userFromRow(row)
		if err != nil {
			return nil, err
		}
		out = append(out, user)
	}
	return out, nil
}

// Create は、User の行、unique の属性の値、動的グループの所属を一つのトランザクションで保存する。
func (r *UserRepository) Create(ctx context.Context, u *userdomain.User) error {
	_, err := sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (struct{}, error) {
		return struct{}{}, createUserInTx(ctx, tx, u)
	})
	return err
}

func (r *UserRepository) CreateWithPasswordHistory(ctx context.Context, u *userdomain.User, encoded string) error {
	if r.HistoryInTx == nil {
		return errPasswordHistoryUnwired
	}
	_, err := sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (struct{}, error) {
		if err := createUserInTx(ctx, tx, u); err != nil {
			return struct{}{}, err
		}
		return struct{}{}, r.HistoryInTx(tx).Add(ctx, u.ID, encoded, u.CreatedAt)
	})
	return err
}

// Update は、change が User を無効化するか削除を予約したら、失効の記録も同じトランザクションで確定する。
func (r *UserRepository) Update(ctx context.Context, sub string, change userports.UserChange) (*userdomain.User, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var stopped spec.DomainEvent
	updated, err := updateUserInTx(ctx, tx, sub, func(user *userdomain.User) (bool, error) {
		before := user.Lifecycle.EffectiveStatus()
		changed, err := change(user)
		if changed && user.Lifecycle.EffectiveStatus() != before {
			stopped = stopEvent(user)
		}
		return changed, err
	})
	if err != nil {
		return nil, err
	}
	if stopped != nil && r.RecordStopInTx != nil {
		if err := r.RecordStopInTx(ctx, tx, stopped); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return updated, nil
}

// AdvancePurge は、手順を一文の条件付き更新で進める。同じ手順を進める二つの呼び出しのうち、一方だけが true を返す。
func (r *UserRepository) AdvancePurge(ctx context.Context, sub string, from, to userdomain.PurgeStep) (bool, error) {
	advanced, err := New(r.Pool).AdvanceUserPurge(ctx, AdvanceUserPurgeParams{ID: sub, Step: string(from), NextStep: string(to)})
	return advanced > 0, err
}

// UserWriterInTx は、呼び出し側のトランザクションで User を保存する UserWriter を返す。
// ほかのモジュールの書き込みと User の変更を同じトランザクションで確定させるため、組み立て地点が渡す。
func UserWriterInTx(tx pgx.Tx) userports.UserWriter { return txUserWriter{tx: tx} }

type txUserWriter struct{ tx pgx.Tx }

func (w txUserWriter) Create(ctx context.Context, u *userdomain.User) error {
	return createUserInTx(ctx, w.tx, u)
}

func (w txUserWriter) Update(ctx context.Context, sub string, change userports.UserChange) (*userdomain.User, error) {
	return updateUserInTx(ctx, w.tx, sub, change)
}

// createUserInTx は、User の行と、その User の動的グループの所属を、呼び出し側のトランザクションで作る。
func createUserInTx(ctx context.Context, tx pgx.Tx, u *userdomain.User) error {
	if err := internalSaveUser(ctx, tx, u, createUserRow); err != nil {
		return err
	}
	_, err := syncMemberships(ctx, New(tx), subjectOf(u), nil, u.UpdatedAt)
	return err
}

// updateUserInTx は行を FOR UPDATE で固定して読み直し、change を当てて同じトランザクションで保存する。
// 固定はトランザクションの終わりまで続くので、その間の別の書き込みは確定を待つ。
// 規則の入力が変わったら、動的グループの所属も同じトランザクションで改める。
func updateUserInTx(ctx context.Context, tx pgx.Tx, sub string, change userports.UserChange) (*userdomain.User, error) {
	row, err := New(tx).FindUserBySubForUpdate(ctx, sub)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	user, err := userFromRow(row)
	if err != nil {
		return nil, err
	}
	changed, err := change(user)
	if err != nil {
		return nil, err
	}
	if !changed {
		return user, nil
	}
	if err := internalSaveUser(ctx, tx, user, updateUserRow); err != nil {
		return nil, err
	}
	// change は user の対応表をその場で書き換え得るので、変更の前の値は行から作り直す。
	before, err := userFromRow(row)
	if err != nil {
		return nil, err
	}
	if !groupdomain.SameDynamicRuleInputs(*before, *user) {
		if _, err := syncMemberships(ctx, New(tx), subjectOf(user), nil, user.UpdatedAt); err != nil {
			return nil, err
		}
	}
	row, err = New(tx).FindUserBySubIncludingDeleted(ctx, sub)
	if err != nil {
		return nil, err
	}
	return userFromRow(row)
}

// internalSaveUser は、呼び出し側のトランザクション tx で User の行を write で作るか更新し、その User の
// unique の属性の値を一意性の表に書き直す。値の重なりは UniqueAttributeConflictError になる。
func internalSaveUser(ctx context.Context, tx DBTX, u *userdomain.User, write func(context.Context, *Queries, CreateUserParams) error) error {
	if err := u.Validate(); err != nil {
		return err
	}
	q := New(tx)
	if err := q.LockUniqueAttributeValuesShared(ctx, u.TenantID); err != nil {
		return err
	}
	row, err := userRow(u)
	if err != nil {
		return err
	}
	if err := write(ctx, q, row); err != nil {
		return err
	}
	return writeUniqueAttributeValues(ctx, q, u)
}

func writeUniqueAttributeValues(ctx context.Context, q *Queries, u *userdomain.User) error {
	if err := q.DeleteUserUniqueAttributeValues(ctx, u.ID); err != nil {
		return err
	}
	schema, err := findUserAttributeSchema(ctx, q, u.TenantID)
	if err != nil {
		return err
	}
	if schema == nil {
		schema = &userdomain.TenantUserAttributeSchema{}
	}
	for _, def := range schema.UniqueDefs() {
		key := def.Key
		value, ok := u.UniqueValue(def)
		if !ok {
			continue
		}
		err := q.InsertUserUniqueAttributeValue(ctx, InsertUserUniqueAttributeValueParams{
			TenantID: u.TenantID, AttributeKey: key, Value: value, UserID: u.ID,
		})
		if isUniqueAttributeValueViolation(err) {
			return &userports.UniqueAttributeConflictError{Key: key}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// sqlstateUniqueViolation は PostgreSQL の unique_violation の SQLSTATE である。
const sqlstateUniqueViolation = "23505"

// isUniqueAttributeValueViolation は、err が一意性の表の主キーの違反かを返す。
func isUniqueAttributeValueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == sqlstateUniqueViolation &&
		pgErr.ConstraintName == "user_unique_attribute_values_pkey"
}

func createUserRow(ctx context.Context, q *Queries, row CreateUserParams) error {
	return q.CreateUser(ctx, row)
}

func updateUserRow(ctx context.Context, q *Queries, row CreateUserParams) error {
	return q.UpdateUser(ctx, UpdateUserParams{
		ID: row.ID, PreferredUsername: row.PreferredUsername, PreferredUsernameKey: row.PreferredUsernameKey, EmailKey: row.EmailKey,
		PasswordHash: row.PasswordHash, Name: row.Name, GivenName: row.GivenName, FamilyName: row.FamilyName,
		Email: row.Email, EmailVerified: row.EmailVerified, MfaEnrolled: row.MfaEnrolled,
		Roles: row.Roles, Lifecycle: row.Lifecycle, Attributes: row.Attributes, UpdatedAt: row.UpdatedAt,
	})
}

func userRow(u *userdomain.User) (CreateUserParams, error) {
	// lifecycle / attributes は JSONB に格納する。多値属性は本 PR では
	// 単一カラムで持ち、検索が要るようになった段階で別テーブル化する。
	roles, err := json.Marshal(u.Roles)
	if err != nil {
		return CreateUserParams{}, err
	}
	lifecycle, err := json.Marshal(u.Lifecycle)
	if err != nil {
		return CreateUserParams{}, err
	}
	attributes, err := json.Marshal(u.Attributes)
	if err != nil {
		return CreateUserParams{}, err
	}
	return CreateUserParams{
		ID:                u.ID,
		TenantID:          u.TenantID,
		PreferredUsername: u.PreferredUsername,
		PasswordHash:      u.PasswordHash,
		Name:              textOrNil(u.Name),
		GivenName:         textOrNil(u.GivenName),
		FamilyName:        textOrNil(u.FamilyName),
		Email:             textOrNil(u.Email),
		EmailVerified:     u.EmailVerified,
		MfaEnrolled:       u.MfaEnrolled,
		Roles:             roles,
		Lifecycle:         lifecycle,
		Attributes:        attributes,
		CreatedAt:         u.CreatedAt,
		UpdatedAt:         u.UpdatedAt,
		// 一意索引と検索が使う比較キーは、アプリケーションの判定と同じ関数で作る。
		PreferredUsernameKey: idmdomain.NameKey(u.PreferredUsername),
		EmailKey:             emailKeyOrNil(u.Email),
	}, nil
}

func emailKeyOrNil(email *string) pgtype.Text {
	if email == nil || idmdomain.EmailKey(*email) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: idmdomain.EmailKey(*email), Valid: true}
}
