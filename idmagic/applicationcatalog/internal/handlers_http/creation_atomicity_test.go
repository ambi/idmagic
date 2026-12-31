package handlers_http_test

import (
	"net/http"
	"testing"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// catalogRecords は、アプリケーションの作成が一緒に確定しなければならない記録の件数である。
type catalogRecords struct {
	applications, clients, secrets, serviceProviders, relyingParties int
	applicationUsage, clientUsage                                    int
}

func readCatalogRecords(t *testing.T, quotas tenantports.QuotaRepository) catalogRecords {
	t.Helper()
	var got catalogRecords
	//sql:raw 複数のモジュールの表に残った行を、所有者の公開操作を通さずに数える。
	if err := rows.Isolated(t).QueryRow(t.Context(), `SELECT
		(SELECT count(*) FROM applications), (SELECT count(*) FROM oauth2_clients), (SELECT count(*) FROM oauth2_client_secrets),
		(SELECT count(*) FROM saml_service_providers), (SELECT count(*) FROM wsfed_relying_parties)`,
	).Scan(&got.applications, &got.clients, &got.secrets, &got.serviceProviders, &got.relyingParties); err != nil {
		t.Fatal(err)
	}
	usage, err := quotas.GetUsage(t.Context(), tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	got.applicationUsage, got.clientUsage = usage.Applications, usage.OAuth2Clients
	return got
}

//spec:covers REQ-APPLICATION-007, REQ-APPLICATION-021: アプリケーションの記録を保存できなければ、プロトコル設定、シークレット、使用量のどれも残さず、イベントも発行せず、同じ要求のやり直しで作れること。
func TestApplicationIsCreatedTogetherWithItsProtocolConfiguration(t *testing.T) {
	const collection = "/api/admin/v1/applications"
	client := catalogRecords{applications: 1, clients: 1, applicationUsage: 1, clientUsage: 1}
	clientWithSecret := client
	clientWithSecret.secrets = 1
	serviceProvider := catalogRecords{applications: 1, serviceProviders: 1, applicationUsage: 1}
	relyingParty := catalogRecords{applications: 1, relyingParties: 1, applicationUsage: 1}
	for _, tc := range []struct {
		name    string
		path    string
		body    map[string]any
		refused string
		want    catalogRecords
	}{
		{"oidc", collection, map[string]any{
			"name": "App", "type": "oidc", "redirect_uris": []string{"https://rp.example/callback"},
		}, "applications", clientWithSecret},
		{"oidc without its secret", collection, map[string]any{
			"name": "App", "type": "oidc", "redirect_uris": []string{"https://rp.example/callback"},
		}, "oauth2_client_secrets", clientWithSecret},
		{"client id metadata document", collection, map[string]any{
			"name": "App", "type": "oidc", "client_id_metadata_document": "https://client.example/oauth/client.json",
		}, "applications", client},
		{"service", collection, map[string]any{"name": "App", "type": "service"}, "applications", clientWithSecret},
		{"saml", collection, map[string]any{
			"name": "App", "type": "saml", "entity_id": "https://sp.example", "acs_urls": []string{"https://sp.example/acs"},
		}, "applications", serviceProvider},
		{"wsfed", collection, map[string]any{
			"name": "App", "type": "wsfed", "wtrealm": "urn:rp", "reply_urls": []string{"https://rp.example/wsfed"},
		}, "applications", relyingParty},
		{"template", collection + "/from-template", map[string]any{
			"template_id": "github-enterprise-cloud-organization", "inputs": map[string]string{"organization": "octo-org"},
		}, "applications", serviceProvider},
	} {
		t.Run(tc.name, func(t *testing.T) {
			quotas := quotaRepository(t)
			f := newSecretExampleFixtureWithQuota(t, quotas)

			restore := rows.RefuseWrites(t, rows.Isolated(t), "INSERT", tc.refused)
			if failed := adminJSON(t, f.e, http.MethodPost, tc.path, f.csrf, f.cookie, tc.body); failed.Code != http.StatusInternalServerError {
				t.Fatalf("status=%d body=%s, want 500", failed.Code, failed.Body.String())
			}
			if got := readCatalogRecords(t, quotas); got != (catalogRecords{}) {
				t.Fatalf("records after the failure = %+v, want none", got)
			}
			if len(*f.events) != 0 {
				t.Fatalf("events after the failure = %v, want none", f.eventTypes())
			}

			restore()
			if created := adminJSON(t, f.e, http.MethodPost, tc.path, f.csrf, f.cookie, tc.body); created.Code != http.StatusCreated {
				t.Fatalf("retry status=%d body=%s, want 201", created.Code, created.Body.String())
			}
			if got := readCatalogRecords(t, quotas); got != tc.want {
				t.Fatalf("records after the retry = %+v, want %+v", got, tc.want)
			}
			if f.countEvents("ApplicationCreated") != 1 {
				t.Fatalf("events after the retry = %v, want one ApplicationCreated", f.eventTypes())
			}
		})
	}
}
