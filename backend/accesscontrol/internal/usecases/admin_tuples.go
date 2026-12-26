package usecases

import (
	"context"
	"fmt"
	"slices"
	"time"

	accessdomain "github.com/ambi/idmagic/backend/accesscontrol/internal/domain"
	accessinternalports "github.com/ambi/idmagic/backend/accesscontrol/internal/ports"
)

// TupleWriteOutcome は適用件数と適用後の整合トークン。
type TupleWriteOutcome struct {
	WrittenCount int
	DeletedCount int
	Consistency  string
}

// WriteRelationTuples は差分を検証してから 1 トランザクションで適用する。
// 1 件でもモデルに適合しなければ何も適用しない。部分適用は、書いたつもりの
// 権限が半分だけ有効という最も分かりにくい状態を作るからである。
func WriteRelationTuples(
	ctx context.Context,
	d Deps,
	tenantID string,
	write accessinternalports.TupleWrite,
	now time.Time,
) (TupleWriteOutcome, error) {
	model := accessdomain.McpOperationModel(tenantID)
	seen := map[string]struct{}{}
	writes := make([]accessdomain.RelationTuple, 0, len(write.Writes))
	for _, t := range write.Writes {
		if err := model.ValidateTuple(t); err != nil {
			return TupleWriteOutcome{}, err
		}
		if _, repeated := seen[t.Key()]; repeated {
			return TupleWriteOutcome{}, fmt.Errorf("%w: %s appears twice in writes", accessdomain.ErrTupleInvalid, t)
		}
		// 順序は意味を持たないので、並べてから保存し、順序だけの違いを変更に数えない。
		t.Scopes = slices.Clone(t.Scopes)
		slices.Sort(t.Scopes)
		writes = append(writes, t)
		seen[t.Key()] = struct{}{}
	}
	for _, t := range write.Deletes {
		// 削除はモデルから外れた古いタプルにも効く必要があるので、書式だけを見る。
		if err := t.Validate(); err != nil {
			return TupleWriteOutcome{}, err
		}
		if _, conflict := seen[t.Key()]; conflict {
			return TupleWriteOutcome{}, fmt.Errorf("%w: %s appears in both writes and deletes", accessdomain.ErrTupleInvalid, t)
		}
	}

	write.Writes = writes
	result, err := d.Tuples.Write(ctx, tenantID, write)
	if err != nil {
		return TupleWriteOutcome{}, err
	}
	consistency := accessdomain.EncodeConsistencyToken(tenantID, result.Version)
	if result.WrittenCount > 0 {
		d.emit(&accessdomain.RelationTupleWritten{
			At: now, TenantID: tenantID, WrittenCount: result.WrittenCount, Consistency: consistency,
		})
	}
	if result.DeletedCount > 0 {
		d.emit(&accessdomain.RelationTupleDeleted{
			At: now, TenantID: tenantID, DeletedCount: result.DeletedCount, Consistency: consistency,
		})
	}
	return TupleWriteOutcome{
		WrittenCount: result.WrittenCount, DeletedCount: result.DeletedCount, Consistency: consistency,
	}, nil
}

// ListedTuples は絞り込んだタプルと、その時点の整合トークン。
type ListedTuples struct {
	Tuples      []accessdomain.RelationTuple
	Consistency string
}

// ListRelationTuples は所属テナントのタプルを絞り込んで返す。ページの切り出しは
// 呼び出し側 (ハンドラー) が TrimPage / SetPageLinks で組み立てるので、page.Limit は
// 先読みを含む値を渡す。
func ListRelationTuples(
	ctx context.Context,
	d Deps,
	tenantID string,
	filter accessinternalports.RelationTupleFilter,
	page accessinternalports.RelationTuplePage,
) (ListedTuples, error) {
	tuples, err := d.Tuples.List(ctx, tenantID, filter, page)
	if err != nil {
		return ListedTuples{}, err
	}
	version, err := d.Tuples.Version(ctx, tenantID)
	if err != nil {
		return ListedTuples{}, err
	}
	return ListedTuples{Tuples: tuples, Consistency: accessdomain.EncodeConsistencyToken(tenantID, version)}, nil
}
