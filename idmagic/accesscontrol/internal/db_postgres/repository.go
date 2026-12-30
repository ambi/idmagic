// Package db_postgres は Authorization モジュールの PostgreSQL アダプター。
// 差分の適用と書き込みバージョンの前進は 1 トランザクションで行い、部分適用を残さない。
package db_postgres

import (
	"context"
	"errors"
	"slices"

	accessdomain "github.com/ambi/idmagic/idmagic/accesscontrol/internal/domain"
	accessinternalports "github.com/ambi/idmagic/idmagic/accesscontrol/internal/ports"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// defaultListLimit は limit 未指定の一覧に適用する上限。無制限の走査を作らない。
const defaultListLimit = 1000

// RelationTupleRepository は関係タプルを PostgreSQL に永続化する。クエリは sqlc 生成。
type RelationTupleRepository struct{ Pool sharedpg.DB }

func (r *RelationTupleRepository) ListSubjects(ctx context.Context, tenantID string, resource accessdomain.ObjectRef, relation, scope string) ([]accessdomain.SubjectRef, error) {
	rows, err := New(r.Pool).ListRelationTupleSubjects(ctx, ListRelationTupleSubjectsParams{
		TenantID: tenantID, ResourceType: resource.Type, ResourceID: resource.ID, Relation: relation, Scope: scope,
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
				SubjectType: row.SubjectType, SubjectID: row.SubjectID, SubjectRelation: row.SubjectRelation, Scopes: row.Scopes,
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
		tuple := accessdomain.RelationTuple{
			Resource: accessdomain.ObjectRef{Type: row.ResourceType, ID: row.ResourceID},
			Relation: row.Relation,
			Subject:  accessdomain.SubjectRef{Type: row.SubjectType, ID: row.SubjectID, Relation: row.SubjectRelation},
			Scopes:   row.Scopes,
		}
		if err := tuple.Validate(); err != nil {
			return nil, err
		}
		out = append(out, tuple)
	}
	return out, nil
}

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
	for _, t := range write.Writes {
		affected, err := queries.UpsertRelationTuple(ctx, UpsertRelationTupleParams{
			TenantID: tenantID, ResourceType: t.Resource.Type, ResourceID: t.Resource.ID, Relation: t.Relation,
			SubjectType: t.Subject.Type, SubjectID: t.Subject.ID, SubjectRelation: t.Subject.Relation, Scopes: t.Scopes,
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
