package db_postgres

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// 元の変更と一緒に進めたエポックは、確定の後の Advance が一度だけ受け付け、伝播のイベントを一度だけ出させる。
//
//spec:covers REQ-SHAREDSIGNALS-012: 記録だけを済ませた時刻の Advance が一度だけ成功し、記録がエポックを後退させないこと。
func TestRecordedEpochIsAnnouncedOnce(t *testing.T) {
	db := pgtest.Require(t)
	ctx := context.Background()
	tenant := seedTenant(t, db)
	agent := seedAgent(t, db, tenant.ID)
	users, agents := &UserRevocationEpochRepository{Pool: db}, &AgentRevocationEpochRepository{Pool: db}
	userEpoch := func(at time.Time) ssdomain.UserRevocationEpoch {
		return ssdomain.UserRevocationEpoch{UserID: agent.OwnerUserID, TenantID: tenant.ID, Epoch: at, Reason: ssdomain.RevocationReasonUserDisabled, AdvancedAt: at}
	}
	agentEpoch := func(at time.Time) ssdomain.AgentRevocationEpoch {
		return ssdomain.AgentRevocationEpoch{AgentID: agent.ID, TenantID: tenant.ID, Epoch: at, Reason: ssdomain.RevocationReasonAgentDisabled, AdvancedAt: at}
	}
	for name, tc := range map[string]struct {
		record, advance func(at time.Time) error
		stored          func() (time.Time, error)
	}{
		"User": {
			func(at time.Time) error { return users.Record(ctx, userEpoch(at)) },
			func(at time.Time) error { return users.Advance(ctx, userEpoch(at)) },
			func() (time.Time, error) {
				epoch, err := users.FindByUser(ctx, tenant.ID, agent.OwnerUserID)
				if err != nil || epoch == nil {
					return time.Time{}, err
				}
				return epoch.Epoch, nil
			},
		},
		"Agent": {
			func(at time.Time) error { return agents.Record(ctx, agentEpoch(at)) },
			func(at time.Time) error { return agents.Advance(ctx, agentEpoch(at)) },
			func() (time.Time, error) {
				epoch, err := agents.FindByAgent(ctx, tenant.ID, agent.ID)
				if err != nil || epoch == nil {
					return time.Time{}, err
				}
				return epoch.Epoch, nil
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			at := testClock()
			step := func(what string, err, want error) {
				t.Helper()
				if !errors.Is(err, want) {
					t.Fatalf("%s = %v, want %v", what, err, want)
				}
			}
			step("Record", tc.record(at), nil)
			step("記録した時刻の Advance", tc.advance(at), nil)
			step("二度目の Advance", tc.advance(at), ssdomain.ErrEpochNotAdvancing)
			// 伝えた後の同じ時刻の記録は、もう一度伝えさせない。
			step("同じ時刻の Record", tc.record(at), nil)
			step("再び記録した時刻の Advance", tc.advance(at), ssdomain.ErrEpochNotAdvancing)
			step("古い時刻の Record", tc.record(at.Add(-time.Hour)), nil)
			if stored, err := tc.stored(); err != nil || !stored.Equal(at) {
				t.Fatalf("epoch=%v err=%v, want %v", stored, err, at)
			}
		})
	}
}

// epochFailingDB は、トランザクションの中のエポックの書き込みだけを失敗させる。
type epochFailingDB struct{ sharedpg.DB }

type epochFailingTx struct{ pgx.Tx }

var errEpochWrite = errors.New("epoch write failed")

func (d epochFailingDB) Begin(ctx context.Context) (pgx.Tx, error) {
	tx, err := d.DB.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return epochFailingTx{tx}, nil
}

func (t epochFailingTx) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	if strings.Contains(sql, "INSERT INTO user_revocation_epochs") || strings.Contains(sql, "INSERT INTO agent_revocation_epochs") {
		return pgconn.CommandTag{}, errEpochWrite
	}
	return t.Tx.Exec(ctx, sql, args...)
}

//spec:covers REQ-SHAREDSIGNALS-004: 失効を反映できなかった SET の受信の記録を残さず、送信側の再送で反映できること。
func TestReceivedEventIsNotRecordedWithoutItsRevocation(t *testing.T) {
	db := pgtest.Require(t)
	ctx := context.Background()
	tenant := seedTenant(t, db)
	agent := seedAgent(t, db, tenant.ID)
	receive := newStream(t, tenant.ID, ssdomain.SsfStreamDirectionReceive)
	if err := (&SsfStreamRepository{Pool: db}).Create(ctx, receive); err != nil {
		t.Fatal(err)
	}
	stream := receive.ID
	for _, subject := range []ssdomain.SsfSubject{
		{SubjectType: ssdomain.SsfSubjectTypeUser, TenantID: tenant.ID, PrincipalID: agent.OwnerUserID},
		{SubjectType: ssdomain.SsfSubjectTypeAgent, TenantID: tenant.ID, PrincipalID: agent.ID},
	} {
		t.Run(subject.SubjectType, func(t *testing.T) {
			now := testClock()
			event := &ssdomain.ReceivedSecurityEvent{
				ID: newUUID(t), TenantID: tenant.ID, StreamID: stream, SetJTI: newUUID(t), EventType: ssdomain.CaepEventTypeSessionRevoked,
				Subject: subject, VerificationResult: ssdomain.SecurityEventVerificationAccepted, ReceivedAt: now, ReflectedAt: &now,
			}
			if recorded, err := (&ReceivedSecurityEventRepository{Pool: epochFailingDB{db}}).Record(ctx, event); !errors.Is(err, errEpochWrite) || recorded {
				t.Fatalf("Record = (%v, %v), want the epoch failure", recorded, err)
			}
			repo := &ReceivedSecurityEventRepository{Pool: db}
			if exists, err := repo.ExistsByJTI(ctx, tenant.ID, stream, event.SetJTI); err != nil || exists {
				t.Fatalf("反映できなかった SET が残った: (%v, %v)", exists, err)
			}
			if recorded, err := repo.Record(ctx, event); err != nil || !recorded {
				t.Fatalf("再送の Record = (%v, %v)", recorded, err)
			}
			var epoch time.Time
			if subject.SubjectType == ssdomain.SsfSubjectTypeUser {
				if got, err := (&UserRevocationEpochRepository{Pool: db}).FindByUser(ctx, tenant.ID, subject.PrincipalID); err != nil || got == nil {
					t.Fatalf("epoch=%+v err=%v", got, err)
				} else {
					epoch = got.Epoch
				}
			} else if got, err := (&AgentRevocationEpochRepository{Pool: db}).FindByAgent(ctx, tenant.ID, subject.PrincipalID); err != nil || got == nil {
				t.Fatalf("epoch=%+v err=%v", got, err)
			} else {
				epoch = got.Epoch
			}
			if !epoch.Equal(now) {
				t.Fatalf("epoch=%v, want %v", epoch, now)
			}
		})
	}
}
