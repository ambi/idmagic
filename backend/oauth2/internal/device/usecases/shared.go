package usecases

import oauthusecases "github.com/ambi/idmagic/backend/oauth2/internal/usecases"

type OAuthError = oauthusecases.OAuthError

// AIApplications は AI アプリを接続先の割当で判定する部品である (REQ-OAUTH2-122)。
type AIApplications = oauthusecases.AIApplications

// TierScopeNarrower は段階のスコープを主体の現在の割当に絞る部品である (REQ-OAUTH2-124)。
type TierScopeNarrower = oauthusecases.TierScopeNarrower

var (
	ResourceAccessTokenConstraint = oauthusecases.ResourceAccessTokenConstraint
	NewOAuthError                 = oauthusecases.NewOAuthError
	emit                          = oauthusecases.Emit
	ResolveResourceIndicator      = oauthusecases.ResolveResourceIndicator
	senderConstraintTag           = oauthusecases.SenderConstraintTag
)
