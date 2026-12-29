package domain

import "errors"

var (
	errMissingJWKSSource       = errors.New("workload trust bundle: jwks_uri or jwks is required")
	errMalformedSubjectPattern = errors.New("agent workload binding: subject_pattern is not a valid glob pattern")

	// ErrInvalidIssuer は信頼設定の issuer が https の URL でないことを表す。
	ErrInvalidIssuer = errors.New("workload trust bundle: issuer must be an https URL")

	// ErrInvalidTrustDomain は spiffe の信頼設定のトラストドメインが SPIFFE の
	// トラストドメインの構文を満たさないことを表す。
	ErrInvalidTrustDomain = errors.New("workload trust bundle: trust_domain is not a valid SPIFFE trust domain")

	// ErrNoBindingMatch は subject に一致する Enabled binding が無いことを表す
	// (VerifyWorkloadAttestation の fail-closed 拒否理由 no_binding_match)。
	ErrNoBindingMatch = errors.New("workload identity: no binding matches the subject")
	// ErrAmbiguousBindingMatch は複数の Enabled binding が subject に一致することを表す
	// (VerifyWorkloadAttestation の fail-closed 拒否理由 ambiguous_match)。
	ErrAmbiguousBindingMatch = errors.New("workload identity: multiple bindings match the subject ambiguously")
)
