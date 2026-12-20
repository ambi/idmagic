package usecases

import oauthusecases "github.com/ambi/idmagic/backend/oauth2/internal/usecases"

type OAuthError = oauthusecases.OAuthError

// AIApplications は AI アプリのトークンを接続先の割当で確かめる部品である (REQ-OAUTH2-122)。
type AIApplications = oauthusecases.AIApplications

var (
	ResourceAccessTokenConstraint = oauthusecases.ResourceAccessTokenConstraint
	ResolveAccessTokenConstraint  = oauthusecases.ResolveAccessTokenConstraint
	NewOAuthError                 = oauthusecases.NewOAuthError
	emit                          = oauthusecases.Emit
	senderConstraintTag           = oauthusecases.SenderConstraintTag
	ParseAuthorizationDetails     = oauthusecases.ParseAuthorizationDetails
	ValidateAuthorizationDetails  = oauthusecases.ValidateAuthorizationDetails
	LoadAuthorizationDetailTypes  = oauthusecases.LoadAuthorizationDetailTypes
	ResolveResourceIndicator      = oauthusecases.ResolveResourceIndicator
	ResolveIssuableAgent          = oauthusecases.ResolveIssuableAgent
	// 承認を記録しない発行経路の区分ゲート (REQ-OAUTH2-050)。
	ResolveIssuableAgentWithoutApproval = oauthusecases.ResolveIssuableAgentWithoutApproval
	RejectAgentIssuanceWithoutApproval  = oauthusecases.RejectAgentIssuanceWithoutApproval
	RejectAgentClientWithoutKeyProof    = oauthusecases.RejectAgentClientWithoutKeyProof
	// 要求したクライアントの Agent を発行するトークンへ記録する (REQ-OAUTH2-012)。
	IssuerForRequestingAgent = oauthusecases.IssuerForRequestingAgent
	IssuerWithAgentGuardrail = oauthusecases.IssuerWithAgentGuardrail
)

type AgentIssuanceDeps = oauthusecases.AgentIssuanceDeps

// TierScopeNarrower は段階のスコープを主体の現在の割当に絞る部品である (REQ-OAUTH2-124)。
type TierScopeNarrower = oauthusecases.TierScopeNarrower

type AgentGuardrailDeps = oauthusecases.AgentGuardrailDeps
