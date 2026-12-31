package usecases

import (
	"reflect"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

//spec:covers REQ-OAUTH2-016: 最初のシークレットを保存できなければ、認証できないクライアントも使用量も残さず、イベントも発行せず、同じ登録のやり直しで作れること。
func TestClientIsRegisteredTogetherWithItsSecret(t *testing.T) {
	ctx := tenantContext(pgstore.DefaultTenant)
	repo := pgstore.NewClientRepository(t)
	quotas := tenancy.NewQuotaRepository(pgstore.DB(t))
	events := 0
	deps := RegisterClientDeps{ClientRepo: repo, QuotaRepo: quotas, Emit: func(spec.DomainEvent) { events++ }}
	register := func() (*RegisterClientResult, error) {
		return RegisterClient(ctx, deps, RegisterClientInput{RedirectURIs: []string{"https://rp.example/callback"}}, time.Now().UTC())
	}
	registered := func() (clients, usage int) {
		t.Helper()
		all, err := repo.FindAll(ctx, pgstore.DefaultTenant)
		if err != nil {
			t.Fatal(err)
		}
		used, err := quotas.GetUsage(ctx, pgstore.DefaultTenant)
		if err != nil {
			t.Fatal(err)
		}
		return len(all), used.OAuth2Clients
	}

	restore := testing_rows.RefuseWrites(t, pgstore.DB(t), "INSERT", "oauth2_client_secrets")
	if _, err := register(); err == nil {
		t.Fatal("シークレットを保存できないのに登録が成功した")
	}
	if clients, usage := registered(); clients != 0 || usage != 0 || events != 0 {
		t.Fatalf("失敗した登録が残した clients=%d usage=%d events=%d、すべて 0 のはず", clients, usage, events)
	}

	restore()
	result, err := register()
	if err != nil {
		t.Fatalf("やり直した登録: %v", err)
	}
	secrets, err := repo.ListClientSecretCredentials(ctx, result.Client.ClientID)
	if err != nil || len(secrets) != 1 || !oauthdomain.VerifyClientSecret(result.ClientSecret, secrets[0].SecretHash) {
		t.Fatalf("登録したシークレット = (%+v, %v)、返したシークレットの 1 件のはず", secrets, err)
	}
	if clients, usage := registered(); clients != 1 || usage != 1 || events != 1 {
		t.Fatalf("やり直した登録の clients=%d usage=%d events=%d、すべて 1 のはず", clients, usage, events)
	}
}

//spec:covers REQ-OAUTH2-037: 新しいシークレットを保存できなければ、以前のシークレットを失効も期限の短縮もさせず、イベントも発行せず、同じローテーションのやり直しで差し替えられること。
func TestClientSecretIsReplacedOrKept(t *testing.T) {
	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	for name, graceDays := range map[string]int{"即時": 0, "猶予つき": 7} {
		t.Run(name, func(t *testing.T) {
			ctx := tenantContext(pgstore.DefaultTenant)
			repo := pgstore.NewClientRepository(t) //nolint:contextcheck,nolintlint // DB はテストの文脈から自分の文脈を作る。
			secretClient(ctx, t, repo, now)
			events := 0
			deps := AdminOAuth2ClientDeps{ClientRepo: repo, Emit: func(spec.DomainEvent) { events++ }}
			current := oauthdomain.ClientSecretCredential{ID: pgstore.ID("current"), ClientID: "client", SecretHash: "hash", CreatedAt: now}
			if err := repo.IssueClientSecretCredential(ctx, nil, current, MaxActiveClientSecrets, now); err != nil {
				t.Fatal(err)
			}
			list := func() []oauthdomain.ClientSecretCredential {
				t.Helper()
				got, err := repo.ListClientSecretCredentials(ctx, "client")
				if err != nil {
					t.Fatal(err)
				}
				return got
			}
			before := list()
			rotate := func() error {
				_, err := RotateClientSecret(ctx, deps, RotateClientSecretInput{ActorUserID: "admin", ClientID: "client", GraceDays: graceDays, Now: now.Add(time.Minute)})
				return err
			}

			restore := testing_rows.RefuseWrites(t, pgstore.DB(t), "INSERT", "oauth2_client_secrets") //nolint:contextcheck,nolintlint // 後始末はテストの文脈が取り消された後に動く。
			if err := rotate(); err == nil {
				t.Fatal("新しいシークレットを保存できないのにローテーションが成功した")
			}
			if after := list(); !reflect.DeepEqual(after, before) || events != 0 {
				t.Fatalf("失敗したローテーションの後 = %+v events=%d、変更前の %+v のままで、イベントはないはず", after, events, before)
			}

			restore()
			if err := rotate(); err != nil {
				t.Fatalf("やり直したローテーション: %v", err)
			}
			if after := list(); len(after) != len(before)+1 {
				t.Fatalf("やり直したローテーションの後 = %+v、一件増えるはず", after)
			}
		})
	}
}
