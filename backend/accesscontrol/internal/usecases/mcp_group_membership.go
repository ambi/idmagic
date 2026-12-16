package usecases

import (
	"context"
	"errors"
	"fmt"
	"slices"

	accessdomain "github.com/ambi/idmagic/backend/accesscontrol/internal/domain"
	accessinternalports "github.com/ambi/idmagic/backend/accesscontrol/internal/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// ErrGroupMembershipUnavailable は Group の所属を解決できず、判定を評価不能にしたことを表す。
var ErrGroupMembershipUnavailable = errors.New("group membership is unavailable")

// readerFor は判定が関係を読む先を返す。組み込みの操作割当では、group#member を関係タプルではなく
// 判定する主体の現在の所属で答える。管理者が汎用の書き込みで作る成員のタプルを、IdManagement の
// 所属の代わりにしないためである。
func (d Deps) readerFor(model *accessdomain.AuthorizationModel, subject accessdomain.SubjectRef) accessdomain.TupleReader {
	if model.ID != spec.ResourceTypeMcpOperation {
		return d.Tuples
	}
	return &membershipReader{tuples: d.Tuples, groups: d.Groups, subject: subject}
}

// membershipReader は一回の判定の間だけ使う。所属は最初に必要になったときに一度だけ読む。
type membershipReader struct {
	tuples  accessdomain.TupleReader
	groups  accessinternalports.PrincipalGroupResolver
	subject accessdomain.SubjectRef
	loaded  bool
	member  []string
}

func (r *membershipReader) ListSubjects(ctx context.Context, tenantID string, resource accessdomain.ObjectRef, relation string) ([]accessdomain.SubjectRef, error) {
	if resource.Type+"#"+relation != accessdomain.GroupMemberSubjectSet {
		return r.tuples.ListSubjects(ctx, tenantID, resource, relation)
	}
	// Group の成員になれるのは利用者と Agent である。利用者は人の Group に、Agent はエージェントの
	// Group にだけ属するので、所属の解決が種別の境界を保つ。WAG の発行ポリシーは Group に属さない。
	if r.subject.Type != "user" && r.subject.Type != "agent" {
		return nil, nil
	}
	if !r.loaded {
		if r.groups == nil {
			return nil, ErrGroupMembershipUnavailable
		}
		groupIDs, err := r.groups.GroupIDs(ctx, tenantID, r.subject.Type, r.subject.ID)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrGroupMembershipUnavailable, err)
		}
		r.loaded, r.member = true, groupIDs
	}
	if !slices.Contains(r.member, resource.ID) {
		return nil, nil
	}
	return []accessdomain.SubjectRef{r.subject}, nil
}
