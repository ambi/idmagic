package verification_jose

import (
	"time"

	"github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadusecases "github.com/ambi/idmagic/idmagic/workloadidentity/internal/usecases"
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

func (a wagAssertion) Verify(provider workloaddomain.WAGProvider, remoteKeys []map[string]any, audience string, now time.Time) (workloadusecases.VerifiedWAGClaims, error) {
	keys := remoteKeys
	if provider.JWKSURI == "" {
		var err error
		keys, err = tokens_jose.InlineJWKs(provider.JWKS)
		if err != nil {
			return workloadusecases.VerifiedWAGClaims{}, tokens_jose.ErrWAGKey
		}
	}
	verify := a.UnverifiedWAG.Verify
	if provider.Profile == workloaddomain.WAGProfileClaudeManagedAgents {
		verify = a.VerifyClaudeManagedAgents
	}
	result, err := verify(keys, provider.Issuer, audience, now)
	if err != nil {
		return workloadusecases.VerifiedWAGClaims{}, err
	}
	return workloadusecases.VerifiedWAGClaims{Subject: result.Subject, JTI: result.JTI, ExpiresAt: result.ExpiresAt, Strings: result.StringClaims}, nil
}
