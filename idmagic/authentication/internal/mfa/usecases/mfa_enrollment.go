package usecases

import (
	"context"
	"errors"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	mfaports "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/ports"
	mfadomain "github.com/ambi/idmagic/idmagic/authentication/mfa/domain"
	totpports "github.com/ambi/idmagic/idmagic/authentication/totp/ports"
	webauthnports "github.com/ambi/idmagic/idmagic/authentication/webauthn/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

var (
	ErrMfaEnrollmentNotAllowed      = errors.New("MFA enrollment is not allowed")
	ErrMfaEnrollmentExpired         = errors.New("MFA enrollment expired")
	ErrMfaEnrollmentAlreadyComplete = errors.New("MFA enrollment already complete")
)

type MfaEnrollmentDeps struct {
	UserRepo               userports.UserRepository
	MfaFactorRepo          totpports.MfaFactorRepository
	WebAuthnCredentialRepo webauthnports.WebAuthnCredentialRepository
	BypassRepo             mfaports.MfaEnrollmentBypassRepository
	Emit                   func(spec.DomainEvent)
}

func HasMfaEnrollment(ctx context.Context, deps MfaEnrollmentDeps, userID string) (bool, error) {
	factors, err := deps.MfaFactorRepo.ListBySub(ctx, userID)
	if err != nil {
		return false, err
	}
	if len(factors) > 0 {
		return true, nil
	}
	if deps.WebAuthnCredentialRepo == nil {
		return false, nil
	}
	credentials, err := deps.WebAuthnCredentialRepo.ListBySub(ctx, userID)
	return len(credentials) > 0, err
}

func IssueMfaEnrollmentBypass(ctx context.Context, deps MfaEnrollmentDeps, actorID, userID string, ttl time.Duration, now time.Time) (*mfadomain.MfaEnrollmentBypass, error) {
	if ttl < time.Minute || ttl > time.Hour || deps.BypassRepo == nil {
		return nil, ErrMfaEnrollmentNotAllowed
	}
	user, err := deps.UserRepo.FindBySub(ctx, userID)
	if err != nil {
		return nil, err
	}
	if user == nil || user.TenantID != tenantports.TenantID(ctx) || !user.IsActive() {
		return nil, ErrMfaEnrollmentNotAllowed
	}
	enrolled, err := HasMfaEnrollment(ctx, deps, userID)
	if err != nil {
		return nil, err
	}
	if enrolled {
		return nil, ErrMfaEnrollmentAlreadyComplete
	}
	if expired, err := deps.BypassRepo.ExpireOpen(ctx, user.TenantID, userID, now); err != nil {
		return nil, err
	} else if expired != nil {
		emitMfaEnrollmentEvent(deps.Emit, &authdomain.MfaEnrollmentBypassExpired{At: now, TenantID: user.TenantID, UserID: userID, BypassID: expired.ID})
	}
	if existing, err := deps.BypassRepo.RevokeActive(ctx, user.TenantID, userID, now); err != nil {
		return nil, err
	} else if existing != nil {
		emitMfaEnrollmentEvent(deps.Emit, &authdomain.MfaEnrollmentBypassRevoked{At: now, TenantID: user.TenantID, ActorUserID: actorID, UserID: userID, BypassID: existing.ID})
	}
	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	bypass := &mfadomain.MfaEnrollmentBypass{ID: id, TenantID: user.TenantID, UserID: userID, IssuedBy: actorID, IssuedAt: now, ExpiresAt: now.Add(ttl)}
	if err := deps.BypassRepo.Create(ctx, bypass); err != nil {
		return nil, err
	}
	emitMfaEnrollmentEvent(deps.Emit, &authdomain.MfaEnrollmentBypassIssued{At: now, TenantID: user.TenantID, ActorUserID: actorID, UserID: userID, BypassID: id, ExpiresAt: bypass.ExpiresAt})
	return bypass, nil
}

func RevokeMfaEnrollmentBypass(ctx context.Context, deps MfaEnrollmentDeps, actorID, userID string, now time.Time) error {
	if deps.BypassRepo == nil {
		return nil
	}
	bypass, err := deps.BypassRepo.RevokeActive(ctx, tenantports.TenantID(ctx), userID, now)
	if err != nil {
		return err
	}
	if bypass != nil {
		emitMfaEnrollmentEvent(deps.Emit, &authdomain.MfaEnrollmentBypassRevoked{At: now, TenantID: bypass.TenantID, ActorUserID: actorID, UserID: userID, BypassID: bypass.ID})
	}
	return nil
}

func emitMfaEnrollmentEvent(emit func(spec.DomainEvent), event spec.DomainEvent) {
	if emit != nil {
		emit(event)
	}
}
