package domain

import "time"

// RelationTupleWritten は関係タプルを書き込んだことを表す。個々のタプルは監査へ
// 複製せず、件数と整合トークンだけを残す。
type RelationTupleWritten struct {
	At           time.Time `json:"-"`
	TenantID     string    `json:"tenantId"`
	WrittenCount int       `json:"writtenCount"`
	Consistency  string    `json:"consistency"`
}

func (e *RelationTupleWritten) EventType() string     { return "RelationTupleWritten" }
func (e *RelationTupleWritten) OccurredAt() time.Time { return e.At }

// RelationTupleDeleted は関係タプルを削除したことを表す。オブジェクト単位の
// 削除の波及もこのイベントで表す。
type RelationTupleDeleted struct {
	At           time.Time `json:"-"`
	TenantID     string    `json:"tenantId"`
	DeletedCount int       `json:"deletedCount"`
	Consistency  string    `json:"consistency"`
}

func (e *RelationTupleDeleted) EventType() string     { return "RelationTupleDeleted" }
func (e *RelationTupleDeleted) OccurredAt() time.Time { return e.At }

// FgaCheckEvaluated は CheckAccess が判定を下したことを表す。リソース識別子は
// ダイジェストにし、主体識別子とタプルの内容は残さない。
type FgaCheckEvaluated struct {
	At               time.Time `json:"-"`
	TenantID         string    `json:"tenantId"`
	ResourceType     string    `json:"resourceType"`
	ResourceIDDigest string    `json:"resourceIdDigest"`
	Relation         string    `json:"relation"`
	Permitted        bool      `json:"permitted"`
	ModelVersion     int       `json:"modelVersion"`
	RelationPath     []string  `json:"relationPath,omitempty"`
	Reasons          []string  `json:"reasons,omitempty"`
	ActorChainDepth  int       `json:"actorChainDepth"`
}

func (e *FgaCheckEvaluated) EventType() string     { return "FgaCheckEvaluated" }
func (e *FgaCheckEvaluated) OccurredAt() time.Time { return e.At }
