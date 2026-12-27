package usecases

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
)

//spec:covers REQ-APPLICATION-006, REQ-APPLICATION-007: カタログの関連付け、クレームの部分更新と削除は対象クライアントだけを変更する。
func TestCatalogOperationsPreserveUnchangedClientState(t *testing.T) {
	blank, custom := "  ", " employee_id "
	empty := []claimdomain.ClaimMappingRule{}
	rules := []claimdomain.ClaimMappingRule{{ClaimType: "department", Source: claimdomain.ClaimSourceFixed, FixedValue: "eng", Required: true}}
	for _, tc := range []struct {
		name                string
		policy              *claimdomain.ClaimMappingPolicy
		sub                 *string
		rules               *[]claimdomain.ClaimMappingRule
		wantSub, wantFormat string
		wantRules           []claimdomain.ClaimMappingRule
	}{
		{"new policy", nil, nil, nil, "user_id", "user_id", nil},
		{"blank sub", nil, &blank, &empty, "user_id", "user_id", empty},
		{"custom sub", nil, &custom, &rules, "employee_id", "user_id", rules},
		{"preserve existing", &claimdomain.ClaimMappingPolicy{NameID: claimdomain.NameIdConfiguration{Format: "format", SourceAttribute: "old"}, Rules: rules}, nil, nil, "old", "format", rules},
		{"replace rules", &claimdomain.ClaimMappingPolicy{NameID: claimdomain.NameIdConfiguration{Format: "format"}, Rules: rules}, nil, &empty, "user_id", "format", empty},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			repo := pgstore.NewClientRepository(t)
			client := &oauthdomain.OAuth2Client{TenantID: pgstore.ID("tenant-a"), ClientID: "client", ApplicationID: pgstore.ID("app"), Scope: "openid", ClaimPolicy: tc.policy, McpEntitlementResourceIDs: []string{"server"}}
			other := &oauthdomain.OAuth2Client{TenantID: pgstore.ID("tenant-b"), ClientID: "other-client", ApplicationID: pgstore.ID("other-app")}
			repo.Seed(client)
			repo.Seed(other)
			a := ClientAdministration{Deps: AdminOAuth2ClientDeps{ClientRepo: repo}}
			if err := a.BindApplication(ctx, pgstore.ID("tenant-a"), "client", pgstore.ID("app")); err != nil {
				t.Fatal(err)
			}
			now := time.Date(2026, 10, 18, 12, 0, 0, 0, time.UTC)
			if err := a.UpdateClaims(ctx, pgstore.ID("tenant-a"), "client", clientports.ClientClaimUpdate{SubSourceAttribute: tc.sub, Rules: tc.rules, Now: now}); err != nil {
				t.Fatal(err)
			}
			got, _ := repo.FindByID(ctx, pgstore.ID("tenant-a"), "client")
			if got.ApplicationID != pgstore.ID("app") || got.Scope != "openid" || !got.UpdatedAt.Equal(now) || got.ClaimPolicy.NameID.SourceAttribute != tc.wantSub || got.ClaimPolicy.NameID.Format != tc.wantFormat || !slices.EqualFunc(got.ClaimPolicy.Rules, tc.wantRules, func(a, b claimdomain.ClaimMappingRule) bool { return reflect.DeepEqual(a, b) }) || !reflect.DeepEqual(got.McpEntitlementResourceIDs, client.McpEntitlementResourceIDs) {
				t.Fatalf("client=%+v policy=%+v", got, got.ClaimPolicy)
			}
			if err := a.DeleteForApplication(ctx, pgstore.ID("tenant-a"), "client"); err != nil {
				t.Fatal(err)
			}
			if got, _ := repo.FindByID(ctx, pgstore.ID("tenant-a"), "client"); got != nil {
				t.Fatal("client was not deleted")
			}
			if got, _ := repo.FindByID(ctx, pgstore.ID("tenant-b"), "other-client"); !reflect.DeepEqual(got, other) {
				t.Fatalf("other tenant changed: %+v", got)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-080: Catalog の公開操作からも組み込みクライアントは削除できない。
func TestCatalogDeletionProtectsFirstPartyClient(t *testing.T) {
	repo := pgstore.NewClientRepository(t)
	client := &oauthdomain.OAuth2Client{TenantID: pgstore.ID("tenant-a"), ClientID: "client", FirstParty: true, ApplicationID: pgstore.ID("app")}
	repo.Seed(client)
	a := ClientAdministration{Deps: AdminOAuth2ClientDeps{ClientRepo: repo}}
	if err := a.DeleteForApplication(t.Context(), pgstore.ID("tenant-a"), "client"); !errors.Is(err, clientports.ErrFirstPartyClientProtected) {
		t.Fatalf("delete: %v", err)
	}
	stored, err := repo.FindByID(t.Context(), pgstore.ID("tenant-a"), "client")
	if err != nil || !reflect.DeepEqual(stored, client) {
		t.Fatalf("stored=%+v err=%v", stored, err)
	}
}

type catalogFailureRepository struct {
	clientports.OAuth2ClientRepository
	findErr, saveErr, deleteErr error
}

func (r catalogFailureRepository) FindByID(ctx context.Context, tenantID, clientID string) (*oauthdomain.OAuth2Client, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	return r.OAuth2ClientRepository.FindByID(ctx, tenantID, clientID)
}

func (r catalogFailureRepository) Save(ctx context.Context, client *oauthdomain.OAuth2Client) error {
	if r.saveErr != nil {
		return r.saveErr
	}
	return r.OAuth2ClientRepository.Save(ctx, client)
}

func (r catalogFailureRepository) Update(ctx context.Context, tenantID, clientID string, change func(*oauthdomain.OAuth2Client) (*oauthdomain.OAuth2Client, error)) (*oauthdomain.OAuth2Client, error) {
	if r.findErr != nil {
		return nil, r.findErr
	}
	if r.saveErr != nil {
		return nil, r.saveErr
	}
	return r.OAuth2ClientRepository.Update(ctx, tenantID, clientID, change)
}

func (r catalogFailureRepository) Delete(ctx context.Context, tenantID, clientID string) error {
	if r.deleteErr != nil {
		return r.deleteErr
	}
	return r.OAuth2ClientRepository.Delete(ctx, tenantID, clientID)
}

func TestCatalogOperationsPreserveMissingAndStoreFailures(t *testing.T) {
	ctx := context.Background()
	repo := pgstore.NewClientRepository(t)
	a := ClientAdministration{Deps: AdminOAuth2ClientDeps{ClientRepo: repo}}
	if err := a.BindApplication(ctx, pgstore.ID("tenant-a"), "missing", pgstore.ID("app")); err != nil {
		t.Fatalf("missing binding: %v", err)
	}
	if err := a.UpdateClaims(ctx, pgstore.ID("tenant-a"), "missing", clientports.ClientClaimUpdate{}); !errors.Is(err, clientports.ErrCatalogClientNotFound) {
		t.Fatalf("missing claims: %v", err)
	}
	failure := errors.New("store failed")
	repo.Seed(&oauthdomain.OAuth2Client{TenantID: pgstore.ID("tenant-a"), ClientID: "client"})
	for _, failing := range []catalogFailureRepository{
		{OAuth2ClientRepository: repo, findErr: failure},
		{OAuth2ClientRepository: repo, saveErr: failure},
	} {
		a := ClientAdministration{Deps: AdminOAuth2ClientDeps{ClientRepo: failing}}
		if err := a.BindApplication(ctx, pgstore.ID("tenant-a"), "client", pgstore.ID("app")); !errors.Is(err, failure) {
			t.Fatalf("bind: %v", err)
		}
		if err := a.UpdateClaims(ctx, pgstore.ID("tenant-a"), "client", clientports.ClientClaimUpdate{}); !errors.Is(err, failure) {
			t.Fatalf("claims: %v", err)
		}
	}
	a.Deps.ClientRepo = catalogFailureRepository{OAuth2ClientRepository: repo, deleteErr: failure}
	if err := a.DeleteForApplication(ctx, pgstore.ID("tenant-a"), "client"); !errors.Is(err, failure) {
		t.Fatalf("delete: %v", err)
	}
}
