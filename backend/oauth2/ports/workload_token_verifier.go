package ports

import (
	"context"
	"time"

	workloaddomain "github.com/ambi/idmagic/backend/workloadidentity/domain"
)

// WorkloadTokenVerifier abstracts external workload attestation verification.
// The token-exchange
// usecase depends on this interface only; the concrete implementation lives in
// backend/workloadidentity/usecases and is wired in at the composition root, so
// OAuth2's Go dependency on WorkloadIdentity stays limited to the published
// domain type it returns.
type WorkloadTokenVerifier interface {
	// VerifyWorkloadToken は Token Exchange の subject_token のアテステーションを検証し、
	// clientID (トークンエンドポイントで認証したクライアント) が対応先の Agent に束縛されて
	// いることを確かめる (REQ-WORKLOADIDENTITY-001)。結果の ClientID は clientID である。
	VerifyWorkloadToken(ctx context.Context, tenantID, clientID, subjectToken string, now time.Time) (*workloaddomain.WorkloadIdentityGrant, error)
	// VerifyClientAssertion はクライアントアサーションのワークロードのトークンを profile の
	// 信頼設定で検証し、clientID が主体の関連付けの Agent に束縛されていることを確かめる。
	// spiffe_jwt は spiffe (REQ-WORKLOADIDENTITY-017)、federated_jwt は oidc
	// (REQ-WORKLOADIDENTITY-019) を渡す。expectedAudience はテナントの発行者識別子である。
	// 拒否は WorkloadIdentity が監査に残すので、呼び出し側は invalid_client にだけ写す。
	VerifyClientAssertion(
		ctx context.Context, tenantID string, profile workloaddomain.WorkloadTrustBundleProfile,
		clientID, assertion, expectedAudience string, now time.Time,
	) (*workloaddomain.WorkloadClientAuthentication, error)
}
