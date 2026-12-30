// Package testing_contract defines the shared OAuth2 client repository contract.
// 約束ごとに関数を分け、頼るユースケースの判定と支える要件を各関数の注記に書く。
package testing_contract

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
)

// Fixture の TenantID と OtherTenantID は存在するテナントである。NewID はクライアントとシークレットの ID に使う UUID を返す。
type Fixture struct {
	Repository    clientports.OAuth2ClientRepository
	TenantID      string
	OtherTenantID string
	Now           time.Time
	NewID         func() string
}

type NewFixture func(t *testing.T) Fixture

func Run(t *testing.T, newFixture NewFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, Fixture)
	}{
		{"往復", roundTrip},
		{"同じ CIMD URL をテナントごとに登録", metadataDocumentIsolation},
		{"テナントの分離", tenantIsolation},
		{"更新", update},
		{"Agent の束縛先の照会", lookupBindable},
		{"一覧のページ", listPages},
		{"シークレットの資格情報", secretCredentials},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

func client(f Fixture) *oauthdomain.OAuth2Client {
	return &oauthdomain.OAuth2Client{
		TenantID: f.TenantID, ClientID: f.NewID(), ClientType: spec.ClientConfidential,
		RedirectURIs: []string{"https://client.example/cb"}, GrantTypes: []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes: []spec.ResponseType{spec.ResponseTypeCode}, TokenEndpointAuthMethod: oauthdomain.AuthMethodClientSecretBasic,
		Scope: "openid", IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, FapiProfile: oauthdomain.FapiNone,
		CreatedAt: f.Now, UpdatedAt: f.Now,
	}
}

func save(t *testing.T, f Fixture, c *oauthdomain.OAuth2Client) {
	t.Helper()
	if err := f.Repository.Create(context.Background(), c); err != nil {
		t.Fatalf("Save: %v", err)
	}
}

func find(t *testing.T, f Fixture, tenantID, clientID string) *oauthdomain.OAuth2Client {
	t.Helper()
	got, err := f.Repository.FindByID(context.Background(), tenantID, clientID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	return got
}

// roundTrip は、保存したクライアントのすべての設定を読み戻すことを確かめる。認可、トークン、ログアウトの各エンドポイントは
// 読み出したクライアントの登録値で要求を検証する。
//
//spec:covers REQ-OAUTH2-035: 保存したクライアントの登録値をすべて ID と一覧のどちらからも読み戻すこと。
func roundTrip(t *testing.T, f Fixture) {
	t.Helper()
	name, hash, jwksURI, dn := "Contract client", "secret-hash", "https://client.example/jwks", "CN=client"
	back, front := "https://client.example/backchannel", "https://client.example/frontchannel"
	full := client(f)
	full.ClientSecretHash, full.ClientName, full.JwksURI, full.TlsClientAuthSubjectDN = &hash, &name, &jwksURI, &dn
	full.GrantTypes = []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken}
	full.Scope, full.JWKS = "openid profile", map[string]any{"keys": []any{map[string]any{"kty": "EC", "kid": "k1"}}}
	full.RequirePushedAuthorizationRequests, full.RequirePKCE, full.DpopBoundAccessTokens = true, true, true
	// FAPI 2.0 の検証を通すため、鍵による認証方式にする。
	full.FapiProfile, full.FirstParty, full.TokenEndpointAuthMethod = oauthdomain.FapiSecurityProfileV2, true, oauthdomain.AuthMethodPrivateKeyJwt
	full.BackChannelLogoutURI, full.BackChannelLogoutSessionRequired = &back, true
	full.FrontChannelLogoutURI, full.FrontChannelLogoutSessionRequired = &front, true
	full.PostLogoutRedirectURIs = []string{"https://client.example/bye"}
	full.McpEntitlementResourceIDs = []string{"resource-a", "resource-b"}
	full.UpdatedAt = f.Now.Add(time.Minute)
	full.ClaimPolicy = &claimdomain.ClaimMappingPolicy{
		NameID: claimdomain.NameIdConfiguration{Format: "persistent", SourceAttribute: "sub"},
		Rules:  []claimdomain.ClaimMappingRule{{ClaimType: "dept", Source: "attribute", SourceKey: "department", FixedValue: "x", Required: true}},
	}
	applicationID := testing_roundtrip.Except("ApplicationID", "保存は書かず、Application への結び付けは Application の作成が同じトランザクションで書く")
	metadataDocument := testing_roundtrip.Except("MetadataDocument", "CIMD は別の共有契約が同じ URL の保存と読み戻しを確かめる")
	testing_roundtrip.RequireFullyPopulated(t, *full, applicationID, metadataDocument)
	save(t, f, full)
	got := find(t, f, f.TenantID, full.ClientID)
	if got == nil {
		t.Fatal("保存したクライアントを読めない")
	}
	testing_roundtrip.AssertEqual(t, *full, *got, applicationID)
	all, err := f.Repository.FindAll(context.Background(), f.TenantID)
	if err != nil {
		t.Fatalf("FindAll: %v", err)
	}
	index := slices.IndexFunc(all, func(c *oauthdomain.OAuth2Client) bool { return c.ClientID == full.ClientID })
	if index < 0 {
		t.Fatalf("FindAll にクライアントがない: %+v", all)
	}
	testing_roundtrip.AssertEqual(t, *full, *all[index], applicationID)
	testing_invariants.RequireRejected(t, *full, func(c *oauthdomain.OAuth2Client) error { return f.Repository.Create(context.Background(), c) }, func() (*oauthdomain.OAuth2Client, error) { return find(t, f, f.TenantID, full.ClientID), nil })
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Repository.Update(context.Background(), f.TenantID, full.ClientID, func(current *oauthdomain.OAuth2Client) (*oauthdomain.OAuth2Client, error) {
			during()
			return current, nil
		})
		return err
	})
	recreated := *full
	recreated.ClientName = new("Recreated client")
	testing_invariants.RequireCreateKeepsExisting(t, &recreated, func(c *oauthdomain.OAuth2Client) error { return f.Repository.Create(context.Background(), c) }, func() (*oauthdomain.OAuth2Client, error) { return find(t, f, f.TenantID, full.ClientID), nil })
}

//spec:covers REQ-OAUTH2-118, REQ-APPLICATION-007: 同じ URL の許可とスコープ上限はテナントごとに独立している。
func metadataDocumentIsolation(t *testing.T, f Fixture) {
	t.Helper()
	const url = "https://client.example/oauth/metadata.json"
	for _, tenant := range []string{f.TenantID, f.OtherTenantID} {
		c := &oauthdomain.OAuth2Client{
			TenantID: tenant, ClientID: url, MetadataDocument: true, Scope: "openid " + tenant,
			ClientType: spec.ClientPublic, TokenEndpointAuthMethod: oauthdomain.AuthMethodNone,
			IDTokenSignedResponseAlg: signingdomain.SigAlgPS256, FapiProfile: oauthdomain.FapiNone,
			CreatedAt: f.Now, UpdatedAt: f.Now,
		}
		if err := f.Repository.InsertClientMetadataDocument(t.Context(), c); err != nil {
			t.Fatal(err)
		}
		if err := f.Repository.InsertClientMetadataDocument(t.Context(), c); !errors.Is(err, clientports.ErrClientAlreadyRegistered) {
			t.Fatalf("duplicate error=%v", err)
		}
		testing_invariants.RequireRejected(t, *c, func(c *oauthdomain.OAuth2Client) error {
			return f.Repository.InsertClientMetadataDocument(t.Context(), c)
		}, func() (*oauthdomain.OAuth2Client, error) { return find(t, f, tenant, url), nil })
		recreated := *c
		recreated.ClientName = new("Recreated client")
		testing_invariants.RequireCreateKeepsExisting(t, &recreated, func(c *oauthdomain.OAuth2Client) error {
			return f.Repository.InsertClientMetadataDocument(t.Context(), c)
		}, func() (*oauthdomain.OAuth2Client, error) { return find(t, f, tenant, url), nil })
	}
	for _, tenant := range []string{f.TenantID, f.OtherTenantID} {
		got := find(t, f, tenant, url)
		if got == nil || !got.MetadataDocument || got.Scope != "openid "+tenant || len(got.RedirectURIs) != 0 || got.ClientSecretHash != nil {
			t.Fatalf("tenant=%s client=%+v", tenant, got)
		}
	}
}

// tenantIsolation は、別のテナントを指定した参照、更新、削除がクライアントに届かないことを確かめる。管理 API と
// トークンエンドポイントは要求のテナントだけをリポジトリへ渡す。
//
//spec:covers REQ-OAUTH2-035: 管理者が扱えるのは所属テナントのクライアントだけで、別のテナントを指定した参照、更新、削除はクライアントに届かないこと。
func tenantIsolation(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	c := client(f)
	save(t, f, c)
	if got := find(t, f, f.OtherTenantID, c.ClientID); got != nil {
		t.Fatalf("別のテナントの FindByID = %+v", got)
	}
	if exists, _, err := f.Repository.LookupBindableClient(ctx, f.OtherTenantID, c.ClientID); err != nil || exists {
		t.Fatalf("別のテナントの LookupBindableClient = (%v, %v)", exists, err)
	}
	if _, err := f.Repository.Update(ctx, f.OtherTenantID, c.ClientID, func(current *oauthdomain.OAuth2Client) (*oauthdomain.OAuth2Client, error) {
		if current != nil {
			t.Errorf("別のテナントの Update に現在の値 %+v が渡った", current)
		}
		return nil, errNoChange
	}); !errors.Is(err, errNoChange) {
		t.Fatalf("別のテナントの Update: %v", err)
	}
	if err := f.Repository.Delete(ctx, f.OtherTenantID, c.ClientID); err != nil {
		t.Fatalf("別のテナントの Delete: %v", err)
	}
	if got := find(t, f, f.TenantID, c.ClientID); got == nil {
		t.Fatal("別のテナントの Delete でクライアントが消えた")
	}
	all, err := f.Repository.FindAll(ctx, f.OtherTenantID)
	if err != nil {
		t.Fatalf("別のテナントの FindAll: %v", err)
	}
	if slices.ContainsFunc(all, func(o *oauthdomain.OAuth2Client) bool { return o.ClientID == c.ClientID }) {
		t.Fatal("別のテナントの FindAll にクライアントが現れた")
	}
}

var errNoChange = errors.New("contract: no change")

// update は、更新が現在の値に変更を適用して保存し、エラーなら何も変えず、nil なら削除することを確かめる。
// 管理の更新とシークレットの発行は、この比較と保存を一つの操作として頼る。
//
//spec:covers REQ-OAUTH2-035: 更新は現在の登録値に変更を適用して保存した値を返し、変更が失敗すれば何も変えず、変更が nil を返せばクライアントを削除すること。
func update(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	c := client(f)
	save(t, f, c)
	updated, err := f.Repository.Update(ctx, f.TenantID, c.ClientID, func(current *oauthdomain.OAuth2Client) (*oauthdomain.OAuth2Client, error) {
		if current == nil || current.ClientID != c.ClientID {
			t.Fatalf("Update に渡った現在の値 = %+v", current)
		}
		current.Scope = "openid email"
		return current, nil
	})
	if err != nil || updated == nil || updated.Scope != "openid email" {
		t.Fatalf("Update = (%+v, %v)", updated, err)
	}
	if got := find(t, f, f.TenantID, c.ClientID); got == nil || got.Scope != "openid email" {
		t.Fatalf("更新したクライアント = %+v", got)
	}
	if _, err := f.Repository.Update(ctx, f.TenantID, c.ClientID, func(current *oauthdomain.OAuth2Client) (*oauthdomain.OAuth2Client, error) {
		current.Scope = "discarded"
		return nil, errNoChange
	}); !errors.Is(err, errNoChange) {
		t.Fatalf("失敗する Update: %v", err)
	}
	if got := find(t, f, f.TenantID, c.ClientID); got == nil || got.Scope != "openid email" {
		t.Fatalf("失敗した Update の後のクライアント = %+v、変わらないはず", got)
	}
	if deleted, err := f.Repository.Update(ctx, f.TenantID, c.ClientID, func(*oauthdomain.OAuth2Client) (*oauthdomain.OAuth2Client, error) {
		return nil, nil //nolint:nilnil // Update のポートは、変更が nil を返せば削除すると定める
	}); err != nil || deleted != nil {
		t.Fatalf("削除する Update = (%+v, %v)", deleted, err)
	}
	if got := find(t, f, f.TenantID, c.ClientID); got != nil {
		t.Fatalf("削除したクライアントが残る: %+v", got)
	}
}

// lookupBindable は、Agent の束縛先の照会が、クライアントの有無と共有シークレットに依らない認証方式かを返すことを確かめる。
//
//spec:covers REQ-OAUTH2-055: Agent に束縛するクライアントの照会は、存在と、共有シークレットに依らない認証方式か Client ID Metadata Document の公開クライアントかを返し、存在しないクライアントを存在しないと返すこと。
func lookupBindable(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	secret, keyed := client(f), client(f)
	jwksURI := "https://client.example/jwks"
	keyed.TokenEndpointAuthMethod, keyed.JwksURI = oauthdomain.AuthMethodPrivateKeyJwt, &jwksURI
	save(t, f, secret)
	save(t, f, keyed)
	metadata := client(f)
	metadata.ClientID, metadata.MetadataDocument, metadata.ClientType = "https://agent.example/oauth/metadata.json", true, spec.ClientPublic
	metadata.TokenEndpointAuthMethod, metadata.RedirectURIs, metadata.GrantTypes, metadata.ResponseTypes = oauthdomain.AuthMethodNone, nil, nil, nil
	if err := f.Repository.InsertClientMetadataDocument(ctx, metadata); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		clientID      string
		exists, agent bool
	}{{secret.ClientID, true, false}, {keyed.ClientID, true, true}, {metadata.ClientID, true, true}, {f.NewID(), false, false}} {
		exists, agent, err := f.Repository.LookupBindableClient(ctx, f.TenantID, tc.clientID)
		if err != nil || exists != tc.exists || agent != tc.agent {
			t.Fatalf("LookupBindableClient(%s) = (%v, %v, %v)、(%v, %v) のはず", tc.clientID, exists, agent, err, tc.exists, tc.agent)
		}
	}
}

// listPages は、管理者の一覧がクライアント ID の昇順のキーセットで前後のページを返すことを確かめる。
//
//spec:covers REQ-OAUTH2-035: クライアントの一覧はクライアント ID の昇順に、キーセットの後と前のページを上限まで返すこと。
func listPages(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	for range 4 {
		save(t, f, client(f))
	}
	ids := func(rows []*oauthdomain.OAuth2Client) []string {
		out := make([]string, 0, len(rows))
		for _, row := range rows {
			out = append(out, row.ClientID)
		}
		return out
	}
	all, err := f.Repository.ListPage(ctx, f.TenantID, "", 100)
	if err != nil {
		t.Fatalf("ListPage: %v", err)
	}
	ordered := ids(all)
	if len(ordered) < 4 || !slices.IsSorted(ordered) {
		t.Fatalf("ListPage = %v、昇順のはず", ordered)
	}
	if after, err := f.Repository.ListPage(ctx, f.TenantID, ordered[0], 2); err != nil || !slices.Equal(ids(after), ordered[1:3]) {
		t.Fatalf("先頭の後の ListPage = (%v, %v)、%v のはず", ids(after), err, ordered[1:3])
	}
	last := len(ordered) - 1
	before, err := f.Repository.ListPageBefore(ctx, f.TenantID, ordered[last], 2)
	if err != nil {
		t.Fatalf("ListPageBefore: %v", err)
	}
	got := ids(before)
	slices.Sort(got)
	if !slices.Equal(got, ordered[last-2:last]) {
		t.Fatalf("末尾の前の ListPageBefore = %v、%v のはず", ids(before), ordered[last-2:last])
	}
}

// secretCredentials は、シークレットの発行が有効な件数の上限を守り、失効と期限の更新を読み戻すことを確かめる。
// 管理者の追加発行とローテーションは、上限の判定を発行と一つの操作として頼る。
//
//spec:covers REQ-OAUTH2-036, REQ-OAUTH2-037: シークレットの発行は既存の単一のシークレットを資格情報へ移して有効な件数の上限を守り、失効と期限の更新をすべて読み戻すこと。
func secretCredentials(t *testing.T, f Fixture) {
	t.Helper()
	ctx := context.Background()
	c := client(f)
	save(t, f, c)
	credential := func() oauthdomain.ClientSecretCredential {
		expiresAt := f.Now.Add(time.Hour)
		return oauthdomain.ClientSecretCredential{ID: f.NewID(), ClientID: c.ClientID, SecretHash: "hash-" + f.NewID(), CreatedAt: f.Now, ExpiresAt: &expiresAt}
	}
	legacy, issued, over := credential(), credential(), credential()
	legacy.ExpiresAt = nil
	if err := f.Repository.IssueClientSecretCredential(ctx, &legacy, issued, 2, f.Now); err != nil {
		t.Fatalf("IssueClientSecretCredential: %v", err)
	}
	if err := f.Repository.IssueClientSecretCredential(ctx, &legacy, over, 2, f.Now); !errors.Is(err, clientports.ErrClientSecretCredentialLimitExceeded) {
		t.Fatalf("上限を超える IssueClientSecretCredential = %v、ErrClientSecretCredentialLimitExceeded のはず", err)
	}
	listed, err := f.Repository.ListClientSecretCredentials(ctx, c.ClientID)
	if err != nil {
		t.Fatalf("ListClientSecretCredentials: %v", err)
	}
	byID := map[string]oauthdomain.ClientSecretCredential{}
	for _, got := range listed {
		byID[got.ID] = got
	}
	if len(listed) != 2 {
		t.Fatalf("ListClientSecretCredentials = %+v、移した既存と発行の 2 件のはず", listed)
	}
	testing_roundtrip.AssertEqual(t, legacy, byID[legacy.ID])
	testing_roundtrip.AssertEqual(t, issued, byID[issued.ID])
	revokedAt, extended := f.Now.Add(time.Minute), f.Now.Add(2*time.Hour)
	issued.RevokedAt, issued.ExpiresAt = &revokedAt, &extended
	testing_roundtrip.RequireFullyPopulated(t, issued)
	if expired, err := f.Repository.ExpireClientSecretCredential(ctx, c.ClientID, issued.ID, extended); err != nil || !expired {
		t.Fatalf("ExpireClientSecretCredential = (%v, %v)、書くはず", expired, err)
	}
	if revoked, err := f.Repository.RevokeClientSecretCredential(ctx, c.ClientID, issued.ID, revokedAt); err != nil || !revoked {
		t.Fatalf("RevokeClientSecretCredential = (%v, %v)、失効させるはず", revoked, err)
	}
	later := revokedAt.Add(time.Hour)
	if revoked, err := f.Repository.RevokeClientSecretCredential(ctx, c.ClientID, issued.ID, later); err != nil || revoked {
		t.Fatalf("失効済みへの RevokeClientSecretCredential = (%v, %v)、何もしないはず", revoked, err)
	}
	if expired, err := f.Repository.ExpireClientSecretCredential(ctx, c.ClientID, issued.ID, later); err != nil || expired {
		t.Fatalf("失効済みへの ExpireClientSecretCredential = (%v, %v)、何もしないはず", expired, err)
	}
	listed, err = f.Repository.ListClientSecretCredentials(ctx, c.ClientID)
	if err != nil {
		t.Fatalf("ListClientSecretCredentials: %v", err)
	}
	index := slices.IndexFunc(listed, func(got oauthdomain.ClientSecretCredential) bool { return got.ID == issued.ID })
	if index < 0 {
		t.Fatalf("更新したシークレットがない: %+v", listed)
	}
	testing_roundtrip.AssertEqual(t, issued, listed[index])
	if err := f.Repository.IssueClientSecretCredential(ctx, nil, over, 2, f.Now); err != nil {
		t.Fatalf("失効で空いた枠への IssueClientSecretCredential: %v", err)
	}
	if err := f.Repository.Delete(ctx, f.TenantID, c.ClientID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if listed, err := f.Repository.ListClientSecretCredentials(ctx, c.ClientID); err != nil || len(listed) != 0 {
		t.Fatalf("削除したクライアントのシークレット = (%+v, %v)、空のはず", listed, err)
	}
}
