package domain_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	accessdomain "github.com/ambi/idmagic/idmagic/accesscontrol/internal/domain"
)

// 評価器の正しい答えを独立に計算するには、深さの数え方と循環の扱いを写した第二の評価器が要る。
// 代わりに、入力を決まった形で変えたときに判定がどう変わるべきかという関係を確かめる。
// 関係は、誤った拒否を捕まえるものと誤った許可を捕まえるものを対にする。片方だけでは、
// 常に許可する実装か常に拒否する実装が通ってしまう。
//
// 失敗した事例は seed の名前の部分テストになり、次の形で再現できる。
//
//	mise run test-go-one -- ./idmagic/accesscontrol/internal/domain 'TestCheckRelations/<関係>/seed=<seed>'

const relationSeeds = 300

// relationModel は、関係の検査のために、direct、computed_userset、tuple_to_userset、
// subject set、ワイルドカードと、フォルダーの親子の循環を作れる参照モデルである。
func relationModel() *accessdomain.AuthorizationModel {
	direct := func(forms ...string) accessdomain.RelationRewrite {
		return accessdomain.RelationRewrite{Kind: accessdomain.RewriteDirect, DirectSubjectTypes: forms}
	}
	return &accessdomain.AuthorizationModel{
		ID: "model-relations", TenantID: "tenant-a", Version: 1,
		ResourceTypes: []accessdomain.ResourceTypeDefinition{
			{Name: "user"},
			{Name: "group", Relations: []accessdomain.RelationDefinition{
				{Name: "member", Rewrites: []accessdomain.RelationRewrite{direct("user", "user:*", "group#member")}},
			}},
			{Name: "folder", Relations: []accessdomain.RelationDefinition{
				{Name: "parent", Rewrites: []accessdomain.RelationRewrite{direct("folder")}},
				{Name: "viewer", Rewrites: []accessdomain.RelationRewrite{
					direct("user", "group#member"),
					{Kind: accessdomain.RewriteTupleToUserset, TuplesetRelation: "parent", ComputedRelation: "viewer"},
				}},
			}},
			{Name: "document", Relations: []accessdomain.RelationDefinition{
				{Name: "parent", Rewrites: []accessdomain.RelationRewrite{direct("folder")}},
				{Name: "editor", Rewrites: []accessdomain.RelationRewrite{direct("user")}},
				{Name: "viewer", Rewrites: []accessdomain.RelationRewrite{
					direct("user", "user:*", "group#member"),
					{Kind: accessdomain.RewriteComputedUserset, ComputedRelation: "editor"},
					{Kind: accessdomain.RewriteTupleToUserset, TuplesetRelation: "parent", ComputedRelation: "viewer"},
				}},
			}},
		},
	}
}

// relationSlot は、タプルを書ける (型, 関係) と、そこへ書く主体の形の候補である。
// 候補には、モデルが宣言しない形を一つずつ混ぜ、評価器がそれを数えないことも通す。
type relationSlot struct {
	resourceType string
	relation     string
	forms        []string
}

var relationSlots = []relationSlot{
	{"group", "member", []string{"user", "user:*", "group#member", "folder"}},
	{"folder", "parent", []string{"folder", "group#member"}},
	{"folder", "viewer", []string{"user", "group#member", "user:*"}},
	{"document", "parent", []string{"folder", "user"}},
	{"document", "editor", []string{"user", "user:*"}},
	{"document", "viewer", []string{"user", "user:*", "group#member"}},
}

// declaredDirectForms は、relationModel の各関係の direct 規則が受け付ける主体の形である。
// 深さ 1 の判定を予測するためだけに使う。
var declaredDirectForms = map[string][]string{
	"group#member":    {"user", "user:*", "group#member"},
	"folder#parent":   {"folder"},
	"folder#viewer":   {"user", "group#member"},
	"document#parent": {"folder"},
	"document#editor": {"user"},
	"document#viewer": {"user", "user:*", "group#member"},
}

// オブジェクトの識別子は少数に抑え、タプルどうしがつながる確率を上げる。
var relationIDs = map[string][]string{
	"user":     {"u0", "u1", "u2"},
	"group":    {"g0", "g1", "g2"},
	"folder":   {"f0", "f1", "f2"},
	"document": {"d0", "d1"},
}

type relationQuery struct {
	resource accessdomain.ObjectRef
	relation string
	subject  accessdomain.SubjectRef
}

func (q relationQuery) String() string {
	return q.resource.String() + "#" + q.relation + " for " + q.subject.String()
}

type relationGen struct{ r *rand.Rand }

func newRelationGen(seed uint64) *relationGen {
	return &relationGen{r: rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))}
}

func (g *relationGen) id(typ string) string {
	ids := relationIDs[typ]
	return ids[g.r.IntN(len(ids))]
}

func (g *relationGen) subject(form string) accessdomain.SubjectRef {
	switch {
	case strings.HasSuffix(form, ":*"):
		return accessdomain.SubjectRef{Type: strings.TrimSuffix(form, ":*"), ID: accessdomain.Wildcard}
	case strings.Contains(form, "#"):
		typ, rel, _ := strings.Cut(form, "#")
		return accessdomain.SubjectRef{Type: typ, ID: g.id(typ), Relation: rel}
	default:
		return accessdomain.SubjectRef{Type: form, ID: g.id(form)}
	}
}

func (g *relationGen) tuple() accessdomain.RelationTuple {
	slot := relationSlots[g.r.IntN(len(relationSlots))]
	return accessdomain.RelationTuple{
		Resource: accessdomain.ObjectRef{Type: slot.resourceType, ID: g.id(slot.resourceType)},
		Relation: slot.relation,
		Subject:  g.subject(slot.forms[g.r.IntN(len(slot.forms))]),
	}
}

func (g *relationGen) tuples() []accessdomain.RelationTuple {
	out := make([]accessdomain.RelationTuple, 0, 12)
	for range 2 + g.r.IntN(11) {
		out = append(out, g.tuple())
	}
	return out
}

// queries は、利用者を主体とする判定を、すべての利用者とすべての (オブジェクト, 関係) について返す。
// 生成したタプル集合のどこかに許可が現れるよう、問い合わせ側は網羅する。
func relationQueries() []relationQuery {
	var out []relationQuery
	for _, slot := range relationSlots {
		for _, id := range relationIDs[slot.resourceType] {
			for _, u := range relationIDs["user"] {
				out = append(out, relationQuery{
					resource: accessdomain.ObjectRef{Type: slot.resourceType, ID: id},
					relation: slot.relation,
					subject:  user(u),
				})
			}
		}
	}
	return out
}

// tupleListReader は生成したタプル列を書かれた順に返す TupleReader である。
type tupleListReader []accessdomain.RelationTuple

func (r tupleListReader) ListSubjects(_ context.Context, _ string, resource accessdomain.ObjectRef, relation string) ([]accessdomain.SubjectRef, error) {
	var out []accessdomain.SubjectRef
	for _, t := range r {
		if t.Resource == resource && t.Relation == relation {
			out = append(out, t.Subject)
		}
	}
	return out, nil
}

func checkWith(t *testing.T, tuples []accessdomain.RelationTuple, q relationQuery, maxDepth int) bool {
	t.Helper()
	decision, err := relationModel().Check(context.Background(), tupleListReader(tuples), "tenant-a",
		q.resource, q.relation, q.subject, accessdomain.CheckOptions{MaxDepth: maxDepth})
	if err != nil {
		t.Fatalf("Check(%s) returned error: %v", q, err)
	}
	return decision.Permitted
}

// markedTuple は、追加の関係で、差し込んだタプルを元の列のタプルと区別する。
type markedTuple struct {
	tuple accessdomain.RelationTuple
	added bool
}

// unmarked は、withAdded が偽なら差し込んだタプルを除いて、タプルの列を返す。
func unmarked(ms []markedTuple, withAdded bool) []accessdomain.RelationTuple {
	out := make([]accessdomain.RelationTuple, 0, len(ms))
	for _, m := range ms {
		if withAdded || !m.added {
			out = append(out, m.tuple)
		}
	}
	return out
}

// minimize は、fails が真のまま保たれる限り要素を一つずつ除き、失敗を再現する最小の列を返す。
func minimize[T any](items []T, fails func([]T) bool) []T {
	current := slices.Clone(items)
	for i := 0; i < len(current); {
		candidate := slices.Delete(slices.Clone(current), i, i+1)
		if fails(candidate) {
			current = candidate
			continue
		}
		i++
	}
	return current
}

func formatTuples(tuples []accessdomain.RelationTuple) string {
	lines := make([]string, len(tuples))
	for i, t := range tuples {
		lines[i] = "  " + t.String()
	}
	return strings.Join(lines, "\n")
}

// namesSubject は、タプルが主体そのものか主体の型のワイルドカードを直接名指すかを返す。
// 利用者への許可は、どの経路でも最後にこの形のタプルへ届く。
func namesSubject(t accessdomain.RelationTuple, subject accessdomain.SubjectRef) bool {
	s := t.Subject
	return s.Relation == "" && s.Type == subject.Type && (s.ID == subject.ID || s.ID == accessdomain.Wildcard)
}

// directlyPermitted は、深さ 1 の判定、つまり問い合わせた (オブジェクト, 関係) に、宣言した形で
// 主体かそのワイルドカードを名指すタプルがあるかを、評価器を使わずに予測する。
func directlyPermitted(tuples []accessdomain.RelationTuple, q relationQuery) bool {
	forms := declaredDirectForms[q.resource.Type+"#"+q.relation]
	for _, t := range tuples {
		if t.Resource != q.resource || t.Relation != q.relation || !namesSubject(t, q.subject) {
			continue
		}
		form := t.Subject.Type
		if t.Subject.ID == accessdomain.Wildcard {
			form += ":*"
		}
		if slices.Contains(forms, form) {
			return true
		}
	}
	return false
}

//spec:covers REQ-AUTHORIZATION-016: 組み込みの定義を評価する探索は、経路を増やしても許可を消さず、主体に届くタプルがなければどの経路でも許可しない。
//spec:covers REQ-AUTHORIZATION-005: 深さの上限を超える経路だけを許可せず、上限を増やしても許可は消えない。
func TestCheckRelations(t *testing.T) {
	queries := relationQueries()

	// タプルの追加は経路を増やすだけなので、許可を拒否に変えない。誤った拒否を捕まえる。
	t.Run("adding a tuple keeps every permit", func(t *testing.T) {
		var seen outcomes
		for seed := range uint64(relationSeeds) {
			g := newRelationGen(seed)
			base, extra := g.tuples(), g.tuple()
			// 読み出しの順序に依存する誤りも捕まえるよう、末尾ではなく無作為な位置へ差し込む。
			// 追加したタプルに印を付けて列に含め、最小化で前のタプルを除いても相対位置を保つ。
			after := make([]markedTuple, 0, len(base)+1)
			for _, tp := range base {
				after = append(after, markedTuple{tuple: tp})
			}
			after = slices.Insert(after, g.r.IntN(len(base)+1), markedTuple{tuple: extra, added: true})
			t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
				for _, q := range queries {
					fails := func(ms []markedTuple) bool {
						return checkWith(t, unmarked(ms, false), q, 0) && !checkWith(t, unmarked(ms, true), q, 0)
					}
					seen.observe(checkWith(t, base, q, 0))
					if fails(after) {
						t.Fatalf("adding %s turned the permit for %s into a denial; minimal tuples after the addition:\n%s",
							extra, q, formatTuples(unmarked(minimize(after, fails), true)))
					}
				}
			})
		}
		seen.requireBoth(t, relationSeeds*len(queries))
	})

	// 主体とそのワイルドカードを名指すタプルを除くと、どの経路も主体へ届かない。誤った許可を捕まえる。
	t.Run("removing the tuples that name the subject denies", func(t *testing.T) {
		var seen outcomes
		for seed := range uint64(relationSeeds) {
			tuples := newRelationGen(seed).tuples()
			t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
				for _, q := range queries {
					seen.observe(checkWith(t, tuples, q, 0))
					fails := func(ts []accessdomain.RelationTuple) bool {
						rest := slices.DeleteFunc(slices.Clone(ts), func(tp accessdomain.RelationTuple) bool { return namesSubject(tp, q.subject) })
						return checkWith(t, rest, q, 0)
					}
					if fails(tuples) {
						t.Fatalf("%s is permitted without any tuple that names the subject; minimal tuples:\n%s",
							q, formatTuples(minimize(tuples, fails)))
					}
				}
			})
		}
		seen.requireBoth(t, relationSeeds*len(queries))
	})

	// 深さの上限を増やしても許可は消えない。上限 1 では、問い合わせた関係に主体を直接名指す
	// タプルがあるときだけ許可する。前者が誤った拒否を、後者が両方向の誤りを捕まえる。
	t.Run("raising the depth limit keeps every permit", func(t *testing.T) {
		var seen outcomes
		for seed := range uint64(relationSeeds) {
			tuples := newRelationGen(seed).tuples()
			t.Run(fmt.Sprintf("seed=%d", seed), func(t *testing.T) {
				for _, q := range queries {
					got, want := checkWith(t, tuples, q, 1), directlyPermitted(tuples, q)
					seen.observe(want)
					if got != want {
						fails := func(ts []accessdomain.RelationTuple) bool { return checkWith(t, ts, q, 1) != directlyPermitted(ts, q) }
						t.Fatalf("depth 1 permit for %s = %v, want %v; minimal tuples:\n%s",
							q, got, want, formatTuples(minimize(tuples, fails)))
					}
					for depth := 1; depth < accessdomain.DefaultMaxDepth; depth++ {
						fails := func(ts []accessdomain.RelationTuple) bool {
							return checkWith(t, ts, q, depth) && !checkWith(t, ts, q, depth+1)
						}
						if fails(tuples) {
							t.Fatalf("raising the depth limit from %d denied %s; minimal tuples:\n%s",
								depth, q, formatTuples(minimize(tuples, fails)))
						}
					}
				}
			})
		}
		seen.requireBoth(t, relationSeeds*len(queries))
	})
}

// outcomes は、関係の前提になる判定のうち許可だった件数を数える。
type outcomes struct{ checks, permits int }

func (o *outcomes) observe(permitted bool) {
	o.checks++
	if permitted {
		o.permits++
	}
}

// requireBoth は、生成した事例に許可と拒否の両方が十分に現れたことを確かめる。
// 許可がほとんど現れなければ、許可を前提とする関係は何も確かめていない。
// 一つの seed だけを再現するときのように、すべての事例を走らせていなければ確かめない。
func (o outcomes) requireBoth(t *testing.T, total int) {
	t.Helper()
	if o.checks < total {
		return
	}
	if o.permits < total/50 || o.permits > total-total/50 {
		t.Fatalf("generated %d permits out of %d checks; the generator no longer exercises both outcomes", o.permits, total)
	}
}
