// Package ports は Authorization モジュールの永続化と外部解決の抽象を宣言する。
package ports

import (
	"context"

	accessdomain "github.com/ambi/idmagic/idmagic/accesscontrol/internal/domain"
)

// RelationTupleFilter は一覧の絞り込み。空のフィールドは絞り込まない。
type RelationTupleFilter struct {
	ResourceType string
	ResourceID   string
	Relation     string
	SubjectType  string
	SubjectID    string
}

// RelationTuplePage は関係タプル一覧 (RelationTuple.Compare の順) のキーセットの窓。
type RelationTuplePage struct {
	// Boundary は基準点のタプル。nil なら順方向では先頭から読む。Backward が立つときは
	// 基準点より前 (並びで小さい側) のページを読む。常に Compare の昇順で返る。
	Boundary *accessdomain.RelationTuple
	Backward bool
	// Limit は先読みを含む最大行数 (呼び出し側が表示件数 + 1 を渡す)。
	Limit int
}

// TupleWrite は 1 トランザクションで適用する差分。
type TupleWrite struct {
	Writes  []accessdomain.RelationTuple
	Deletes []accessdomain.RelationTuple
}

// TupleWriteResult は適用件数と、適用後のテナントの書き込みバージョン。
type TupleWriteResult struct {
	WrittenCount int
	DeletedCount int
	Version      int64
}

// RelationTupleRepository はテナント境界を持つ関係タプルのストア。
// 実装は memory と PostgreSQL の 2 つで、同じ契約テストを共有する。
type RelationTupleRepository interface {
	// ListSubjects は (resource, relation) に直接書かれ、scope を許す割当の主体を返す。空の scope は
	// 「すべて」の割当だけに当たる。
	ListSubjects(ctx context.Context, tenantID string, resource accessdomain.ObjectRef, relation, scope string) ([]accessdomain.SubjectRef, error)
	// List は絞り込んだタプルをキーセットの窓で返す。
	List(ctx context.Context, tenantID string, filter RelationTupleFilter, page RelationTuplePage) ([]accessdomain.RelationTuple, error)
	// Write は差分を 1 トランザクションで適用し、書き込みバージョンを進める。既にある組の Scopes は置き換え、
	// 変わった組だけを WrittenCount に数える。
	Write(ctx context.Context, tenantID string, write TupleWrite) (TupleWriteResult, error)
	// Version はテナントの現在の書き込みバージョンを返す。書き込みのないテナントは 0。
	Version(ctx context.Context, tenantID string) (int64, error)
}

// PrincipalStatusResolver は代行チェーン上のプリンシパルが有効かどうかを解決する。
// Agent の状態は IdManagement が正であり、Authorization はポート越しに問い合わせる
// だけで判断の実体を持たない。解決できない場合は有効とみなさない。
type PrincipalStatusResolver interface {
	IsPrincipalActive(ctx context.Context, tenantID, principalType, principalID string) (bool, error)
}

// PrincipalGroupResolver は主体が現在所属する Group の ID を解決する。所属は IdManagement が
// 正であり、組み込みの操作割当の group#member はこの答えだけで判定する。Group に所属しない
// 主体型には空を返す。
type PrincipalGroupResolver interface {
	GroupIDs(ctx context.Context, tenantID, principalType, principalID string) ([]string, error)
}
