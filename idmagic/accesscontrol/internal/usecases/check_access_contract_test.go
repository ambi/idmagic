package usecases_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	accessdomain "github.com/ambi/idmagic/idmagic/accesscontrol/internal/domain"
	accessinternalports "github.com/ambi/idmagic/idmagic/accesscontrol/internal/ports"
	accesscontrolusecases "github.com/ambi/idmagic/idmagic/accesscontrol/internal/usecases"
	authorizationLocal "github.com/ambi/idmagic/idmagic/shared/policy/authorization_local"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// recordingAuthorizer は評価器へ渡った要求を残し、判定は本物の規則表に任せる。
type recordingAuthorizer struct {
	requests []spec.AuthZRequest
}

func (r *recordingAuthorizer) Authorize(ctx context.Context, req spec.AuthZRequest) (spec.AuthZResponse, error) {
	r.requests = append(r.requests, req)
	return authorizationLocal.Local{}.Authorize(ctx, req)
}

func assignment(subjectType, subjectID string) accessdomain.RelationTuple {
	return accessdomain.RelationTuple{Resource: connection, Relation: "use", Subject: accessdomain.SubjectRef{Type: subjectType, ID: subjectID}}
}

func (h *harness) assign(t *testing.T, tenant string, tuples ...accessdomain.RelationTuple) string {
	t.Helper()
	outcome, err := accesscontrolusecases.WriteRelationTuples(context.Background(), h.deps, tenant, accessinternalports.TupleWrite{Writes: tuples}, now)
	if err != nil {
		t.Fatalf("WriteRelationTuples: %v", err)
	}
	return outcome.Consistency
}

func checkInput(actors ...accesscontrolusecases.Actor) accesscontrolusecases.CheckAccessInput {
	return accesscontrolusecases.CheckAccessInput{
		TenantID: tenantID, Resource: connection, Relation: "use",
		Subject:    accessdomain.SubjectRef{Type: "user", ID: "alice"},
		ActorChain: actors, GrantedScopes: []string{"docs:read"}, RequiredScopes: []string{"docs:read"},
	}
}

//spec:covers REQ-AUTHORIZATION-004: 主体、代行者、有効性、スコープのすべてを満たしたときだけ許可する。
//spec:covers EX-AUTHORIZATION-004-01: 割当、有効性、スコープをすべて立てた入力だけが許可になる。
//spec:covers EX-AUTHORIZATION-004-02: 代行する Agent が割当を持たなければ、利用者が持っていても許可しない。
//spec:covers EX-AUTHORIZATION-004-03: 代行する Agent が無効か、状態を解決できなければ許可しない。
//spec:covers EX-AUTHORIZATION-004-04: 必要とするスコープが提示トークンに含まれなければ許可しない。
func TestCheckAccessActorChainDecisionTable(t *testing.T) {
	cases := []struct {
		name      string
		agentHeld bool
		status    statusStub
		granted   []string
		permits   bool
	}{
		{name: "EX-004-01", agentHeld: true, granted: []string{"docs:read"}, permits: true},
		{name: "EX-004-02", agentHeld: false, granted: []string{"docs:read"}},
		{name: "EX-004-03 無効", agentHeld: true, status: statusStub{inactive: map[string]bool{"agent:researcher": true}}, granted: []string{"docs:read"}},
		{name: "EX-004-03 解決できない", agentHeld: true, status: statusStub{err: errors.New("directory down")}, granted: []string{"docs:read"}},
		{name: "EX-004-04", agentHeld: true, granted: []string{"profile"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newBareHarness(t)
			h.deps.Principals = tc.status
			h.assign(t, tenantID, assignment("user", "alice"))
			if tc.agentHeld {
				h.assign(t, tenantID, assignment("agent", "researcher"))
			}
			input := checkInput(accesscontrolusecases.Actor{Type: "agent", ID: "researcher"})
			input.GrantedScopes = tc.granted
			result, err := accesscontrolusecases.CheckAccess(context.Background(), h.deps, input, now)
			if err != nil {
				t.Fatalf("CheckAccess: %v", err)
			}
			if result.Permitted != tc.permits {
				t.Fatalf("permitted=%v reasons=%v, want %v", result.Permitted, result.Reasons, tc.permits)
			}
		})
	}
}

//spec:covers RFC8693-FGA-ACTOR-AND: sub の主体と act チェーン上のすべての actor が割当を持つときだけ許可する。全 8 通りのうち許可は 3 主体とも持つ 1 通りだけである。
func TestDelegatedAccessRequiresTheAssignmentOnEveryActor(t *testing.T) {
	subjects := []accessdomain.SubjectRef{{Type: "user", ID: "alice"}, {Type: "agent", ID: "first"}, {Type: "agent", ID: "second"}}
	for mask := range 8 {
		t.Run(fmt.Sprintf("holders=%03b", mask), func(t *testing.T) {
			h := newBareHarness(t)
			for i, subject := range subjects {
				if mask&(1<<i) != 0 {
					h.assign(t, tenantID, assignment(subject.Type, subject.ID))
				}
			}
			input := checkInput(accesscontrolusecases.Actor{Type: "agent", ID: "first"}, accesscontrolusecases.Actor{Type: "agent", ID: "second"})
			result, err := accesscontrolusecases.CheckAccess(context.Background(), h.deps, input, now)
			if err != nil {
				t.Fatalf("CheckAccess: %v", err)
			}
			if want := mask == 7; result.Permitted != want {
				t.Fatalf("permitted=%v, want %v (reasons %v)", result.Permitted, want, result.Reasons)
			}
		})
	}
}

//spec:covers AUTHZEN-FGA-EVALUATION: 判定は {subject, action, resource, context} の評価に載り、割当の成否は context の事実として渡る。
//spec:covers AUTHZEN-FGA-ACTOR-CHAIN: 代行チェーンは context に載り、各段の種別、識別子、有効性が分かれて表れる。
func TestCheckAccessHandsTheFactsToTheEvaluator(t *testing.T) {
	h := newBareHarness(t)
	h.deps.Principals = statusStub{inactive: map[string]bool{"agent:retired": true}}
	recorder := &recordingAuthorizer{}
	h.deps.Authorizer = recorder
	h.assign(t, tenantID, assignment("user", "alice"), assignment("agent", "researcher"), assignment("agent", "retired"))
	input := checkInput(accesscontrolusecases.Actor{Type: "agent", ID: "researcher"}, accesscontrolusecases.Actor{Type: "agent", ID: "retired"})
	if _, err := accesscontrolusecases.CheckAccess(context.Background(), h.deps, input, now); err != nil {
		t.Fatalf("CheckAccess: %v", err)
	}
	if len(recorder.requests) != 1 {
		t.Fatalf("evaluator calls=%d, want 1", len(recorder.requests))
	}
	request := recorder.requests[0]
	if request.Subject.ID != "alice" || request.Action != spec.ActionResourceAccess || request.Resource.Type != connection.Type || request.Resource.ID != connection.ID {
		t.Fatalf("evaluation lost subject, action or resource: %+v", request)
	}
	facts := request.Context.Relationship
	if facts == nil || !facts.Evaluated || !facts.SubjectPermitted || !facts.ActorChainPermitted {
		t.Fatalf("relationship facts=%+v, want evaluated facts that permit subject and chain", facts)
	}
	want := []spec.AuthZActor{{Type: "agent", ID: "researcher", Active: true}, {Type: "agent", ID: "retired", Active: false}}
	if !slices.Equal(request.Context.ActorChain, want) {
		t.Fatalf("actor chain=%+v, want %+v", request.Context.ActorChain, want)
	}
}

//spec:covers EX-AUTHORIZATION-005-01: 判定不能の入口はどれも許可にならず、答えの出る拒否は拒否した規則名を残す。
//spec:covers EX-AUTHORIZATION-005-04: 割当の保存先へ到達できない判定はエラーになり、許可しない。
//spec:covers EX-AUTHORIZATION-005-05: 関係の事実を組み立てないまま評価器へ届いた判定は、規則 relationship_facts_present で許可にならない。
//spec:covers AUTHZEN-FGA-FAIL-CLOSED: 事実の欠落、ストアの障害、評価器の不在はどれも許可へ退避しない。
func TestCheckAccessFailsClosed(t *testing.T) {
	t.Run("a denial names the rule that refused it", func(t *testing.T) {
		h := newBareHarness(t)
		h.assign(t, tenantID, assignment("user", "alice"))
		input := checkInput()
		input.Subject = accessdomain.SubjectRef{Type: "user", ID: "mallory"}
		result, err := accesscontrolusecases.CheckAccess(context.Background(), h.deps, input, now)
		if err != nil || result.Permitted || !slices.Contains(result.Reasons, "relationship_permits_subject") {
			t.Fatalf("result=%+v err=%v, want a denial by relationship_permits_subject", result, err)
		}
	})
	t.Run("a store failure is an error, not a permit", func(t *testing.T) {
		h := newBareHarness(t)
		h.assign(t, tenantID, assignment("user", "alice"))
		h.deps.Tuples = failingTuples{RelationTupleRepository: h.deps.Tuples}
		result, err := accesscontrolusecases.CheckAccess(context.Background(), h.deps, checkInput(), now)
		if !errors.Is(err, errStoreDown) || result.Permitted {
			t.Fatalf("result=%+v err=%v, want %v", result, err, errStoreDown)
		}
	})
	t.Run("a missing evaluator is an error, not a permit", func(t *testing.T) {
		h := newBareHarness(t)
		h.deps.Authorizer = nil
		if _, err := accesscontrolusecases.CheckAccess(context.Background(), h.deps, checkInput(), now); !errors.Is(err, accesscontrolusecases.ErrAuthorizerUnavailable) {
			t.Fatalf("err=%v, want %v", err, accesscontrolusecases.ErrAuthorizerUnavailable)
		}
	})
	t.Run("the rule table denies a request that carries no relationship facts", func(t *testing.T) {
		response := spec.Evaluate(spec.AuthZRequest{
			Subject:  spec.AuthZSubject{Type: "User", ID: "alice", Properties: spec.AuthZSubjectProps{TenantID: tenantID}},
			Action:   spec.ActionResourceAccess,
			Resource: spec.AuthZResource{Type: connection.Type, ID: connection.ID, Properties: spec.AuthZResourceProps{TenantID: tenantID}},
		})
		if response.Permit || !slices.Contains(response.Reasons, "relationship_facts_present") {
			t.Fatalf("response=%+v, want a denial by relationship_facts_present", response)
		}
	})
}

//spec:covers REQ-AUTHORIZATION-006: 判定は呼び出し元のテナントの割当だけを読む。
//spec:covers EX-AUTHORIZATION-006-01: 別テナントに同じ接続先、関係、主体の割当があっても、自テナントの判定は不許可になる。
//spec:covers EX-AUTHORIZATION-006-02: 同じ識別子を渡しても、対象のテナントは呼び出し元で解決したものから変わらない。
func TestCheckAccessReadsOnlyTheCallersTenant(t *testing.T) {
	h := newBareHarness(t)
	h.assign(t, rows.ID("tenant-b"), assignment("user", "alice"))
	result, err := accesscontrolusecases.CheckAccess(context.Background(), h.deps, checkInput(), now)
	if err != nil || result.Permitted {
		t.Fatalf("result=%+v err=%v, want a denial in tenant-a", result, err)
	}
	other := checkInput()
	other.TenantID = rows.ID("tenant-b")
	if result, err := accesscontrolusecases.CheckAccess(context.Background(), h.deps, other, now); err != nil || !result.Permitted {
		t.Fatalf("result=%+v err=%v, want the assignment to permit in its own tenant", result, err)
	}
}

//spec:covers REQ-AUTHORIZATION-009: 判定の監査は識別子を写さない要約だけを残す。
//spec:covers EX-AUTHORIZATION-009-01: 監査イベントは型、関係、許否、定義のバージョン、経路、拒否理由、段数を持ち、識別子は直列化した本文のどこにも現れない。
func TestCheckAccessAuditKeepsNoIdentifiers(t *testing.T) {
	h := newBareHarness(t)
	h.assign(t, tenantID, assignment("user", "alice"))
	input := checkInput(accesscontrolusecases.Actor{Type: "agent", ID: "researcher"})
	if _, err := accesscontrolusecases.CheckAccess(context.Background(), h.deps, input, now); err != nil {
		t.Fatalf("CheckAccess: %v", err)
	}
	var evaluated *accessdomain.FgaCheckEvaluated
	for _, event := range h.events {
		if typed, ok := event.(*accessdomain.FgaCheckEvaluated); ok {
			evaluated = typed
		}
	}
	if evaluated == nil {
		t.Fatal("CheckAccess must emit FgaCheckEvaluated")
	}
	if evaluated.ResourceType != connection.Type || evaluated.Relation != "use" || evaluated.Permitted ||
		evaluated.ActorChainDepth != 1 || evaluated.ModelVersion == 0 || len(evaluated.Reasons) == 0 || len(evaluated.ResourceIDDigest) != 16 {
		t.Fatalf("unexpected audit summary: %+v", evaluated)
	}
	encoded, err := json.Marshal(evaluated)
	if err != nil {
		t.Fatal(err)
	}
	for _, identifier := range []string{"alice", "researcher", connection.ID} {
		if strings.Contains(string(encoded), identifier) {
			t.Fatalf("the audit event copies %q: %s", identifier, encoded)
		}
	}
	if accesscontrolusecases.ResourceIDDigest(rows.ID("tenant-b"), connection) == evaluated.ResourceIDDigest {
		t.Fatal("the digest must not correlate across tenants")
	}
}

//spec:covers REQ-AUTHORIZATION-002: 差分は一度に適用され、不正な組を含む差分は 1 件も適用しない。
//spec:covers EX-AUTHORIZATION-002-01: 追加と削除を含む差分が一度に適用され、既にある組の再追加は冪等で、整合トークンが返る。
func TestWriteRelationTuplesAppliesTheDiffAtOnce(t *testing.T) {
	h := newBareHarness(t)
	first := h.assign(t, tenantID, assignment("user", "alice"), assignment("agent", "researcher"))
	outcome, err := accesscontrolusecases.WriteRelationTuples(context.Background(), h.deps, tenantID, accessinternalports.TupleWrite{
		Writes:  []accessdomain.RelationTuple{assignment("user", "alice"), assignment("user", "bob")},
		Deletes: []accessdomain.RelationTuple{assignment("agent", "researcher")},
	}, now)
	if err != nil {
		t.Fatalf("WriteRelationTuples: %v", err)
	}
	if outcome.WrittenCount != 1 || outcome.DeletedCount != 1 || outcome.Consistency == "" || outcome.Consistency == first {
		t.Fatalf("outcome=%+v, want one new write, one delete and an advanced token", outcome)
	}
	listed, err := accesscontrolusecases.ListRelationTuples(context.Background(), h.deps, tenantID, accessinternalports.RelationTupleFilter{}, accessinternalports.RelationTuplePage{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	var subjects []string
	for _, tuple := range listed.Tuples {
		subjects = append(subjects, tuple.Subject.Type+":"+tuple.Subject.ID)
	}
	slices.Sort(subjects)
	if !slices.Equal(subjects, []string{"user:alice", "user:bob"}) {
		t.Fatalf("assignments=%v, want alice and bob", subjects)
	}
}

//spec:covers REQ-AUTHORIZATION-002: 組み込みの型でない組、定義にない関係、追加と削除に重なる組は差分ごと拒否する。
//spec:covers EX-AUTHORIZATION-002-02: 組み込みの型でない型か定義にない関係を含む差分は、適合した組も含めて 1 件も適用しない。
//spec:covers EX-AUTHORIZATION-002-05: 空の一覧のスコープを含む差分は、「すべて」とみなさずに拒否する。
//spec:covers EX-AUTHORIZATION-002-04: 同じ組が追加と削除の双方に現れる差分は拒否し、保管庫へ効かない。
func TestWriteRelationTuplesRejectsTheWholeDiff(t *testing.T) {
	foreign := accessdomain.RelationTuple{Resource: accessdomain.ObjectRef{Type: "document", ID: "d1"}, Relation: "viewer", Subject: accessdomain.SubjectRef{Type: "user", ID: "alice"}}
	withScopes := func(id string, scopes ...string) accessdomain.RelationTuple {
		tuple := assignment("user", id)
		tuple.Scopes = scopes
		return tuple
	}
	unknownRelation := assignment("user", "carol")
	unknownRelation.Relation = "invoke"
	for name, write := range map[string]accessinternalports.TupleWrite{
		"組み込みでない型":   {Writes: []accessdomain.RelationTuple{assignment("user", "bob"), foreign}},
		"定義にない関係":    {Writes: []accessdomain.RelationTuple{assignment("user", "bob"), unknownRelation}},
		"空のスコープ":     {Writes: []accessdomain.RelationTuple{assignment("user", "bob"), withScopes("carol", []string{}...)}},
		"重複したスコープ":   {Writes: []accessdomain.RelationTuple{withScopes("carol", "docs.read", "docs.read")}},
		"不正な文字のスコープ": {Writes: []accessdomain.RelationTuple{withScopes("carol", "docs read")}},
		"多すぎるスコープ":   {Writes: []accessdomain.RelationTuple{withScopes("carol", manyScopes(101)...)}},
		"二度の追加":      {Writes: []accessdomain.RelationTuple{assignment("user", "bob"), withScopes("bob", "docs.read")}},
		"追加と削除の重なり":  {Writes: []accessdomain.RelationTuple{assignment("user", "bob")}, Deletes: []accessdomain.RelationTuple{assignment("user", "bob")}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newBareHarness(t)
			if _, err := accesscontrolusecases.WriteRelationTuples(context.Background(), h.deps, tenantID, write, now); !errors.Is(err, accessdomain.ErrTupleInvalid) {
				t.Fatalf("err=%v, want %v", err, accessdomain.ErrTupleInvalid)
			}
			listed, err := accesscontrolusecases.ListRelationTuples(context.Background(), h.deps, tenantID, accessinternalports.RelationTupleFilter{}, accessinternalports.RelationTuplePage{Limit: 10})
			if err != nil || len(listed.Tuples) != 0 {
				t.Fatalf("tuples=%v err=%v, want nothing applied", listed.Tuples, err)
			}
		})
	}
}

func manyScopes(count int) []string {
	scopes := make([]string, count)
	for i := range scopes {
		scopes[i] = fmt.Sprintf("scope.%d", i)
	}
	return scopes
}
