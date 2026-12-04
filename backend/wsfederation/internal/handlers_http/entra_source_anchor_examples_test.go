package handlers_http_test

// Entra の sourceAnchor が、重ならず利用者が書き換えられない値として使われることを、構成と発行と
// RP の登録の HTTP の応答で観測する。

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/ambi/idmagic/backend/idmanagement"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	httpadapter "github.com/ambi/idmagic/backend/shared/http/server_http"
	"github.com/ambi/idmagic/backend/sourcing"
	scimports "github.com/ambi/idmagic/backend/sourcing/scim/ports"
	"github.com/ambi/idmagic/backend/tenancy"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
)

type sourceAnchorProblem struct {
	Type            string   `json:"type"`
	Status          int      `json:"status"`
	UserCount       int      `json:"user_count"`
	SampleUsernames []string `json:"sample_usernames"`
}

func decodeSourceAnchorProblem(t *testing.T, body []byte) sourceAnchorProblem {
	t.Helper()
	var p sourceAnchorProblem
	if err := json.Unmarshal(body, &p); err != nil {
		t.Fatalf("problem body: %v: %s", err, body)
	}
	return p
}

//spec:covers REQ-WSFEDERATION-002: sourceAnchor の属性が unique でないか editable_by_user になったテナントでは、Entra の RP への受動的な発行を 500 で拒否し、トークンを発行しないこと。
//spec:covers REQ-WSFEDERATION-004: sourceAnchor の属性が unique でないか editable_by_user になったテナントでは、Entra の RP への RST を 500 で拒否し、トークンを発行しないこと。
func TestEntraIssuanceRefusesAnUnprotectedSourceAnchor(t *testing.T) {
	editable := protectedSourceAnchor()
	editable.EditableByUser = true
	notUnique := protectedSourceAnchor()
	notUnique.Unique = false
	for name, def := range map[string]userdomain.UserAttributeDef{"editable by the user": editable, "not unique": notUnique} {
		t.Run(name, func(t *testing.T) {
			s := newEntraServerWith(t, protectedSourceAnchor(), entraAlice)
			if rec := configureEntra(s.e, `{"domain":"contoso.com","source_anchor_attribute":"object_guid"}`); rec.Code != http.StatusCreated {
				t.Fatalf("configure status=%d body=%s", rec.Code, rec.Body.String())
			}
			s.schema(def)
			*s.events = nil
			s.actAs(entraAlice.id)

			passive := get(s.e, entraPassivePath+"?wa=wsignin1.0&wtrealm="+entraRealm)
			if passive.Code != http.StatusInternalServerError || !hasEvent(*s.events, "WsFedSignInRejected") {
				t.Fatalf("passive status=%d body=%s, want 500 and WsFedSignInRejected", passive.Code, passive.Body.String())
			}
			assertNoPassiveTokenIssued(t, passive, *s.events)
			active := postWsTrustSOAPTo(s.e, defaultRealmPath(entraPassivePath+"/trust/usernamemixed"), entraRST(t, "urn:uuid:unprotected-"+name, entraAlice.upn))
			if active.Code != http.StatusInternalServerError || !hasEvent(*s.events, "WsTrustTokenRejected") {
				t.Fatalf("active status=%d body=%s, want 500 and WsTrustTokenRejected", active.Code, active.Body.String())
			}
			assertNoWsTrustTokenIssued(t, active, *s.events, 0)
		})
	}
}

//spec:covers REQ-WSFEDERATION-001: Entra の構成が、UPN がフェデレーションするドメインの User だけの sourceAnchor の値を確かめ、属性の定義と値の問題をそれぞれの type の 422 で拒否し、値の問題では件数と先頭のユーザー名を返し、RP を変えないこと。
//verify:operation ConfigureEntraFederation: sourceAnchor の属性の定義と値の 422 の Problem Details、件数と先頭のユーザー名、RP が作られないこと
func TestEntraConfigurationChecksOnlyTheFederatedUsers(t *testing.T) {
	const contoso = `{"domain":"contoso.com","source_anchor_attribute":"object_guid"}`
	assertNotConfigured := func(t *testing.T, s entraServer) {
		t.Helper()
		if rp := entraRelyingParty(t, s); rp == nil || len(rp.Profile.Domains) != 0 {
			t.Fatalf("refused configuration added a domain: %+v", rp)
		}
	}

	t.Run("users outside the federated domains are not checked", func(t *testing.T) {
		// 管理者（admin@local.example）は sourceAnchor を持たないが、contoso.com の利用者ではない。
		s := newEntraServerWith(t, protectedSourceAnchor(), entraAlice, entraEve)
		if rec := configureEntra(s.e, contoso); rec.Code != http.StatusCreated {
			t.Fatalf("status=%d body=%s, want 201", rec.Code, rec.Body.String())
		}
	})

	t.Run("missing values of federated users", func(t *testing.T) {
		s := newEntraServerWith(t, protectedSourceAnchor(), entraAlice,
			entraUser{"bob-1", "bob@contoso.com", ""}, entraUser{"ann-1", "ann@corp.contoso.com", ""})
		rec := configureEntra(s.e, contoso)
		p := decodeSourceAnchorProblem(t, rec.Body.Bytes())
		if rec.Code != http.StatusUnprocessableEntity || p.Type != "urn:idmagic:error:source_anchor_missing" ||
			p.UserCount != 2 || !slices.Equal(p.SampleUsernames, []string{"ann@corp.contoso.com", "bob@contoso.com"}) {
			t.Fatalf("status=%d problem=%+v, want 422 source_anchor_missing for ann and bob", rec.Code, p)
		}
		assertNotConfigured(t, s)
	})

	t.Run("values that cannot be an ImmutableID", func(t *testing.T) {
		s := newEntraServerWith(t, protectedSourceAnchor(), entraAlice, entraUser{"bob-1", "bob@contoso.com", "bob@corp"})
		rec := configureEntra(s.e, contoso)
		p := decodeSourceAnchorProblem(t, rec.Body.Bytes())
		if rec.Code != http.StatusUnprocessableEntity || p.Type != "urn:idmagic:error:source_anchor_invalid" ||
			p.UserCount != 1 || !slices.Equal(p.SampleUsernames, []string{"bob@contoso.com"}) {
			t.Fatalf("status=%d problem=%+v, want 422 source_anchor_invalid for bob", rec.Code, p)
		}
		assertNotConfigured(t, s)
	})

	editable := protectedSourceAnchor()
	editable.EditableByUser = true
	notUnique := protectedSourceAnchor()
	notUnique.Unique = false
	for code, def := range map[string]userdomain.UserAttributeDef{"source_anchor_editable": editable, "source_anchor_not_unique": notUnique} {
		t.Run(code, func(t *testing.T) {
			s := newEntraServerWith(t, def, entraAlice)
			rec := configureEntra(s.e, contoso)
			if p := decodeSourceAnchorProblem(t, rec.Body.Bytes()); rec.Code != http.StatusUnprocessableEntity || p.Type != "urn:idmagic:error:"+code {
				t.Fatalf("status=%d problem=%+v, want 422 %s", rec.Code, p, code)
			}
			assertNotConfigured(t, s)
		})
	}
}

// 取り込み元でない User とフェデレーションするドメインの User を数えず、該当者がいなければ unfederated_source_users を省くこと。
//
//spec:covers REQ-WSFEDERATION-001: Entra の構成が、取り込み元の管理下の User のうち UPN がフェデレーションするドメインに属さない User の数と先頭のユーザー名を返して構成を成功させ、
//verify:operation ConfigureEntraFederation: unfederated_source_users の件数とユーザー名の順の先頭、該当者がいないときに省くこと
func TestEntraConfigurationReportsUnfederatedSourceUsers(t *testing.T) {
	frank := entraUser{"frank-1", "frank", ""}
	grace := entraUser{"grace-1", "grace@corp.local", ""}
	sourced := func(userIDs ...string) func(*httpadapter.Deps) {
		return func(d *httpadapter.Deps) {
			module := sourcing.NewMemoryModule()
			for _, id := range userIDs {
				if err := module.ScimRepo.SaveUserRef(t.Context(), &scimports.ScimUserRef{TenantID: tenancydomain.DefaultTenantID, ScimID: "scim-" + id, UserID: id}); err != nil {
					t.Fatal(err)
				}
			}
			// 組み立て地点は、Sourcing を配線すると取り込みの書き込みも組み立てる。
			d.Sourcing = module
			d.GroupRepo = idmanagement.NewMemoryModule().GroupRepo
			d.Tenancy.QuotaRepo = tenancy.NewMemoryModule().QuotaRepo
		}
	}
	type unfederated struct {
		UserCount       int      `json:"user_count"`
		SampleUsernames []string `json:"sample_usernames"`
	}
	decode := func(t *testing.T, rec *httptest.ResponseRecorder) *unfederated {
		t.Helper()
		if rec.Code != http.StatusCreated {
			t.Fatalf("status=%d body=%s, want 201", rec.Code, rec.Body.String())
		}
		var body struct {
			Unfederated *unfederated `json:"unfederated_source_users"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		return body.Unfederated
	}
	const contoso = `{"domain":"contoso.com","source_anchor_attribute":"object_guid"}`

	s := newEntraServerConfigured(t, protectedSourceAnchor(), sourced(entraAlice.id, grace.id, frank.id), entraAlice, entraEve, frank, grace)
	got := decode(t, configureEntra(s.e, contoso))
	if got == nil || got.UserCount != 2 || !slices.Equal(got.SampleUsernames, []string{"frank", "grace@corp.local"}) {
		t.Fatalf("unfederated_source_users = %+v, want frank and grace", got)
	}

	s = newEntraServerConfigured(t, protectedSourceAnchor(), sourced(entraAlice.id), entraAlice, entraEve, frank)
	if got := decode(t, configureEntra(s.e, contoso)); got != nil {
		t.Fatalf("unfederated_source_users = %+v, want it omitted", got)
	}
}

//spec:covers REQ-WSFEDERATION-001: `wtrealm` を `urn:federation:MicrosoftOnline` とする RP の登録を 400 と invalid_request で拒否し、Microsoft 365 のアプリの連携を残すこと。
//verify:operation RegisterWsFedRelyingParty: Entra の realm の登録への 400 invalid_request の Problem Details と、Entra の連携が残ること
func TestRegisterWsFedRelyingPartyRefusesTheEntraRealm(t *testing.T) {
	e, _, _ := newEntraServer(t)
	rec := doJSON(e, http.MethodPost, "/api/admin/v1/wsfed/relying-parties", `{"wtrealm":"`+entraRealm+`","reply_urls":["https://login.microsoftonline.com/login.srf"],`+
		`"claim_policy":{"name_id":{"format":"urn:oasis:names:tc:SAML:2.0:nameid-format:persistent","source_attribute":"user_id"}}}`)
	if p := decodeSourceAnchorProblem(t, rec.Body.Bytes()); rec.Code != http.StatusBadRequest || p.Type != "urn:idmagic:error:invalid_request" {
		t.Fatalf("status=%d body=%s, want 400 invalid_request", rec.Code, rec.Body.String())
	}
	if list := get(e, "/api/admin/v1/wsfed/relying-parties").Body.String(); !strings.Contains(list, `"entra_profile"`) {
		t.Fatalf("the Entra profile was replaced: %s", list)
	}
}
