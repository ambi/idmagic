package cimd_http

import (
	"context"
	"errors"
	"testing"

	clientdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/client/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

type stubFetcher struct {
	client *clientdomain.OAuth2Client
	err    error
	calls  int
}

func (f *stubFetcher) Fetch(_ context.Context, _ string) (*clientdomain.OAuth2Client, error) {
	f.calls++
	return f.client, f.err
}

func TestClientRepositoryWithCIMD_RegisteredClientTakesPriorityOverFetch(t *testing.T) {
	repo := pgstore.NewClientRepository(t)
	repo.Seed(&clientdomain.OAuth2Client{
		TenantID: pgstore.DefaultTenant, ClientID: "registered-client",
		GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode},
	})
	fetcher := &stubFetcher{}
	decorated := &ClientRepositoryWithCIMD{OAuth2ClientRepository: repo, Fetcher: fetcher}

	client, err := decorated.FindByID(t.Context(), pgstore.DefaultTenant, "registered-client")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client == nil || client.ClientID != "registered-client" {
		t.Fatalf("expected registered client, got %+v", client)
	}
	if fetcher.calls != 0 {
		t.Errorf("fetcher called %d times, want 0 (repo hit should short-circuit)", fetcher.calls)
	}
}

func TestClientRepositoryWithCIMD_NonURLUnknownClientIDReturnsNotFoundWithoutFetch(t *testing.T) {
	repo := pgstore.NewClientRepository(t)
	fetcher := &stubFetcher{}
	decorated := &ClientRepositoryWithCIMD{OAuth2ClientRepository: repo, Fetcher: fetcher}

	client, err := decorated.FindByID(t.Context(), pgstore.DefaultTenant, "unknown-opaque-id")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client != nil {
		t.Errorf("expected nil client for unknown opaque client_id, got %+v", client)
	}
	if fetcher.calls != 0 {
		t.Errorf("fetcher called %d times, want 0 (not URL-shaped)", fetcher.calls)
	}
}

//spec:covers REQ-OAUTH2-118: 許可のない URL は取得せず、未知の client_id として拒否のイベントを発行すること
func TestClientRepositoryWithCIMD_UnallowedURLIsRejectedWithoutFetch(t *testing.T) {
	repo := pgstore.NewClientRepository(t)
	const url = "https://app.example.com/oauth/client-metadata.json"
	fetcher := &stubFetcher{client: &clientdomain.OAuth2Client{ClientID: url}}
	var emitted []spec.DomainEvent
	decorated := &ClientRepositoryWithCIMD{
		OAuth2ClientRepository: repo, Fetcher: fetcher,
		Emit: func(e spec.DomainEvent) { emitted = append(emitted, e) },
	}

	client, err := decorated.FindByID(t.Context(), pgstore.DefaultTenant, url)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client != nil {
		t.Fatalf("expected an unallowed metadata document URL to be unknown, got %+v", client)
	}
	if fetcher.calls != 0 {
		t.Errorf("fetcher called %d times, want 0 (no fetch without an allowance)", fetcher.calls)
	}
	if len(emitted) != 1 {
		t.Fatalf("expected 1 emitted event, got %d", len(emitted))
	}
	if _, ok := emitted[0].(*clientdomain.ClientIdMetadataDocumentRejected); !ok {
		t.Errorf("expected ClientIdMetadataDocumentRejected, got %T", emitted[0])
	}
}

//spec:covers REQ-OAUTH2-118: 許可した URL は文書から解決し、スコープの上限とアプリケーションを許可の行から得ること
func TestClientRepositoryWithCIMD_AllowedURLResolvesDocumentUnderAdministratorScope(t *testing.T) {
	repo := pgstore.NewClientRepository(t)
	const url = "https://app.example.com/oauth/client-metadata.json"
	repo.Seed(&clientdomain.OAuth2Client{
		TenantID: pgstore.ID("tenant-a"), ClientID: url, MetadataDocument: true,
		Scope: "mcp offline_access", ApplicationID: pgstore.ID("app-1"),
	})
	resolved := &clientdomain.OAuth2Client{
		ClientID: url, Scope: "openid admin:users",
		RedirectURIs: []string{"http://localhost/callback"},
		GrantTypes:   []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken},
	}
	fetcher := &stubFetcher{client: resolved}
	var emitted []spec.DomainEvent
	decorated := &ClientRepositoryWithCIMD{
		OAuth2ClientRepository: repo, Fetcher: fetcher,
		Emit: func(e spec.DomainEvent) { emitted = append(emitted, e) },
	}

	client, err := decorated.FindByID(t.Context(), pgstore.ID("tenant-a"), url)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if client == nil {
		t.Fatal("expected the allowed metadata document to resolve")
	}
	if client.Scope != "mcp offline_access" {
		t.Errorf("Scope = %q, want the administrator's ceiling, not the document's", client.Scope)
	}
	if client.ApplicationID != pgstore.ID("app-1") || client.TenantID != pgstore.ID("tenant-a") || !client.MetadataDocument {
		t.Errorf("ApplicationID=%q TenantID=%q MetadataDocument=%v, want the allowance's values",
			client.ApplicationID, client.TenantID, client.MetadataDocument)
	}
	if len(client.RedirectURIs) != 1 || client.RedirectURIs[0] != "http://localhost/callback" {
		t.Errorf("RedirectURIs = %v, want the document's", client.RedirectURIs)
	}
	if resolved.Scope != "openid admin:users" {
		t.Errorf("the fetcher's (cached) client was mutated: Scope = %q", resolved.Scope)
	}
	if fetcher.calls != 1 {
		t.Errorf("fetcher called %d times, want 1", fetcher.calls)
	}
	if len(emitted) != 1 {
		t.Fatalf("expected 1 emitted event, got %d", len(emitted))
	}
	if _, ok := emitted[0].(*clientdomain.ClientIdMetadataDocumentResolved); !ok {
		t.Errorf("expected ClientIdMetadataDocumentResolved, got %T", emitted[0])
	}
}

func TestClientRepositoryWithCIMD_FetchFailureIsTreatedAsNotFound(t *testing.T) {
	repo := pgstore.NewClientRepository(t)
	const url = "https://app.example.com/oauth/client-metadata.json"
	repo.Seed(&clientdomain.OAuth2Client{TenantID: pgstore.DefaultTenant, ClientID: url, ApplicationID: pgstore.ID("allowed-application"), MetadataDocument: true, Scope: "mcp"})
	fetcher := &stubFetcher{err: errors.New("fetch client id metadata document: status 404")}
	var emitted []spec.DomainEvent
	decorated := &ClientRepositoryWithCIMD{
		OAuth2ClientRepository: repo, Fetcher: fetcher,
		Emit: func(e spec.DomainEvent) { emitted = append(emitted, e) },
	}

	client, err := decorated.FindByID(t.Context(), pgstore.DefaultTenant, url)
	if err != nil {
		t.Fatalf("expected fetch failure to surface as not-found (nil, nil), got error: %v", err)
	}
	if client != nil {
		t.Errorf("expected nil client on fetch failure, got %+v", client)
	}
	if len(emitted) != 1 {
		t.Fatalf("expected 1 emitted event, got %d", len(emitted))
	}
	if _, ok := emitted[0].(*clientdomain.ClientIdMetadataDocumentRejected); !ok {
		t.Errorf("expected ClientIdMetadataDocumentRejected, got %T", emitted[0])
	}
}

func TestClientRepositoryWithCIMD_EmbeddedMethodsDelegateUnchanged(t *testing.T) {
	repo := pgstore.NewClientRepository(t)
	repo.Seed(&clientdomain.OAuth2Client{TenantID: pgstore.DefaultTenant, ClientID: "c1"})
	decorated := &ClientRepositoryWithCIMD{OAuth2ClientRepository: repo, Fetcher: &stubFetcher{}}

	all, err := decorated.FindAll(t.Context(), pgstore.DefaultTenant)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(all) != 1 || all[0].ClientID != "c1" {
		t.Errorf("FindAll = %+v, want the seeded registered client via passthrough", all)
	}
}
