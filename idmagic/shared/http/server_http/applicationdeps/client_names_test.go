package applicationdeps

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"

	"github.com/ambi/idmagic/idmagic/oauth2"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
)

type faultyClientNames struct {
	clientports.OAuth2ClientRepository
	err error
}

func (r faultyClientNames) FindByID(context.Context, string, string) (*oauthdomain.OAuth2Client, error) {
	return nil, r.err
}

func TestClientNamesPreserveMissingValuesAndErrors(t *testing.T) {
	ctx := context.Background()
	repo := oauth2.NewPostgresModule(rows.Isolated(t)).ClientRepo
	tenantID := rows.ID("tenant-a")
	if NewClientNames(nil) != nil {
		t.Fatal("nil repository must leave the optional name query unwired")
	}
	if name, err := NewClientNames(repo).FindClientName(ctx, tenantID, "missing"); name != nil || err != nil {
		t.Fatalf("missing name=%v err=%v", name, err)
	}
	failure := errors.New("read failed")
	if _, err := NewClientNames(faultyClientNames{err: failure}).FindClientName(ctx, tenantID, "client"); !errors.Is(err, failure) {
		t.Fatalf("name error=%v", err)
	}
	if err := repo.Create(ctx, &oauthdomain.OAuth2Client{FapiProfile: oauthdomain.FapiNone, IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), TenantID: tenantID, ClientID: "client", ClientType: spec.ClientPublic, TokenEndpointAuthMethod: oauthdomain.AuthMethodNone, GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode}, RedirectURIs: []string{"https://rp.example/callback"}, ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode}}); err != nil {
		t.Fatal(err)
	}
	if name, err := NewClientNames(repo).FindClientName(ctx, tenantID, "client"); name != nil || err != nil {
		t.Fatalf("unset name=%v err=%v", name, err)
	}
	name := "Payroll"
	if err := testing_oauth2.PutClient(ctx, repo, &oauthdomain.OAuth2Client{FapiProfile: oauthdomain.FapiNone, IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(), TenantID: tenantID, ClientID: "client", ClientType: spec.ClientPublic, TokenEndpointAuthMethod: oauthdomain.AuthMethodNone, GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode}, RedirectURIs: []string{"https://rp.example/callback"}, ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode}, ClientName: &name}); err != nil {
		t.Fatal(err)
	}
	gotName, err := NewClientNames(repo).FindClientName(ctx, tenantID, "client")
	if err != nil || gotName == nil || *gotName != name {
		t.Fatalf("name=%v err=%v", gotName, err)
	}
	*gotName = "changed"
	stored, _ := repo.FindByID(ctx, tenantID, "client")
	if *stored.ClientName != name {
		t.Fatal("query result aliased the stored name")
	}
}

func TestMain(m *testing.M) { os.Exit(pgtest.Main(m)) }
