package usecases

import oauthusecases "github.com/ambi/idmagic/backend/oauth2/internal/usecases"

type OAuthError = oauthusecases.OAuthError

// AIApplications は AI アプリを接続先の割当で判定する部品である (REQ-OAUTH2-122)。
type AIApplications = oauthusecases.AIApplications

var (
	NewOAuthError            = oauthusecases.NewOAuthError
	emit                     = oauthusecases.Emit
	ResolveResourceIndicator = oauthusecases.ResolveResourceIndicator
	senderConstraintTag      = oauthusecases.SenderConstraintTag
)
