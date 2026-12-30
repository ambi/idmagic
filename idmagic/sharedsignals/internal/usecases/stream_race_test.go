package usecases_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	ssusecases "github.com/ambi/idmagic/idmagic/sharedsignals/internal/usecases"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
)

// once は、割り込ませる操作を一度だけ実行する。
type once struct{ commit func() }

func (o *once) fire() {
	if commit := o.commit; commit != nil {
		o.commit = nil
		commit()
	}
}

// streamChangedAfterLoad は、操作がストリームを読んだ直後に、別の操作を一度だけ確定させる。
type streamChangedAfterLoad struct {
	ssports.SsfStreamRepository
	once
}

func (r *streamChangedAfterLoad) FindByID(ctx context.Context, tenantID, id string) (*ssdomain.SsfStream, error) {
	stream, err := r.SsfStreamRepository.FindByID(ctx, tenantID, id)
	r.fire()
	return stream, err
}

func (r *streamChangedAfterLoad) ListAll(ctx context.Context, tenantID string) ([]*ssdomain.SsfStream, error) {
	streams, err := r.SsfStreamRepository.ListAll(ctx, tenantID)
	r.fire()
	return streams, err
}

// ストリームの設定の変更は、読んでから保存するまでに確定した別の変更と削除を保つ。
//
//spec:covers REQ-SHAREDSIGNALS-023, REQ-SHAREDSIGNALS-011: 受信側と管理者によるストリームの変更が、同時に確定した別の項目の変更と削除を取り消さないこと。
func TestStreamChangesKeepAConcurrentChange(t *testing.T) {
	const client = "race-client"
	now := clock.Now()
	type operation = func(context.Context, ssusecases.AdminStreamDeps, string) error
	describe := func(ctx context.Context, deps ssusecases.AdminStreamDeps, id string) error {
		_, err := ssusecases.ChangeClientStream(ctx, deps, client, "", ssusecases.ChangeClientStreamInput{StreamID: id, Description: new("described")}, now)
		return err
	}
	redirect := func(ctx context.Context, deps ssusecases.AdminStreamDeps, id string) error {
		_, err := ssusecases.ChangeClientStream(ctx, deps, client, "", ssusecases.ChangeClientStreamInput{
			StreamID: id, Delivery: &ssusecases.ClientDelivery{Method: ssusecases.DeliveryMethodPush, EndpointURL: "https://moved.example/events"},
		}, now)
		return err
	}
	audit := func(ctx context.Context, deps ssusecases.AdminStreamDeps, id string) error {
		_, err := ssusecases.UpdateSsfStream(ctx, deps, id, ssusecases.UpdateSsfStreamInput{AuditEventTypes: &[]string{"UserCreated"}}, now)
		return err
	}
	types := func(ctx context.Context, deps ssusecases.AdminStreamDeps, id string) error {
		_, err := ssusecases.UpdateSsfStream(ctx, deps, id, ssusecases.UpdateSsfStreamInput{EventTypes: &[]ssdomain.CaepEventType{ssdomain.CaepEventTypeCredentialChange}}, now)
		return err
	}
	remove := func(ctx context.Context, deps ssusecases.AdminStreamDeps, id string) error {
		return ssusecases.DeleteSsfStream(ctx, deps, id, now)
	}
	for name, tc := range map[string]struct {
		operation, concurrent operation
		wantErr               error
		check                 func(*ssdomain.SsfStream, *ssdomain.SsfTransmitterConfig) bool
	}{
		"受信側の説明の変更と管理者の監査の種類の変更": {describe, audit, nil, func(s *ssdomain.SsfStream, _ *ssdomain.SsfTransmitterConfig) bool {
			return s.Description == "described" && slices.Equal(s.AuditEventTypes, []string{"UserCreated"})
		}},
		"管理者の監査の種類の変更と受信側の説明の変更": {audit, describe, nil, func(s *ssdomain.SsfStream, _ *ssdomain.SsfTransmitterConfig) bool {
			return s.Description == "described" && slices.Equal(s.AuditEventTypes, []string{"UserCreated"})
		}},
		"管理者による二つの種類の変更": {audit, types, nil, func(s *ssdomain.SsfStream, _ *ssdomain.SsfTransmitterConfig) bool {
			return slices.Equal(s.EventTypes, []ssdomain.CaepEventType{ssdomain.CaepEventTypeCredentialChange}) && slices.Equal(s.AuditEventTypes, []string{"UserCreated"})
		}},
		"管理者の変更と削除":     {audit, remove, ssusecases.ErrStreamNotFound, nil},
		"受信側の説明の変更と削除":  {describe, remove, ssusecases.ErrStreamNotFound, nil},
		"受信側の配送先の変更と削除": {redirect, remove, ssusecases.ErrStreamNotFound, nil},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := adminStreamTestCtx()
			deps, _ := newAdminStreamDeps(t)
			stream := &ssdomain.SsfStream{
				ID: rows.ID("race-stream"), TenantID: rows.ID("tenant-a"), Direction: ssdomain.SsfStreamDirectionTransmit, Status: ssdomain.SsfStreamStatusEnabled,
				EventTypes: []ssdomain.CaepEventType{ssdomain.CaepEventTypeSessionRevoked}, ClientID: client, CreatedAt: now,
			}
			if err := deps.StreamRepo.Create(ctx, stream); err != nil {
				t.Fatal(err)
			}
			if err := deps.TransmitterConfigRepo.Create(ctx, stream.TenantID, &ssdomain.SsfTransmitterConfig{
				StreamID: stream.ID, DeliveryEndpoint: "https://receiver.example/events", Audience: "aud", MaxDeliveryAttempts: 3,
			}); err != nil {
				t.Fatal(err)
			}
			raced := deps
			raced.StreamRepo = &streamChangedAfterLoad{SsfStreamRepository: deps.StreamRepo, once: once{func() {
				if err := tc.concurrent(ctx, deps, stream.ID); err != nil {
					t.Errorf("割り込んだ操作: %v", err)
				}
			}}}
			if err := tc.operation(ctx, raced, stream.ID); !errors.Is(err, tc.wantErr) {
				t.Errorf("error = %v, want %v", err, tc.wantErr)
			}
			got, err := deps.StreamRepo.FindByID(ctx, stream.TenantID, stream.ID)
			if err != nil {
				t.Fatal(err)
			}
			if tc.check == nil {
				if got != nil {
					t.Fatalf("削除したストリームが戻った: %+v", got)
				}
				return
			}
			config, err := deps.TransmitterConfigRepo.FindByStream(ctx, stream.TenantID, stream.ID)
			if err != nil || got == nil || config == nil || !tc.check(got, config) {
				t.Fatalf("stream = %+v, config = %+v, err = %v", got, config, err)
			}
		})
	}
}

// pushThen は、配送を送っている間に commit を確定させ、result を返す。
type pushThen struct {
	commit func()
	result error
}

func (p pushThen) Push(context.Context, string, string, string) error {
	p.commit()
	return p.result
}

// 送信が長引いて配送の貸し出しが切れると、別の Worker が同じ配送を終える。遅れて届いた失敗は、その結果を変えない。
//
//spec:covers REQ-SHAREDSIGNALS-006: 配送が終わった後に届いた、別の試行の失敗が、送信済みの配送を再試行へ戻さないこと。
func TestALateFailureKeepsTheDeliveredResult(t *testing.T) {
	ctx, now := context.Background(), clock.Now()
	deliveries, configs := ssStores(t).DeliveryRepo, ssStores(t).TransmitterConfigRepo
	seedConfigForStream(t, configs, 3)
	seedDelivery(t, deliveries, rows.ID("stream_1"), ssdomain.SecurityEventDeliveryStatusPending, 0)
	deps := deliverDeps(t, deliveries, configs, nil)
	var events []spec.DomainEvent
	deps.Emit = func(e spec.DomainEvent) error { events = append(events, e); return nil }
	faster := deps
	faster.Pusher = pushThen{commit: func() {}}
	deps.Pusher = pushThen{result: errors.New("timeout"), commit: func() {
		if _, err := ssusecases.ProcessDueDeliveries(ctx, faster, now.Add(time.Hour), 10); err != nil {
			t.Error(err)
		}
	}}
	if _, err := ssusecases.ProcessDueDeliveries(ctx, deps, now, 10); err != nil {
		t.Fatal(err)
	}
	listed, err := deliveries.ListByStream(ctx, deliveryTestTenantID, rows.ID("stream_1"))
	if err != nil || len(listed) != 1 || listed[0].Status != ssdomain.SecurityEventDeliveryStatusDelivered {
		t.Fatalf("deliveries = %+v, err = %v, want delivered", listed, err)
	}
	for _, event := range events {
		if event.EventType() == "SecurityEventDeliveryFailed" {
			t.Errorf("保存しなかった失敗を %+v として発行した", event)
		}
	}
}
