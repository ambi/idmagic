package usecases_test

import (
	"testing"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	ssusecases "github.com/ambi/idmagic/idmagic/sharedsignals/internal/usecases"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

//spec:covers REQ-SHAREDSIGNALS-009: ストリームの設定を保存できなければ、設定のないストリームも使用量も残さず、イベントも発行せず、同じ登録のやり直しで作れること。
func TestStreamIsRegisteredTogetherWithItsConfiguration(t *testing.T) {
	for name, tc := range map[string]struct {
		configs  string
		register func(ssusecases.AdminStreamDeps) error
	}{
		"送信": {"ssf_transmitter_configs", func(deps ssusecases.AdminStreamDeps) error {
			_, err := ssusecases.RegisterSsfTransmitterStream(adminStreamTestCtx(), deps, transmitterInput(), clock.Now())
			return err
		}},
		"受信": {"ssf_receiver_configs", func(deps ssusecases.AdminStreamDeps) error {
			_, err := ssusecases.RegisterSsfReceiverStream(adminStreamTestCtx(), deps, receiverInput(), clock.Now())
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			deps, _ := newAdminStreamDeps(t)
			quotas := tenancy.NewQuotaRepository(rows.Isolated(t))
			events := 0
			deps.QuotaRepo, deps.Emit = quotas, func(spec.DomainEvent) error { events++; return nil }
			assertRegistered := func(want int) {
				t.Helper()
				streams, err := deps.StreamRepo.ListAll(t.Context(), rows.ID("tenant-a"))
				if err != nil {
					t.Fatal(err)
				}
				usage, err := quotas.GetUsage(t.Context(), rows.ID("tenant-a"))
				if err != nil {
					t.Fatal(err)
				}
				if len(streams) != want || usage.SsfStreams != want || events != want {
					t.Fatalf("streams=%d usage=%d events=%d、すべて %d のはず", len(streams), usage.SsfStreams, events, want)
				}
			}

			restore := rows.RefuseWrites(t, rows.Isolated(t), "INSERT", tc.configs)
			if err := tc.register(deps); err == nil {
				t.Fatal("設定を保存できないのに登録が成功した")
			}
			assertRegistered(0)

			restore()
			if err := tc.register(deps); err != nil {
				t.Fatalf("やり直した登録: %v", err)
			}
			assertRegistered(1)
		})
	}
}
