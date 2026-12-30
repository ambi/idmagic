package db_postgres

import (
	"context"
	"encoding/json"
	"errors"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
)

// TenantUserAttributeSchemaRepository は tenant ごとの custom 属性定義を保持する。
// 定義一覧は attributes JSONB 列に格納する。クエリは sqlc 生成;
// Pool は DBTX を構造的に満たす。
type TenantUserAttributeSchemaRepository struct{ Pool sharedpg.DB }

func (r *TenantUserAttributeSchemaRepository) FindByTenant(
	ctx context.Context, tenantID string,
) (*userdomain.TenantUserAttributeSchema, error) {
	return findUserAttributeSchema(ctx, New(r.Pool), tenantID)
}

func findUserAttributeSchema(ctx context.Context, q *Queries, tenantID string) (*userdomain.TenantUserAttributeSchema, error) {
	row, err := q.FindTenantUserAttributeSchemaByTenant(ctx, tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	s := &userdomain.TenantUserAttributeSchema{
		TenantID:  row.TenantID,
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
	if len(row.Attributes) > 0 {
		if err := json.Unmarshal(row.Attributes, &s.Attributes); err != nil {
			return nil, err
		}
	}
	return s, s.Validate()
}

// Save は、定義と一意性の表を一つのトランザクションで保存する。unique の属性の値を、削除されて
// いない User から写し直し、値の重なる属性は AttributeValuesNotUniqueError で拒否する。
func (r *TenantUserAttributeSchemaRepository) Save(ctx context.Context, s *userdomain.TenantUserAttributeSchema) error {
	if err := s.Validate(); err != nil {
		return err
	}
	_, err := r.Update(ctx, s.TenantID, func(_ *userdomain.TenantUserAttributeSchema) (*userdomain.TenantUserAttributeSchema, error) {
		return s, nil
	})
	return err
}

func (r *TenantUserAttributeSchemaRepository) Update(ctx context.Context, tenantID string, change func(*userdomain.TenantUserAttributeSchema) (*userdomain.TenantUserAttributeSchema, error)) (*userdomain.TenantUserAttributeSchema, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*userdomain.TenantUserAttributeSchema, error) {
		q := New(tx)
		if err := q.LockUniqueAttributeValuesExclusive(ctx, tenantID); err != nil {
			return nil, err
		}
		current, err := findUserAttributeSchema(ctx, q, tenantID)
		if err != nil {
			return nil, err
		}
		s, err := change(current)
		if err != nil {
			return nil, err
		}
		if err := s.Validate(); err != nil {
			return nil, err
		}
		attributes, err := json.Marshal(s.Attributes)
		if err != nil {
			return nil, err
		}
		if err := q.SaveTenantUserAttributeSchema(ctx, SaveTenantUserAttributeSchemaParams{
			TenantID:   s.TenantID,
			Attributes: attributes,
			CreatedAt:  s.CreatedAt,
			UpdatedAt:  s.UpdatedAt,
		}); err != nil {
			return nil, err
		}
		if err := rewriteUniqueAttributeValues(ctx, q, s); err != nil {
			return nil, err
		}
		return s, nil
	})
}

// rewriteUniqueAttributeValues は、テナントの一意性の表を、s の unique の属性の値で写し直す。
func rewriteUniqueAttributeValues(ctx context.Context, q *Queries, s *userdomain.TenantUserAttributeSchema) error {
	if err := q.DeleteTenantUniqueAttributeValues(ctx, s.TenantID); err != nil {
		return err
	}
	for _, def := range s.UniqueDefs() {
		key := def.Key
		var err error
		if def.CaseInsensitive {
			err = copyNormalizedUniqueValues(ctx, q, s.TenantID, def)
		} else {
			err = q.CopyUniqueAttributeValues(ctx, CopyUniqueAttributeValuesParams{AttributeKey: key, TenantID: s.TenantID})
		}
		if isUniqueAttributeValueViolation(err) {
			return &userports.AttributeValuesNotUniqueError{Key: key}
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func copyNormalizedUniqueValues(ctx context.Context, q *Queries, tenantID string, def userdomain.UserAttributeDef) error {
	rows, err := q.ListUsersByTenant(ctx, tenantID)
	if err != nil {
		return err
	}
	for _, row := range rows {
		u, err := userFromRow(row)
		if err != nil {
			return err
		}
		value, ok := u.UniqueValue(def)
		if !ok {
			continue
		}
		if err := q.InsertUserUniqueAttributeValue(ctx, InsertUserUniqueAttributeValueParams{TenantID: tenantID, AttributeKey: def.Key, Value: value, UserID: u.ID}); err != nil {
			return err
		}
	}
	return nil
}

// Delete は、定義を消し、テナントの一意性の表を組み込みの unique の属性だけで写し直す。
func (r *TenantUserAttributeSchemaRepository) Delete(ctx context.Context, tenantID string) error {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := New(tx)
	if err := q.LockUniqueAttributeValuesExclusive(ctx, tenantID); err != nil {
		return err
	}
	if err := rewriteUniqueAttributeValues(ctx, q, &userdomain.TenantUserAttributeSchema{TenantID: tenantID}); err != nil {
		return err
	}
	if err := q.DeleteTenantUserAttributeSchema(ctx, tenantID); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
