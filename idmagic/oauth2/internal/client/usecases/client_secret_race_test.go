package usecases

import (
	"context"
	"testing"
	"time"

	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

// secretsChangedAfterList は、操作がシークレットの一覧を読んだ直後に、別の操作を一度だけ確定させる。
type secretsChangedAfterList struct {
	clientports.OAuth2ClientRepository
	commit func()
}

func (r *secretsChangedAfterList) ListClientSecretCredentials(ctx context.Context, clientID string) ([]oauthdomain.ClientSecretCredential, error) {
	got, err := r.OAuth2ClientRepository.ListClientSecretCredentials(ctx, clientID)
	if commit := r.commit; commit != nil {
		r.commit = nil
		commit()
	}
	return got, err
}

//spec:covers REQ-OAUTH2-036, REQ-OAUTH2-037: シークレットのローテーションと失効が、同時に確定した失効を取り消さず、最初の失効の時刻を保ち、失効のイベントを二度発行しないこと。
func TestClientSecretChangesKeepAConcurrentRevocation(t *testing.T) {
	now := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	const credential = "compromised"
	revokeAt := func(ctx context.Context, deps AdminOAuth2ClientDeps, at time.Time) error {
		_, err := RevokeClientSecret(ctx, deps, RevokeClientSecretInput{ActorUserID: "admin", ClientID: "client", CredentialID: pgstore.ID(credential), Now: at})
		return err
	}
	rotate := func(graceDays int) func(context.Context, AdminOAuth2ClientDeps, time.Time) error {
		return func(ctx context.Context, deps AdminOAuth2ClientDeps, at time.Time) error {
			result, err := RotateClientSecret(ctx, deps, RotateClientSecretInput{ActorUserID: "admin", ClientID: "client", GraceDays: graceDays, Now: at})
			if err != nil {
				return err
			}
			for _, listed := range result.Credentials {
				if listed.ID == pgstore.ID(credential) && listed.RevokedAt == nil {
					t.Errorf("ローテーションの結果が、失効したシークレットを失効していないものとして返した: %+v", listed)
				}
			}
			return nil
		}
	}
	for name, tc := range map[string]struct {
		operation   func(context.Context, AdminOAuth2ClientDeps, time.Time) error
		revocations int
	}{
		"猶予つきのローテーション": {rotate(7), 1},
		"即時のローテーション":   {rotate(0), 1},
		"個別の失効":        {revokeAt, 1},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := tenantContext(pgstore.DefaultTenant)
			repo := pgstore.NewClientRepository(t) //nolint:contextcheck,nolintlint // DB はテストの文脈から自分の文脈を作る。
			secretClient(ctx, t, repo, now)
			if err := repo.CreateClientSecretCredential(ctx, oauthdomain.ClientSecretCredential{
				ID: pgstore.ID(credential), ClientID: "client", SecretHash: "hash", CreatedAt: now,
			}); err != nil {
				t.Fatal(err)
			}
			revocations := 0
			deps := AdminOAuth2ClientDeps{ClientRepo: repo, Emit: func(event spec.DomainEvent) {
				if _, ok := event.(*oauthdomain.ClientSecretRevoked); ok {
					revocations++
				}
			}}
			raced := deps
			raced.ClientRepo = &secretsChangedAfterList{OAuth2ClientRepository: repo, commit: func() {
				if err := revokeAt(ctx, deps, now); err != nil {
					t.Fatalf("割り込んだ失効: %v", err)
				}
			}}
			if err := tc.operation(ctx, raced, now.Add(time.Minute)); err != nil {
				t.Fatalf("操作: %v", err)
			}
			listed, err := repo.ListClientSecretCredentials(ctx, "client")
			if err != nil {
				t.Fatal(err)
			}
			for _, got := range listed {
				if got.ID == pgstore.ID(credential) && (got.RevokedAt == nil || !got.RevokedAt.Equal(now)) {
					t.Fatalf("revoked_at = %v、最初の失効の時刻 %v のはず", got.RevokedAt, now)
				}
			}
			if revocations != tc.revocations {
				t.Fatalf("ClientSecretRevoked = %d 件、%d 件のはず", revocations, tc.revocations)
			}
		})
	}
}
