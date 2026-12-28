package usecases

import oauthusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/usecases"

type OAuthError = oauthusecases.OAuthError

// AgentDelegation は Agent がユーザーの代理で動いてよいかの判定である (REQ-OAUTH2-122)。
type AgentDelegation = oauthusecases.AgentDelegation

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
	AgentOwnerIsActive                  = oauthusecases.AgentOwnerIsActive
	RejectAgentIssuanceWithoutApproval  = oauthusecases.RejectAgentIssuanceWithoutApproval
	rejectUnknownAgentKind              = oauthusecases.RejectUnknownAgentKind
	RejectAgentClientWithoutKeyProof    = oauthusecases.RejectAgentClientWithoutKeyProof
	// 要求したクライアントの Agent を発行するトークンへ記録する (REQ-OAUTH2-012)。
	IssuerForRequestingAgent = oauthusecases.IssuerForRequestingAgent
	EmitForRequestingAgent   = oauthusecases.EmitForRequestingAgent
	IssuerWithAgentGuardrail = oauthusecases.IssuerWithAgentGuardrail
)

type AgentIssuanceDeps = oauthusecases.AgentIssuanceDeps

// ScopeNarrower はスコープを主体の現在の割当に絞る部品である (REQ-OAUTH2-124)。
type ScopeNarrower = oauthusecases.ScopeNarrower

type AgentGuardrailDeps = oauthusecases.AgentGuardrailDeps
