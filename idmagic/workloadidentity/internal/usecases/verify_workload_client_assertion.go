package usecases

import (
	"context"
	"errors"
	"slices"
	"time"

	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
)

// VerifyWorkloadClientAssertionInput は spiffe_jwt と federated_jwt のクライアント認証の入力である。
type VerifyWorkloadClientAssertionInput struct {
	// Profile は検証に使う信頼設定の種別である。spiffe_jwt は spiffe、federated_jwt は oidc を
	// 渡す。種別はクライアントの認証方式から決め、トークンの内容では選ばない。
	Profile workloaddomain.WorkloadTrustBundleProfile
	// ClientID は認証するクライアントである。spiffe_jwt の要求が client_id を省いたときは、
	// OAuth2 が JWT-SVID の sub を入れる。
	ClientID string
	// Assertion は client_assertion として送られた JWT-SVID または OIDC のワークロードのトークンである。
	Assertion string
	// ExpectedAudience はテナントの発行者識別子である。aud はこの値だけを持たなければならない。
	ExpectedAudience string
}

// VerifyWorkloadClientAssertion は、クライアントアサーションとして提示されたワークロードの
// トークンを fail-closed で検証し、要求のクライアントが関連付けの Agent に束縛されていることを
// 確かめる (REQ-WORKLOADIDENTITY-017、REQ-WORKLOADIDENTITY-019)。失敗経路は必ず用途
// client_authentication の WorkloadAttestationRejected を emit してから reason 付きのエラーを返す。
//
// Token Exchange の検証 (VerifyWorkloadAttestation) との違いは二つある。信頼設定は入力の種別の
// ものだけから選ぶ (spiffe は sub のトラストドメイン、oidc は iss)。aud は信頼設定の受理する
// audience ではなく発行者識別子だけを求める。要求のクライアントが束縛されていることを求める
// 点は同じである。
func VerifyWorkloadClientAssertion(
	ctx context.Context,
	deps VerifyWorkloadAttestationDeps,
	tenantID string,
	in VerifyWorkloadClientAssertionInput,
	now time.Time,
) (*workloaddomain.WorkloadClientAuthentication, error) {
	// verified は署名を検証するまで空なので、それより前の拒否は主体を記録しない。
	var verified workloaddomain.VerifiedWorkloadSubject
	reject := func(reason, trustBundleID string) (*workloaddomain.WorkloadClientAuthentication, error) {
		emitRejected(deps, tenantID, reason, trustBundleID, workloaddomain.AttestationUsageClientAuthentication, verified, now)
		return nil, errWorkloadAttestationRejected(reason)
	}

	unverified, ok := peekClaims(in.Assertion)
	if !ok {
		return reject("unregistered_issuer", "")
	}
	bundle, reason, err := findClientAssertionTrustBundle(ctx, deps, tenantID, in.Profile, unverified)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return reject(reason, "")
	}
	if !bundle.IsEnabled() {
		return reject("trust_bundle_disabled", bundle.ID)
	}

	// 信頼設定の受理する audience は Token Exchange の subject_token のためのものなので、
	// 署名と有効期間の検証には発行者識別子だけを audience として渡す。
	expectation := *bundle
	expectation.AcceptedAudiences = []string{in.ExpectedAudience}
	claims, err := deps.SVIDVerifier.Verify(ctx, &expectation, in.Assertion, fetchAndStoreJWKS(deps, bundle, now), now)
	verified = bundle.VerifiedSubject(claims)
	if err != nil {
		return reject(workloadSVIDRejectReason(err), bundle.ID)
	}
	// 受理する audience に含むかの検証は、ほかの値と並んでいても通す。ドラフトの 3.2 節は
	// 発行者識別子を唯一の値として求める。
	if !slices.Equal(claims.Audience, []string{in.ExpectedAudience}) {
		return reject("audience_mismatch", bundle.ID)
	}
	// 署名の検証の前に読んだ iss と sub は検証後と同じトークンの同じクレームなので、spiffe の
	// トラストドメインと oidc の発行者は選んだ信頼設定と一致している。
	agent, binding, reason, err := resolveBoundAgent(ctx, deps, tenantID, bundle.ID, claims.Subject)
	if err != nil {
		return nil, err
	}
	if reason != "" {
		return reject(reason, bundle.ID)
	}
	agentBindings, err := deps.AgentRepo.ListBindings(ctx, tenantID, agent)
	if err != nil {
		return nil, err
	}
	bound := false
	for _, b := range agentBindings {
		bound = bound || b.ClientID == in.ClientID
	}
	if !bound {
		return reject("client_not_bound", bundle.ID)
	}

	return &workloaddomain.WorkloadClientAuthentication{
		AgentID:                agent,
		ClientID:               in.ClientID,
		TrustBundleID:          bundle.ID,
		BindingID:              binding,
		Subject:                verified.Subject,
		Issuer:                 verified.Issuer,
		IncludeSubjectInTokens: bundle.IncludeSubjectInTokens,
		JTI:                    claims.JTI,
		ExpiresAt:              claims.ExpiresAt,
	}, nil
}

// findClientAssertionTrustBundle は、署名の検証の前に読んだクレームで、種別の信頼設定を選ぶ。
// spiffe は sub の SPIFFE ID のトラストドメインで、oidc は iss で探す。ほかの種別の信頼設定は、
// 値が一致しても選ばない。見つからなければ拒否の理由を返す。
func findClientAssertionTrustBundle(
	ctx context.Context, deps VerifyWorkloadAttestationDeps, tenantID string,
	profile workloaddomain.WorkloadTrustBundleProfile, unverified unverifiedClaims,
) (*workloaddomain.WorkloadTrustBundle, string, error) {
	var bundle *workloaddomain.WorkloadTrustBundle
	var err error
	switch profile {
	case workloaddomain.WorkloadTrustBundleProfileSPIFFE:
		// 構文を満たさない sub は拒否の理由であり、検証の失敗ではないので error にしない。
		trustDomain, ok := spiffeTrustDomain(unverified.Subject)
		if !ok {
			return nil, "invalid_spiffe_id", nil
		}
		bundle, err = deps.TrustBundleRepo.FindSPIFFEByTrustDomain(ctx, tenantID, trustDomain)
	case workloaddomain.WorkloadTrustBundleProfileOIDC:
		if unverified.Issuer != "" {
			bundle, err = deps.TrustBundleRepo.FindByIssuer(ctx, tenantID, unverified.Issuer)
		}
	}
	if err != nil {
		return nil, "", err
	}
	if bundle == nil || bundle.Profile != profile {
		return nil, "unregistered_issuer", nil
	}
	return bundle, "", nil
}

// resolveBoundAgent は、検証を通った主体をちょうど一つの enabled の関連付けで Agent に写し、
// その Agent が Active であることを確かめる。拒否なら理由を返す。
func resolveBoundAgent(
	ctx context.Context, deps VerifyWorkloadAttestationDeps, tenantID, trustBundleID, subject string,
) (agentID, bindingID, reason string, err error) {
	bindings, err := deps.BindingRepo.ListByTrustBundle(ctx, tenantID, trustBundleID)
	if err != nil {
		return "", "", "", err
	}
	bindingValues := make([]workloaddomain.AgentWorkloadBinding, 0, len(bindings))
	for _, b := range bindings {
		bindingValues = append(bindingValues, *b)
	}
	matched, err := workloaddomain.MatchAgent(bindingValues, subject)
	if err != nil {
		switch {
		case errors.Is(err, workloaddomain.ErrNoBindingMatch):
			return "", "", "no_binding_match", nil
		case errors.Is(err, workloaddomain.ErrAmbiguousBindingMatch):
			return "", "", "ambiguous_match", nil
		default:
			return "", "", "", err
		}
	}
	agent, err := deps.AgentRepo.FindByID(ctx, tenantID, matched.AgentID)
	if err != nil {
		return "", "", "", err
	}
	if agent == nil || !agent.IsActive() {
		return "", "", "agent_not_active", nil
	}
	return agent.ID, matched.ID, "", nil
}

func emitRejected(
	deps VerifyWorkloadAttestationDeps, tenantID, reason, trustBundleID string, usage workloaddomain.AttestationUsage,
	verified workloaddomain.VerifiedWorkloadSubject, now time.Time,
) {
	if deps.Emit != nil {
		deps.Emit(&workloaddomain.WorkloadAttestationRejected{
			At: now, TenantID: tenantID, Reason: reason, TrustBundleID: trustBundleID, Usage: usage,
			Subject: verified.Subject, Issuer: verified.Issuer,
		})
	}
}

// spiffeTrustDomain は subject を SPIFFE ID として読み、そのトラストドメインを返す。
func spiffeTrustDomain(subject string) (string, bool) {
	id, err := workloaddomain.ParseSpiffeID(subject)
	if err != nil {
		return "", false
	}
	return id.TrustDomain(), true
}
