package sourcingdeps

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/http/server_http/identitywrites"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/sourcing"
	scimports "github.com/ambi/idmagic/idmagic/sourcing/scim/ports"
)

// イベントの actor に記録する取り込み元の名前。
const (
	scimActor               = "scim"
	directoryConnectorActor = "directory_connector"
)

// writes は、取り込み元の対応表と所有者の作成を結び、通知を確定後へ遅らせる。
// 属性の投影と業務上の判断は含めない。
type writes struct {
	idmanagement.SourceCommands
	identity  idmanagement.Module
	lifecycle idmanagement.LifecycleDeps
	source    sourcing.Module
	emit      func(spec.DomainEvent)
	actor     string
}

func NewWrites(identity idmanagement.Module, lifecycle idmanagement.LifecycleDeps, source sourcing.Module, emit func(spec.DomainEvent)) scimports.IdentityWrites {
	if source.ScimRepo == nil {
		panic("SCIM writes require source references")
	}
	return newWrites(identity, lifecycle, source, emit, scimActor)
}

func newWrites(identity idmanagement.Module, lifecycle idmanagement.LifecycleDeps, source sourcing.Module, emit func(spec.DomainEvent), actor string) *writes {
	if identity.UserRepo == nil || identity.GroupRepo == nil || lifecycle.QuotaRepo == nil || emit == nil {
		panic("source writes require identity repositories, quotas, and an event sink")
	}
	return &writes{
		identity: identity, lifecycle: lifecycle, source: source, emit: emit, actor: actor,
		SourceCommands: identity.SourceCommands(lifecycle, actor, func(event spec.DomainEvent) error { emit(event); return nil }),
	}
}

// create は、inTransaction が開くトランザクションへ所有者の操作を結び付けて apply を実行する。
func (w *writes) create(inTransaction func(body func(pgx.Tx) error) error, apply func(idmanagement.SourceCommands) error) error {
	return identitywrites.Commit(w.identity, w.lifecycle.QuotaRepo, w.emit, inTransaction, func(bound identitywrites.Bound) error {
		lifecycle := w.lifecycle
		lifecycle.QuotaRepo = bound.Quota
		if bound.Identity.AttrSchemaRepo != nil {
			lifecycle.AttrSchemaRepo = bound.Identity.AttrSchemaRepo
		}
		return apply(bound.Identity.SourceCommands(lifecycle, w.actor, func(event spec.DomainEvent) error { bound.Record(event); return nil }))
	})
}

// inSCIMTransaction は SCIM の対応表を、所有者の作成と同じトランザクションへ束ね、bind へ渡す。
func (w *writes) inSCIMTransaction(ctx context.Context, bind func(scimports.ScimRepository)) func(func(pgx.Tx) error) error {
	return func(body func(pgx.Tx) error) error {
		return w.source.CreateInTransaction(ctx, func(tx pgx.Tx, bound scimports.ScimRepository) error {
			bind(bound)
			return body(tx)
		})
	}
}

func (w *writes) CreateUser(ctx context.Context, ref scimports.ScimUserRef, user *userdomain.User) (*userdomain.User, error) {
	var created *userdomain.User
	var refs scimports.ScimRepository
	err := w.create(w.inSCIMTransaction(ctx, func(bound scimports.ScimRepository) { refs = bound }), func(commands idmanagement.SourceCommands) error {
		var err error
		created, err = commands.CreateUser(ctx, user)
		if err != nil {
			return err
		}
		ref.TenantID, ref.UserID = created.TenantID, created.ID
		return refs.CreateUserRef(ctx, &ref)
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (w *writes) UpdateUserSourceAnchor(ctx context.Context, ref scimports.ScimUserRef, user *userdomain.User) (*userdomain.User, error) {
	var updated *userdomain.User
	var refs scimports.ScimRepository
	err := w.create(w.inSCIMTransaction(ctx, func(bound scimports.ScimRepository) { refs = bound }), func(commands idmanagement.SourceCommands) error {
		var err error
		updated, err = commands.UpdateUser(ctx, user)
		if err != nil {
			return err
		}
		return refs.SetUserSourceAnchor(ctx, ref)
	})
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (w *writes) CreateGroup(ctx context.Context, scimID string, group *groupdomain.Group, members []string) (*groupdomain.Group, error) {
	var created *groupdomain.Group
	var refs scimports.ScimRepository
	err := w.create(w.inSCIMTransaction(ctx, func(bound scimports.ScimRepository) { refs = bound }), func(commands idmanagement.SourceCommands) error {
		var err error
		created, err = commands.CreateGroup(ctx, group)
		if err != nil {
			return err
		}
		for _, member := range members {
			if _, err := commands.SetGroupMembership(ctx, created.TenantID, created.ID, member, true, created.CreatedAt); err != nil {
				return err
			}
		}
		return refs.CreateGroupRef(ctx, &scimports.ScimGroupRef{TenantID: created.TenantID, ScimID: scimID, GroupID: created.ID})
	})
	if err != nil {
		return nil, err
	}
	return created, nil
}

func (w *writes) ChangeGroup(ctx context.Context, group *groupdomain.Group, add, remove []string) (*groupdomain.Group, error) {
	var changed *groupdomain.Group
	err := w.create(w.inSCIMTransaction(ctx, func(scimports.ScimRepository) {}), func(commands idmanagement.SourceCommands) error {
		var err error
		changed, err = commands.UpdateGroup(ctx, group)
		if err != nil {
			return err
		}
		for _, change := range []struct {
			userIDs []string
			present bool
		}{{remove, false}, {add, true}} {
			for _, userID := range change.userIDs {
				if _, err := commands.SetGroupMembership(ctx, group.TenantID, group.ID, userID, change.present, group.UpdatedAt); err != nil {
					return err
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return changed, nil
}
