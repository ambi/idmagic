package usecases

import (
	"errors"
	"time"
)

// Admin stream CRUD errors. Pre-checked in the usecases below
// before constructing/validating the domain struct, so a malformed admin
// request surfaces as a mapped 4xx at the HTTP layer (writeAdminSharedSignalsError)
// instead of falling through to a generic 500 — domain.Validate() failures
// are a defense-in-depth invariant check, not the primary input validation
// path (matches the established convention, e.g. workloadidentity/usecases).
var (
	ErrStreamNotFound          = errors.New("ssf stream not found")
	ErrStreamDisabled          = errors.New("ssf stream is disabled")
	ErrEventTypesEmpty         = errors.New("event_types must not be empty")
	ErrEventTypeInvalid        = errors.New("event_types contains an unknown caep event type")
	ErrDeliveryEndpointInvalid = errors.New("delivery_endpoint is required and must be an https URL")
	ErrAudienceRequired        = errors.New("audience is required")
	ErrTrustedIssuerInvalid    = errors.New("trusted_issuer is required and must be an https URL")
	ErrJWKSSourceRequired      = errors.New("jwks_uri or jwks is required")
	ErrAcceptedAudiencesEmpty  = errors.New("accepted_audiences must not be empty")
	// ErrStreamHeld は、管理者が止めたストリームを受信側が動かそうとしたことを表す (REQ-SHAREDSIGNALS-024)。
	ErrStreamHeld = errors.New("the ssf stream is held by an administrator")
)

// InvalidStreamRequestError は、受信側の要求の誤りである。Detail は受信側へ返す。
type InvalidStreamRequestError struct{ Detail string }

func (e *InvalidStreamRequestError) Error() string { return "invalid ssf stream request: " + e.Detail }

// VerificationRateLimitedError は、前の検証の要求からの間隔が足りないことを表す。
type VerificationRateLimitedError struct{ RetryAfter time.Duration }

func (e *VerificationRateLimitedError) Error() string {
	return "ssf stream verification was requested too frequently"
}
