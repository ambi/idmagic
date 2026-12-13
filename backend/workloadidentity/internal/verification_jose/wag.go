package verification_jose

import (
	"time"

	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	workloadusecases "github.com/ambi/idmagic/backend/workloadidentity/internal/usecases"
)

func ValidateWAGJWKS(jwks map[string]any) error {
	keys, err := tokens_jose.InlineJWKs(jwks)
	if err != nil {
		return err
	}
	return tokens_jose.ValidateWAGKeys(keys)
}

func ReadWAGAssertion(token string) (workloadusecases.WAGAssertion, error) {
	assertion, err := tokens_jose.ReadWAGAssertion(token)
	if err != nil {
		return nil, err
	}
	return wagAssertion{UnverifiedWAG: assertion}, nil
}

type wagAssertion struct {
	tokens_jose.UnverifiedWAG
}

func (a wagAssertion) Verify(jwks map[string]any, issuer, audience string, now time.Time) (workloadusecases.VerifiedWAGClaims, error) {
	keys, err := tokens_jose.InlineJWKs(jwks)
	if err != nil {
		return workloadusecases.VerifiedWAGClaims{}, tokens_jose.ErrWAGKey
	}
	result, err := a.UnverifiedWAG.Verify(keys, issuer, audience, now)
	if err != nil {
		return workloadusecases.VerifiedWAGClaims{}, err
	}
	return workloadusecases.VerifiedWAGClaims{Subject: result.Subject, JTI: result.JTI, ExpiresAt: result.ExpiresAt, Strings: result.StringClaims}, nil
}
