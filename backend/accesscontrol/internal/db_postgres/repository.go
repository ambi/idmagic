// Package db_postgres は Authorization モジュールの PostgreSQL アダプター。
// 差分の適用と書き込みバージョンの前進は 1 トランザクションで行い、部分適用を残さない。
package db_postgres

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"

	accessdomain "github.com/ambi/idmagic/backend/accesscontrol/internal/domain"
	accessinternalports "github.com/ambi/idmagic/backend/accesscontrol/internal/ports"
	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// isVersionTaken は、同時の登録が同じバージョンを先に挿入したことによる一意制約の違反かを判定する。
func isVersionTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" &&
		pgErr.ConstraintName == "authorization_models_tenant_version_key"
}

// defaultListLimit は limit 未指定の一覧に適用する上限。無制限の走査を作らない。
const defaultListLimit = 1000

// RelationTupleRepository は関係タプルを PostgreSQL に永続化する。クエリは sqlc 生成。
type RelationTupleRepository struct{ Pool sharedpg.DB }

func (r *RelationTupleRepository) ListSubjects(ctx context.Context, tenantID string, resource accessdomain.ObjectRef, relation string) ([]accessdomain.SubjectRef, error) {
	rows, err := New(r.Pool).ListRelationTupleSubjects(ctx, ListRelationTupleSubjectsParams{
		TenantID: tenantID, ResourceType: resource.Type, ResourceID: resource.ID, Relation: relation,
	})
	if err != nil {
		return nil, err
	}
	out := make([]accessdomain.SubjectRef, 0, len(rows))
	for _, row := range rows {
		out = append(out, accessdomain.SubjectRef{Type: row.SubjectType, ID: row.SubjectID, Relation: row.SubjectRelation})
	}
	return out, nil
}

func (r *RelationTupleRepository) List(ctx context.Context, tenantID string, filter accessinternalports.RelationTupleFilter, page accessinternalports.RelationTuplePage) ([]accessdomain.RelationTuple, error) {
	var rows []*ListRelationTuplesRow
	if page.Backward {
		params := ListRelationTuplesBeforeParams{
			TenantID: tenantID,
			Column2:  filter.ResourceType,
			Column3:  filter.ResourceID,
			Column4:  filter.Relation,
			Column5:  filter.SubjectType,
			Column6:  filter.SubjectID,
			Limit:    boundedLimit(page.Limit),
		}
		if page.Boundary != nil {
			params.BeforeResourceType = pgtype.Text{String: page.Boundary.Resource.Type, Valid: true}
			params.BeforeResourceID = pgtype.Text{String: page.Boundary.Resource.ID, Valid: true}
			params.BeforeRelation = pgtype.Text{String: page.Boundary.Relation, Valid: true}
			params.BeforeSubjectType = pgtype.Text{String: page.Boundary.Subject.Type, Valid: true}
			params.BeforeSubjectID = pgtype.Text{String: page.Boundary.Subject.ID, Valid: true}
			params.BeforeSubjectRelation = pgtype.Text{String: page.Boundary.Subject.Relation, Valid: true}
		}
		before, err := New(r.Pool).ListRelationTuplesBefore(ctx, params)
		if err != nil {
			return nil, err
		}
		rows = make([]*ListRelationTuplesRow, 0, len(before))
		for _, row := range slices.Backward(before) {
			rows = append(rows, &ListRelationTuplesRow{
				ResourceType: row.ResourceType, ResourceID: row.ResourceID, Relation: row.Relation,
				SubjectType: row.SubjectType, SubjectID: row.SubjectID, SubjectRelation: row.SubjectRelation,
			})
		}
	} else {
		params := ListRelationTuplesParams{
			TenantID: tenantID,
			Column2:  filter.ResourceType,
			Column3:  filter.ResourceID,
			Column4:  filter.Relation,
			Column5:  filter.SubjectType,
			Column6:  filter.SubjectID,
			Limit:    boundedLimit(page.Limit),
		}
		if page.Boundary != nil {
			params.AfterResourceType = pgtype.Text{String: page.Boundary.Resource.Type, Valid: true}
			params.AfterResourceID = pgtype.Text{String: page.Boundary.Resource.ID, Valid: true}
			params.AfterRelation = pgtype.Text{String: page.Boundary.Relation, Valid: true}
			params.AfterSubjectType = pgtype.Text{String: page.Boundary.Subject.Type, Valid: true}
			params.AfterSubjectID = pgtype.Text{String: page.Boundary.Subject.ID, Valid: true}
			params.AfterSubjectRelation = pgtype.Text{String: page.Boundary.Subject.Relation, Valid: true}
		}
		var err error
		rows, err = New(r.Pool).ListRelationTuples(ctx, params)
		if err != nil {
			return nil, err
		}
	}
	out := make([]accessdomain.RelationTuple, 0, len(rows))
	for _, row := range rows {
		out = append(out, accessdomain.RelationTuple{
			Resource: accessdomain.ObjectRef{Type: row.ResourceType, ID: row.ResourceID},
			Relation: row.Relation,
			Subject:  accessdomain.SubjectRef{Type: row.SubjectType, ID: row.SubjectID, Relation: row.SubjectRelation},
		})
	}
	return out, nil
}

func (r *RelationTupleRepository) ListResourceIDs(ctx context.Context, tenantID, resourceType string, limit int) ([]string, error) {
	ids, err := New(r.Pool).ListRelationTupleResourceIDs(ctx, ListRelationTupleResourceIDsParams{
		TenantID: tenantID, ResourceType: resourceType, Limit: boundedLimit(limit),
	})
	if err != nil {
		return nil, err
	}
	if ids == nil {
		return []string{}, nil
	}
	return ids, nil
}

// boundedLimit は呼び出し側の limit を上限つきの int32 に落とす。上限を超える値と
// 非正の値はどちらも既定に丸めるので、無制限の走査になる入力は存在しない。
func boundedLimit(limit int) int32 {
	if limit <= 0 || limit > defaultListLimit {
		return defaultListLimit
	}
	return int32(limit)
}

func (r *RelationTupleRepository) Write(ctx context.Context, tenantID string, write accessinternalports.TupleWrite) (accessinternalports.TupleWriteResult, error) {
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return accessinternalports.TupleWriteResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := New(r.Pool).WithTx(tx)

	result := accessinternalports.TupleWriteResult{}
	for _, t := range write.Deletes {
		affected, err := queries.DeleteRelationTuple(ctx, DeleteRelationTupleParams{
			TenantID: tenantID, ResourceType: t.Resource.Type, ResourceID: t.Resource.ID, Relation: t.Relation,
			SubjectType: t.Subject.Type, SubjectID: t.Subject.ID, SubjectRelation: t.Subject.Relation,
		})
		if err != nil {
			return accessinternalports.TupleWriteResult{}, err
		}
		result.DeletedCount += int(affected)
	}
	for _, object := range write.DeleteObjects {
		affected, err := queries.DeleteRelationTuplesForObject(ctx, DeleteRelationTuplesForObjectParams{
			TenantID: tenantID, ResourceType: object.Type, ResourceID: object.ID,
		})
		if err != nil {
			return accessinternalports.TupleWriteResult{}, err
		}
		result.DeletedCount += int(affected)
	}
	for _, t := range write.Writes {
		affected, err := queries.InsertRelationTuple(ctx, InsertRelationTupleParams{
			TenantID: tenantID, ResourceType: t.Resource.Type, ResourceID: t.Resource.ID, Relation: t.Relation,
			SubjectType: t.Subject.Type, SubjectID: t.Subject.ID, SubjectRelation: t.Subject.Relation,
		})
		if err != nil {
			return accessinternalports.TupleWriteResult{}, err
		}
		result.WrittenCount += int(affected)
	}
	version, err := queries.BumpAuthorizationWriteVersion(ctx, tenantID)
	if err != nil {
		return accessinternalports.TupleWriteResult{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return accessinternalports.TupleWriteResult{}, err
	}
	result.Version = version
	return result, nil
}

func (r *RelationTupleRepository) Version(ctx context.Context, tenantID string) (int64, error) {
	version, err := New(r.Pool).GetAuthorizationWriteVersion(ctx, tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return version, nil
}

// errModelCreatedAtRequired は、作成の時刻を渡し忘れた登録を実時計で補わずに止める。
var errModelCreatedAtRequired = errors.New("authorization model requires its creation time")

// AuthorizationModelRepository は認可モデルのバージョンを PostgreSQL に永続化する。
// バージョンの採番は INSERT の中で行い、同時登録が同じバージョンを採らないようにする。
type AuthorizationModelRepository struct{ Pool sharedpg.DB }

func (r *AuthorizationModelRepository) Publish(ctx context.Context, model *accessdomain.AuthorizationModel, expectedVersion int) (*accessdomain.AuthorizationModel, int64, error) {
	// 列は INTEGER なので、範囲外の基にしたバージョンは最新と一致しない。
	if expectedVersion < 0 || expectedVersion >= math.MaxInt32 {
		return nil, 0, accessdomain.ErrModelVersionConflict
	}
	definition, err := json.Marshal(model.ResourceTypes)
	if err != nil {
		return nil, 0, err
	}
	createdAt := model.CreatedAt
	if createdAt.IsZero() {
		return nil, 0, errModelCreatedAtRequired
	}
	tx, err := r.Pool.Begin(ctx)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	queries := New(r.Pool).WithTx(tx)

	row, err := queries.InsertAuthorizationModel(ctx, InsertAuthorizationModelParams{
		ID: model.ID, TenantID: model.TenantID, ExpectedVersion: int32(expectedVersion),
		Definition: definition, CreatedAt: createdAt,
	})
	if errors.Is(err, pgx.ErrNoRows) || isVersionTaken(err) {
		return nil, 0, accessdomain.ErrModelVersionConflict
	}
	if err != nil {
		return nil, 0, err
	}
	version, err := queries.BumpAuthorizationWriteVersion(ctx, model.TenantID)
	if err != nil {
		return nil, 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, 0, err
	}
	stored, err := modelFromRow(row)
	if err != nil {
		return nil, 0, err
	}
	return stored, version, nil
}

func (r *AuthorizationModelRepository) Latest(ctx context.Context, tenantID string) (*accessdomain.AuthorizationModel, error) {
	row, err := New(r.Pool).GetLatestAuthorizationModel(ctx, tenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return modelFromRow(row)
}

func (r *AuthorizationModelRepository) FindByVersion(ctx context.Context, tenantID string, version int) (*accessdomain.AuthorizationModel, error) {
	// バージョンは列の型 (INTEGER) を超えられないので、範囲外の要求は存在しないバージョンとして扱う。
	if version <= 0 || version > math.MaxInt32 {
		return nil, nil
	}
	row, err := New(r.Pool).GetAuthorizationModelByVersion(ctx, GetAuthorizationModelByVersionParams{
		TenantID: tenantID, Version: int32(version),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return modelFromRow(row)
}

func modelFromRow(row *AuthorizationModel) (*accessdomain.AuthorizationModel, error) {
	var resourceTypes []accessdomain.ResourceTypeDefinition
	if err := json.Unmarshal(row.Definition, &resourceTypes); err != nil {
		return nil, err
	}
	return &accessdomain.AuthorizationModel{
		ID: row.ID, TenantID: row.TenantID, Version: int(row.Version),
		ResourceTypes: resourceTypes, CreatedAt: row.CreatedAt,
	}, nil
}
