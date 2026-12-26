package domain

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/ambi/idmagic/backend/shared/spec"
)

// Wildcard は「その型の主体すべて」を表す主体識別子。direct 規則が
// `<type>:*` を宣言している場合にだけ受け付ける。
const Wildcard = "*"

// 型名・関係名は小文字の識別子に限る。永続化の CHECK 制約と同じ書式であり、
// 表示名や自由記述をここへ入れさせない。
var nameRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// scopeRe は RFC 6749 の scope-token である。
var scopeRe = regexp.MustCompile(`^[\x21\x23-\x5B\x5D-\x7E]+$`)

// ObjectRef は `type:id` 形式のオブジェクト参照。
type ObjectRef struct {
	Type string
	ID   string
}

func (o ObjectRef) String() string { return o.Type + ":" + o.ID }

// SubjectRef は関係タプルの主体。Relation が空でなければ subject set
// (`group:eng#member`) を、ID が Wildcard ならワイルドカードを表す。
type SubjectRef struct {
	Type     string
	ID       string
	Relation string
}

func (s SubjectRef) String() string {
	if s.Relation == "" {
		return s.Type + ":" + s.ID
	}
	return s.Type + ":" + s.ID + "#" + s.Relation
}

// Object は subject set / ワイルドカードでない主体を、たどる先のオブジェクトとして返す。
func (s SubjectRef) Object() ObjectRef { return ObjectRef{Type: s.Type, ID: s.ID} }

// form は direct_subject_types の宣言と突き合わせるための形の表現を返す。
// `user` (個別)、`group#member` (subject set)、`user:*` (ワイルドカード) の 3 形。
func (s SubjectRef) form() string {
	switch {
	case s.Relation != "":
		return s.Type + "#" + s.Relation
	case s.ID == Wildcard:
		return s.Type + ":" + Wildcard
	default:
		return s.Type
	}
}

// maxTupleScopes は一つの割当が持てるスコープの数である。
const maxTupleScopes = 100

// RelationTuple は (resource, relation, subject) の関係事実。テナント内で
// この組が一意であり、同じ組の再書き込みは Scopes を置き換える。
type RelationTuple struct {
	Resource ObjectRef
	Relation string
	Subject  SubjectRef
	// Scopes は割当が許すスコープである。nil は「すべて」を表し、空の一覧は書けない。
	Scopes []string
}

// Allows は割当が scope を許すかを返す。空の scope は「すべて」の割当だけが許す (REQ-AUTHORIZATION-016)。
func (t RelationTuple) Allows(scope string) bool {
	return t.Scopes == nil || (scope != "" && slices.Contains(t.Scopes, scope))
}

func (t RelationTuple) String() string {
	return t.Resource.String() + "#" + t.Relation + "@" + t.Subject.String()
}

// Key は writes と deletes の重複検出、およびメモリアダプターの一意キーに使う。
func (t RelationTuple) Key() string { return t.String() }

// Compare はテナントの一覧が使う並び — 主キーと同じ (resource_type, resource_id,
// relation, subject_type, subject_id, subject_relation) の構成要素順 — を返す。
// String / Key の整形済み文字列の順とは一致しないので、ページの切り出しと並べ替えは
// 常にこの比較を使う。
func (t RelationTuple) Compare(other RelationTuple) int {
	if c := strings.Compare(t.Resource.Type, other.Resource.Type); c != 0 {
		return c
	}
	if c := strings.Compare(t.Resource.ID, other.Resource.ID); c != 0 {
		return c
	}
	if c := strings.Compare(t.Relation, other.Relation); c != 0 {
		return c
	}
	if c := strings.Compare(t.Subject.Type, other.Subject.Type); c != 0 {
		return c
	}
	if c := strings.Compare(t.Subject.ID, other.Subject.ID); c != 0 {
		return c
	}
	return strings.Compare(t.Subject.Relation, other.Subject.Relation)
}

// Validate は書式だけを検査する。モデルへの適合は AuthorizationModel.ValidateTuple が見る。
func (t RelationTuple) Validate() error {
	if !nameRe.MatchString(t.Resource.Type) {
		return fmt.Errorf("%w: resource type %q", ErrTupleInvalid, t.Resource.Type)
	}
	if !nameRe.MatchString(t.Relation) {
		return fmt.Errorf("%w: relation %q", ErrTupleInvalid, t.Relation)
	}
	if !nameRe.MatchString(t.Subject.Type) {
		return fmt.Errorf("%w: subject type %q", ErrTupleInvalid, t.Subject.Type)
	}
	if t.Subject.Relation != "" && !nameRe.MatchString(t.Subject.Relation) {
		return fmt.Errorf("%w: subject relation %q", ErrTupleInvalid, t.Subject.Relation)
	}
	if err := validateIdentifier("resource id", t.Resource.ID); err != nil {
		return err
	}
	if err := validateIdentifier("subject id", t.Subject.ID); err != nil {
		return err
	}
	if t.Subject.ID == Wildcard && t.Subject.Relation != "" {
		return fmt.Errorf("%w: wildcard subject must not carry a relation", ErrTupleInvalid)
	}
	if t.Resource.ID == Wildcard {
		return fmt.Errorf("%w: resource id must not be a wildcard", ErrTupleInvalid)
	}
	return validateScopes(t.Scopes)
}

// validateScopes は nil を「すべて」として通し、空の一覧を拒否する。空を「すべて」と読むと、最後のスコープを
// 外した操作が権限を広げるためである。
func validateScopes(scopes []string) error {
	if scopes == nil {
		return nil
	}
	if len(scopes) == 0 || len(scopes) > maxTupleScopes {
		return fmt.Errorf("%w: scopes must have 1 to %d entries when present", ErrTupleInvalid, maxTupleScopes)
	}
	seen := make(map[string]struct{}, len(scopes))
	for _, scope := range scopes {
		if !scopeRe.MatchString(scope) || len(scope) > spec.LengthExternalID {
			return fmt.Errorf("%w: scope %q", ErrTupleInvalid, scope)
		}
		if _, duplicate := seen[scope]; duplicate {
			return fmt.Errorf("%w: scope %q is repeated", ErrTupleInvalid, scope)
		}
		seen[scope] = struct{}{}
	}
	return nil
}

// 識別子は idmagic が採番せず呼び出し側の資源空間から来るため書式を強制できない。
// 空・過長・区切り文字の混入だけを拒否し、解析可能性を保つ。
func validateIdentifier(label, value string) error {
	if value == "" {
		return fmt.Errorf("%w: %s must not be empty", ErrTupleInvalid, label)
	}
	if utf8.RuneCountInString(value) > spec.LengthExternalID {
		return fmt.Errorf("%w: %s exceeds %d characters", ErrTupleInvalid, label, spec.LengthExternalID)
	}
	if strings.ContainsAny(value, ":#") {
		return fmt.Errorf("%w: %s must not contain ':' or '#'", ErrTupleInvalid, label)
	}
	return nil
}
