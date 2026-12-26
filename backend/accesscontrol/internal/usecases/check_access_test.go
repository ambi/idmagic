package usecases_test

import (
	"context"
	"errors"
	"time"

	"github.com/ambi/idmagic/backend/accesscontrol/internal/db_memory"
	accessdomain "github.com/ambi/idmagic/backend/accesscontrol/internal/domain"
	accessinternalports "github.com/ambi/idmagic/backend/accesscontrol/internal/ports"
	accesscontrolusecases "github.com/ambi/idmagic/backend/accesscontrol/internal/usecases"
	authorizationLocal "github.com/ambi/idmagic/backend/shared/policy/authorization_local"
	"github.com/ambi/idmagic/backend/shared/spec"
)

const tenantID = "tenant-a"

var now = time.Date(2026, 8, 15, 9, 0, 0, 0, time.UTC)

// statusStub は代行チェーン上のプリンシパルの有効性を固定で返す。
type statusStub struct {
	inactive map[string]bool
	err      error
}

func (s statusStub) IsPrincipalActive(_ context.Context, _, principalType, principalID string) (bool, error) {
	if s.err != nil {
		return false, s.err
	}
	return !s.inactive[principalType+":"+principalID], nil
}

// failingTuples は ListSubjects だけを失敗させ、ストア障害を模す。
type failingTuples struct {
	accessinternalports.RelationTupleRepository
}

var errStoreDown = errors.New("tuple store is down")

func (f failingTuples) ListSubjects(context.Context, string, accessdomain.ObjectRef, string, string) ([]accessdomain.SubjectRef, error) {
	return nil, errStoreDown
}

type harness struct {
	deps   accesscontrolusecases.Deps
	events []spec.DomainEvent
}

// newBareHarness は参照モデルを published していない組み立てを返す。モデルの未登録が
// 観測点になる具体例は、newHarness が先にバージョンを作ってしまうと作れない。
func newBareHarness() *harness {
	store := db_memory.NewStore()
	h := &harness{}
	h.deps = accesscontrolusecases.Deps{
		Tuples:     db_memory.NewRelationTupleRepository(store),
		Principals: statusStub{},
		Authorizer: authorizationLocal.Local{},
		Emit:       func(e spec.DomainEvent) { h.events = append(h.events, e) },
	}
	return h
}
