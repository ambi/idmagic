package usecases_test

import (
	"context"
	"testing"
	"time"

	workloaddomain "github.com/ambi/idmagic/backend/workloadidentity/domain"
	workloadusecases "github.com/ambi/idmagic/backend/workloadidentity/internal/usecases"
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
	f.registerAgent(t, "agent_1", true)
	f.registerAgent(t, "agent_2", true)
	f.registerBinding(t, bundle.ID, "system:serviceaccount:prod:*", "agent_1")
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
		AgentID: "agent_1", ClientID: "agent_1-client", TrustBundleID: bundle.ID, BindingID: got.BindingID,
		Subject: k8sSubject, JTI: "k8s-1", ExpiresAt: time.Unix(f.now.Add(5*time.Minute).Unix(), 0).UTC(),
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
		"期限切れ":                  {"agent_1-client", func(c map[string]any) { c["exp"] = time.Now().Add(-10 * time.Minute).Unix() }, nil, "expired"},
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
	f.registerAgent(t, "agent_1", true)
	f.registerBinding(t, bundle.ID, "spiffe://example.org/ns/prod/sa/*", "agent_1")
	svid := f.signClientSVID(t, func(c map[string]any) { c["iss"] = testIssuer })
	got, err := f.authenticateFederated(t, "agent_1-client", svid)
	if err == nil || got != nil || len(f.rejects) != 1 || f.rejects[0].Reason != "unregistered_issuer" {
		t.Fatalf("result=%+v err=%v rejects=%+v, want unregistered_issuer", got, err, f.rejects)
	}
}
