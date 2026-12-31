// Package identitywrites は、IdManagement の書き込みと、それを頼むモジュールの記録を一つに確定する。
package identitywrites

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	postgres "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// Bound は、開いた Tx に結び付けた IdManagement の部品である。Record は、確定した後に発行するイベントを受け取る。
type Bound struct {
	Identity idmanagement.Module
	Quota    tenantports.QuotaRepository
	Record   func(spec.DomainEvent)
}

// Commit は、inTransaction が開く Tx へ IdManagement を結び付けて apply を実行し、確定した後に、イベントの発行と
// 下流への通知を起きた順に行う。確定しなければ、上限による拒否のイベントだけを発行する。
// inTransaction が nil の Tx を渡す構成では、identity と quota をそのまま使う。
func Commit(
	identity idmanagement.Module, quota tenantports.QuotaRepository, emit func(spec.DomainEvent),
	inTransaction func(body func(pgx.Tx) error) error, apply func(Bound) error,
) error {
	effects := &effects{identity: identity, emit: emit}
	err := inTransaction(func(tx pgx.Tx) error {
		bound := Bound{Identity: identity, Quota: quota, Record: effects.record}
		if tx != nil {
			bound.Identity = idmanagement.NewPostgresModule(postgres.BindTransaction(tx))
			bound.Quota = tenancy.QuotaRepositoryInTx(tx)
		}
		bound.Identity.ProvisioningNotifier, bound.Identity.GroupProvisioningNotifier = effects, effects
		return apply(bound)
	})
	if err != nil {
		for _, event := range effects.events {
			if _, refused := event.(*tenancydomain.QuotaExceeded); refused {
				emit(event)
			}
		}
		return err
	}
	var notificationErrors error
	for _, notify := range effects.afterCommit {
		notificationErrors = errors.Join(notificationErrors, notify())
	}
	return notificationErrors
}

type effects struct {
	identity    idmanagement.Module
	emit        func(spec.DomainEvent)
	events      []spec.DomainEvent
	afterCommit []func() error
}

func (e *effects) record(event spec.DomainEvent) {
	e.events = append(e.events, event)
	e.afterCommit = append(e.afterCommit, func() error { e.emit(event); return nil })
}

func (e *effects) NotifyUserMutation(ctx context.Context, tenantID, userID string, trigger userports.ProvisioningTrigger, now time.Time) error {
	if notifier := e.identity.ProvisioningNotifier; notifier != nil {
		e.afterCommit = append(e.afterCommit, func() error {
			if err := notifier.NotifyUserMutation(ctx, tenantID, userID, trigger, now); err != nil {
				logging.Error(ctx, "provisioning: capture notification failed", "error", err, "user_id", userID)
			}
			return nil
		})
	}
	return nil
}

func (e *effects) NotifyGroupMutation(ctx context.Context, tenantID, groupID string, trigger groupports.ProvisioningTrigger, now time.Time) error {
	if notifier := e.identity.GroupProvisioningNotifier; notifier != nil {
		e.afterCommit = append(e.afterCommit, func() error { return notifier.NotifyGroupMutation(ctx, tenantID, groupID, trigger, now) })
	}
	return nil
}
