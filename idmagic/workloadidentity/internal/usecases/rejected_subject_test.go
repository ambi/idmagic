package usecases_test

import (
	"crypto/rand"
	"crypto/rsa"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
)

// 署名の後の検査で拒否したトークンの主体は、発行者が署名した値なので監査で名指せる。署名を
// 検証できないトークンの主体は誰でも書けるので、記録すると無関係のワークロードを疑わせる。
//
//spec:covers REQ-WORKLOADIDENTITY-001, REQ-WORKLOADIDENTITY-019: 署名を検証した後の拒否は、検証した主体と一致を確かめた発行者を記録し、署名を検証できない拒否と検証の前の拒否は、主体と発行者を記録しない。
func TestRejectedAttestationNamesOnlyTheVerifiedSubject(t *testing.T) {
	verified := workloaddomain.VerifiedWorkloadSubject{Subject: k8sSubject, Issuer: testIssuer}
	cases := map[string]struct {
		clientID string
		mutate   func(map[string]any)
		bundle   func(*workloaddomain.WorkloadTrustBundle)
		spoofed  bool
		reason   string
		want     workloaddomain.VerifiedWorkloadSubject
	}{
		"期限切れ":        {"agent_1-client", func(c map[string]any) { c["exp"] = time.Now().Add(-10 * time.Minute).Unix() }, nil, false, "expired", verified},
		"audience 違い": {"agent_1-client", func(c map[string]any) { c["aud"] = testAudience }, nil, false, "audience_mismatch", verified},
		"最大 TTL を超える": {"agent_1-client", nil, func(b *workloaddomain.WorkloadTrustBundle) {
			b.MaxSubjectTokenTTLSeconds = 60
		}, false, "ttl_exceeded", verified},
		"関連付けに一致しない": {
			"agent_1-client", func(c map[string]any) { c["sub"] = "system:serviceaccount:dev:other" }, nil, false, "no_binding_match",
			workloaddomain.VerifiedWorkloadSubject{Subject: "system:serviceaccount:dev:other", Issuer: testIssuer},
		},
		"束縛していないクライアント": {"agent_2-client", nil, nil, false, "client_not_bound", verified},
		"署名を検証できない":     {"agent_1-client", nil, nil, true, "invalid_signature", workloaddomain.VerifiedWorkloadSubject{}},
		"無効の信頼設定": {"agent_1-client", nil, func(b *workloaddomain.WorkloadTrustBundle) {
			b.Status = workloaddomain.WorkloadTrustBundleStatusDisabled
		}, false, "trust_bundle_disabled", workloaddomain.VerifiedWorkloadSubject{}},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f, _ := federatedFixture(t, tc.bundle)
			if tc.spoofed {
				attacker, err := rsa.GenerateKey(rand.Reader, 2048)
				if err != nil {
					t.Fatal(err)
				}
				f.key = attacker
			}
			if got, err := f.authenticateFederated(t, tc.clientID, f.k8sToken(t, tc.mutate)); err == nil || got != nil {
				t.Fatalf("result=%+v err=%v, want rejection", got, err)
			}
			assertRejectedSubject(t, f, tc.reason, tc.want)
		})
	}
}

//spec:covers REQ-WORKLOADIDENTITY-017: 登録した発行者と一致しない iss の JWT-SVID の拒否は、主体だけを記録し、iss を発行者として記録しない。
func TestRejectedSVIDDoesNotNameAnUnmatchedIssuer(t *testing.T) {
	f := newFixture(t)
	f.registerBundle(t, testTenant, spiffeBundle(testIssuer))
	svid := f.signClientSVID(t, func(c map[string]any) { c["iss"] = "https://other.example" })
	if got, err := f.authenticate(t, "agent_1-client", svid); err == nil || got != nil {
		t.Fatalf("result=%+v err=%v, want rejection", got, err)
	}
	assertRejectedSubject(t, f, "unregistered_issuer", workloaddomain.VerifiedWorkloadSubject{Subject: testSubject})
}

//spec:covers REQ-WORKLOADIDENTITY-017, REQ-OAUTH2-148: 認証の結果は、発行者を登録していない信頼設定ではトークンの iss を持たず、トークンに載せる選択を信頼設定から写す。
func TestClientAuthenticationCarriesTheTrustBundleSubjectChoice(t *testing.T) {
	f := newFixture(t)
	bundle := f.registerBundle(t, testTenant, func(b *workloaddomain.WorkloadTrustBundle) {
		spiffeBundle("")(b)
		b.IncludeSubjectInTokens = true
	})
	f.registerAgent(t, rows.ID("agent_1"), true)
	f.registerBinding(t, bundle.ID, "spiffe://example.org/ns/prod/sa/*", rows.ID("agent_1"))
	svid := f.signClientSVID(t, func(c map[string]any) { c["iss"] = "https://unchecked.example" })
	got, err := f.authenticate(t, "agent_1-client", svid)
	if err != nil {
		t.Fatalf("VerifyWorkloadClientAssertion: %v (rejects %+v)", err, f.rejects)
	}
	if got.Subject != testSubject || got.Issuer != "" || !got.IncludeSubjectInTokens {
		t.Fatalf("result = %+v, want the subject without an issuer and the choice of the bundle", got)
	}
}

func assertRejectedSubject(t *testing.T, f *fixture, reason string, want workloaddomain.VerifiedWorkloadSubject) {
	t.Helper()
	if len(f.rejects) != 1 || f.rejects[0].Reason != reason {
		t.Fatalf("rejects = %+v, want one %s", f.rejects, reason)
	}
	if got := (workloaddomain.VerifiedWorkloadSubject{Subject: f.rejects[0].Subject, Issuer: f.rejects[0].Issuer}); got != want {
		t.Fatalf("%s: verified subject = %+v, want %+v", reason, got, want)
	}
}
