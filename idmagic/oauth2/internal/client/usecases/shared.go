package usecases

import oauthusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/usecases"

type OAuthError = oauthusecases.OAuthError

var (
	NewOAuthError       = oauthusecases.NewOAuthError
	emit                = oauthusecases.Emit
	generateOpaqueToken = oauthusecases.GenerateOpaqueToken
)
