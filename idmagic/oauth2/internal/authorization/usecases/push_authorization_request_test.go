package usecases

import (
	"errors"
	"testing"
	"time"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	oauth2memory "github.com/ambi/idmagic/idmagic/oauth2/internal/db_memory"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"

	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

func TestPushAuthorizationRequest(t *testing.T) {
	ctx := tenantContext()
	clientRepo := pgstore.NewClientRepository(t)
	parStore := pgstore.NewPARStore(t)
	authzDetailRepo := oauth2memory.NewAuthorizationDetailTypeRepository()

	var emitted []spec.DomainEvent
	emitFunc := func(e spec.DomainEvent) {
		emitted = append(emitted, e)
	}

	deps := PARDeps{
		ClientRepo:          clientRepo,
		Store:               parStore,
		AuthzDetailTypeRepo: authzDetailRepo,
		Emit:                emitFunc,
	}

	now := time.Now().UTC()

	// テスト用クライアントを登録
	client := &oauthdomain.OAuth2Client{
		TenantID:      tenancydomain.DefaultTenantID,
		ClientID:      "client-1",
		RedirectURIs:  []string{"https://example.com/cb"},
		GrantTypes:    []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode},
	}
	clientRepo.Seed(client)

	t.Run("Succeeds", func(t *testing.T) {
		emitted = nil
		in := PARInput{
			ClientID: "client-1",
			Parameters: map[string]string{
				"response_type": "code",
				"scope":         "openid",
			},
		}

		res, err := PushAuthorizationRequest(ctx, deps, in, now)
		if err != nil {
			t.Fatal(err)
		}
		if res.ExpiresIn != 90 || res.RequestURI == "" {
			t.Errorf("unexpected result: %+v", res)
		}

		if len(emitted) != 1 {
			t.Fatalf("expected 1 event, got %d", len(emitted))
		}
		ev, ok := emitted[0].(*oauthdomain.PARStored)
		if !ok {
			t.Fatalf("expected PARStored, got %T", emitted[0])
		}
		if ev.ClientID != "client-1" || ev.RequestURI != res.RequestURI {
			t.Errorf("mismatched event content: %+v", ev)
		}

		// 保存されていることの検証
		saved, err := parStore.Consume(ctx, res.RequestURI, now)
		if err != nil {
			t.Fatal(err)
		}
		if saved.ClientID != "client-1" {
			t.Errorf("expected ClientID 'client-1', got %q", saved.ClientID)
		}
	})

	t.Run("ClientNotFound", func(t *testing.T) {
		in := PARInput{
			ClientID: "client-none",
		}
		_, err := PushAuthorizationRequest(ctx, deps, in, now)
		var oerr *OAuthError
		if !errors.As(err, &oerr) || oerr.Code != "invalid_client" {
			t.Errorf("expected invalid_client error, got %v", err)
		}
	})

	t.Run("AuthorizationDetailsParseError", func(t *testing.T) {
		in := PARInput{
			ClientID: "client-1",
			Parameters: map[string]string{
				"authorization_details": "not-valid-json",
			},
		}
		_, err := PushAuthorizationRequest(ctx, deps, in, now)
		if err == nil {
			t.Error("expected error for invalid JSON details, got nil")
		}
	})

	t.Run("AuthorizationDetailsValidationError", func(t *testing.T) {
		// タイプ登録なしで details を検証させると失敗する
		in := PARInput{
			ClientID: "client-1",
			Parameters: map[string]string{
				"authorization_details": `[{"type":"payment","actions":["read"]}]`,
			},
		}
		_, err := PushAuthorizationRequest(ctx, deps, in, now)
		if err == nil {
			t.Error("expected validation error for unregistered type, got nil")
		}
	})

	t.Run("ZeroTimeHandling", func(t *testing.T) {
		in := PARInput{
			ClientID: "client-1",
		}
		_, err := PushAuthorizationRequest(ctx, deps, in, time.Time{})
		if err != nil {
			t.Fatal(err)
		}
	})
}

// 保存してから拒否する実装と区別するため、事象が出ないことまで読む。
//
//spec:covers RFC9126-PAR-REQUEST-URI: request_uri を含む PAR の要求を invalid_request で拒否し、PARStored を出さない。
func TestPushAuthorizationRequestRejectsARequestURI(t *testing.T) {
	clientRepo := pgstore.NewClientRepository(t)
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		TenantID: tenancydomain.DefaultTenantID, ClientID: "client-1",
		RedirectURIs:  []string{"https://example.com/cb"},
		GrantTypes:    []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode},
	})
	var emitted []spec.DomainEvent
	deps := PARDeps{
		ClientRepo: clientRepo, Store: pgstore.NewPARStore(t),
		AuthzDetailTypeRepo: oauth2memory.NewAuthorizationDetailTypeRepository(),
		Emit:                func(e spec.DomainEvent) { emitted = append(emitted, e) },
	}
	_, err := PushAuthorizationRequest(tenantContext(), deps, PARInput{
		ClientID: "client-1",
		Parameters: map[string]string{
			"response_type": "code", "scope": "openid",
			"request_uri": "urn:ietf:params:oauth:request_uri:earlier",
		},
	}, time.Now().UTC())
	var oauthErr *OAuthError
	if !errors.As(err, &oauthErr) || oauthErr.Code != "invalid_request" {
		t.Fatalf("err = %v, want invalid_request", err)
	}
	if len(emitted) != 0 {
		t.Fatalf("拒否した要求で事象が出た: %v", emitted)
	}
}
