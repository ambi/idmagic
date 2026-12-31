package usecases_test

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadusecases "github.com/ambi/idmagic/idmagic/workloadidentity/internal/usecases"
)

// k8sSubject は Kubernetes の ServiceAccount トークンの sub の形である。
const k8sSubject = "system:serviceaccount:prod:doc-agent"

// k8sToken は、oidc の信頼設定 (発行者 testIssuer) が発行した形の ServiceAccount トークンに
// mutate を適用して署名する。aud はテナントの発行者識別子だけである。
func (f *fixture) k8sToken(t *testing.T, mutate func(map[string]any)) string {
	t.Helper()
	return f.signClientSVID(t, func(c map[string]any) {
		c["iss"] = testIssuer
		c["sub"] = k8sSubject
		c["jti"] = "k8s-1"
		if mutate != nil {
			mutate(c)
		}
	})
}

func (f *fixture) authenticateFederated(t *testing.T, clientID, assertion string) (*workloaddomain.WorkloadClientAuthentication, error) {
	t.Helper()
	return workloadusecases.VerifyWorkloadClientAssertion(context.Background(), f.deps, testTenant, workloadusecases.VerifyWorkloadClientAssertionInput{
		Profile: workloaddomain.WorkloadTrustBundleProfileOIDC, ClientID: clientID, Assertion: assertion,
		ExpectedAudience: clientAssertionAudience,
	}, f.now)
}

// federatedFixture は、oidc の信頼設定と、agent_1 (agent_1-client を束縛) への関連付けを置く。
func federatedFixture(t *testing.T, mutate func(*workloaddomain.WorkloadTrustBundle)) (*fixture, *workloaddomain.WorkloadTrustBundle) {
	t.Helper()
	f := newFixture(t)
	bundle := f.registerBundle(t, testTenant, mutate)
	f.registerAgent(t, rows.ID("agent_1"), true)
	f.registerAgent(t, rows.ID("agent_2"), true)
	f.registerBinding(t, bundle.ID, "system:serviceaccount:prod:*", rows.ID("agent_1"))
	return f, bundle
}

//spec:covers REQ-WORKLOADIDENTITY-019: 束縛したクライアントの OIDC のトークンは、iss の oidc の信頼設定で検証し、関連付けの Agent、信頼設定、sub を返し、拒否イベントを出さない。
func TestVerifyWorkloadClientAssertion_OIDCSuccess(t *testing.T) {
	f, bundle := federatedFixture(t, nil)
	got, err := f.authenticateFederated(t, "agent_1-client", f.k8sToken(t, nil))
	if err != nil {
		t.Fatalf("VerifyWorkloadClientAssertion: %v (rejects %+v)", err, f.rejects)
	}
	want := workloaddomain.WorkloadClientAuthentication{
		AgentID: rows.ID("agent_1"), ClientID: "agent_1-client", TrustBundleID: bundle.ID, BindingID: got.BindingID,
		Subject: k8sSubject, Issuer: testIssuer, JTI: "k8s-1", ExpiresAt: time.Unix(f.now.Add(5*time.Minute).Unix(), 0).UTC(),
	}
	if got.BindingID == "" || *got != want {
		t.Fatalf("result = %+v, want %+v", *got, want)
	}
	if len(f.rejects) != 0 {
		t.Fatalf("unexpected rejects: %+v", f.rejects)
	}
}

//spec:covers REQ-WORKLOADIDENTITY-019: aud が発行者だけでない、iss の oidc の信頼設定がない、束縛していないクライアントなどの拒否は、理由と用途 client_authentication を記録する。
func TestVerifyWorkloadClientAssertion_OIDCRejections(t *testing.T) {
	cases := map[string]struct {
		clientID string
		mutate   func(map[string]any)
		bundle   func(*workloaddomain.WorkloadTrustBundle)
		reason   string
	}{
		"信頼設定の受理する audience だけ": {"agent_1-client", func(c map[string]any) { c["aud"] = testAudience }, nil, "audience_mismatch"},
		"発行者とほかの audience":      {"agent_1-client", func(c map[string]any) { c["aud"] = []string{clientAssertionAudience, testAudience} }, nil, "audience_mismatch"},
		"未登録の発行者":               {"agent_1-client", func(c map[string]any) { c["iss"] = "https://unknown.example" }, nil, "unregistered_issuer"},
		"iss のない トークン":          {"agent_1-client", func(c map[string]any) { delete(c, "iss") }, nil, "unregistered_issuer"},
		"別の Agent のクライアント":      {"agent_2-client", nil, nil, "client_not_bound"},
		"関連付けに一致しない":            {"agent_1-client", func(c map[string]any) { c["sub"] = "system:serviceaccount:dev:doc-agent" }, nil, "no_binding_match"},
		"期限切れ":                  {"agent_1-client", func(c map[string]any) { c["exp"] = clock.Now().Add(-10 * time.Minute).Unix() }, nil, "expired"},
		"最大 TTL を超える": {"agent_1-client", nil, func(b *workloaddomain.WorkloadTrustBundle) {
			b.MaxSubjectTokenTTLSeconds = 60
		}, "ttl_exceeded"},
		"無効の信頼設定": {"agent_1-client", nil, func(b *workloaddomain.WorkloadTrustBundle) {
			b.Status = workloaddomain.WorkloadTrustBundleStatusDisabled
		}, "trust_bundle_disabled"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f, _ := federatedFixture(t, tc.bundle)
			got, err := f.authenticateFederated(t, tc.clientID, f.k8sToken(t, tc.mutate))
			if err == nil || got != nil {
				t.Fatalf("result=%+v err=%v, want rejection", got, err)
			}
			if len(f.rejects) != 1 || f.rejects[0].Reason != tc.reason ||
				f.rejects[0].Usage != workloaddomain.AttestationUsageClientAuthentication {
				t.Fatalf("rejects = %+v, want one %s for client_authentication", f.rejects, tc.reason)
			}
		})
	}
}

// 発行者を登録した spiffe の信頼設定は、iss が一致しても federated_jwt の検証に使わない。
//
//spec:covers REQ-WORKLOADIDENTITY-019: iss に一致する信頼設定が spiffe なら、unregistered_issuer で拒否する。
func TestVerifyWorkloadClientAssertion_OIDCDoesNotUseSPIFFEBundle(t *testing.T) {
	f := newFixture(t)
	bundle := f.registerBundle(t, testTenant, spiffeBundle(testIssuer))
	f.registerAgent(t, rows.ID("agent_1"), true)
	f.registerBinding(t, bundle.ID, "spiffe://example.org/ns/prod/sa/*", rows.ID("agent_1"))
	svid := f.signClientSVID(t, func(c map[string]any) { c["iss"] = testIssuer })
	got, err := f.authenticateFederated(t, "agent_1-client", svid)
	if err == nil || got != nil || len(f.rejects) != 1 || f.rejects[0].Reason != "unregistered_issuer" {
		t.Fatalf("result=%+v err=%v rejects=%+v, want unregistered_issuer", got, err, f.rejects)
	}
}

// githubActionsIssuer は GitHub Actions の OIDC の発行者である。管理画面のプリセットが連携先に使う。
const githubActionsIssuer = "https://token.actions.githubusercontent.com"

// 管理画面の GitHub Actions のプリセットは、所有者とリポジトリの ID を含む主体を完全一致で関連付ける。
// その関連付けは、条件の違うワークロードのトークンを一つも通さない。
//
//spec:covers REQ-WORKLOADIDENTITY-019, REQ-IDMANAGEMENT-119: GitHub Actions の形式の関連付けは、同じリポジトリ ID とブランチまたは environment のトークンだけを通し、別の ID、別のブランチ、environment の job、名前だけの形式を no_binding_match で拒否する。
func TestVerifyWorkloadClientAssertion_GitHubActionsPresetSubjects(t *testing.T) {
	const (
		branch      = "repo:octo-org@123456/octo-repo@456789:ref:refs/heads/main"
		environment = "repo:octo-org@123456/octo-repo@456789:environment:production"
	)
	cases := map[string]struct {
		pattern string
		subject string
		reason  string
	}{
		"一致するブランチ":                   {branch, branch, ""},
		"一致する environment":           {environment, environment, ""},
		"別のブランチ":                     {branch, "repo:octo-org@123456/octo-repo@456789:ref:refs/heads/dev", "no_binding_match"},
		"同じ名前で別のリポジトリ ID":            {branch, "repo:octo-org@123456/octo-repo@999999:ref:refs/heads/main", "no_binding_match"},
		"同じ名前で別の所有者 ID":              {branch, "repo:octo-org@777777/octo-repo@456789:ref:refs/heads/main", "no_binding_match"},
		"名前だけの形式":                    {branch, "repo:octo-org/octo-repo:ref:refs/heads/main", "no_binding_match"},
		"environment を参照する job":      {branch, environment, "no_binding_match"},
		"ブランチの条件に environment の job": {environment, branch, "no_binding_match"},
		"別の environment":             {environment, "repo:octo-org@123456/octo-repo@456789:environment:staging", "no_binding_match"},
		"ブランチ名を前方に含む別のブランチ":          {branch, branch + "-hotfix", "no_binding_match"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			bundle := f.registerBundle(t, testTenant, func(b *workloaddomain.WorkloadTrustBundle) {
				b.Issuer = githubActionsIssuer
			})
			f.registerAgent(t, rows.ID("agent_1"), true)
			f.registerBinding(t, bundle.ID, tc.pattern, rows.ID("agent_1"))
			token := f.signClientSVID(t, func(c map[string]any) {
				c["iss"] = githubActionsIssuer
				c["sub"] = tc.subject
				c["jti"] = "gha-1"
			})
			got, err := f.authenticateFederated(t, "agent_1-client", token)
			if tc.reason == "" {
				if err != nil || got == nil || got.AgentID != rows.ID("agent_1") || got.Subject != tc.subject {
					t.Fatalf("result=%+v err=%v rejects=%+v, want agent_1", got, err, f.rejects)
				}
				return
			}
			if err == nil || got != nil || len(f.rejects) != 1 || f.rejects[0].Reason != tc.reason {
				t.Fatalf("result=%+v err=%v rejects=%+v, want %s", got, err, f.rejects, tc.reason)
			}
		})
	}
}
