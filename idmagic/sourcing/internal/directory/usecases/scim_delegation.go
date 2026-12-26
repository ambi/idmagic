package usecases

import (
	"context"
	"encoding/base64"
	"errors"

	directoryports "github.com/ambi/idmagic/idmagic/sourcing/directory/ports"
	directorydomain "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/domain"
	directoryinternalports "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/ports"
	scimports "github.com/ambi/idmagic/idmagic/sourcing/scim/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func (d *Delegation) passwordCorrelation(ctx context.Context, tenantID, userID string) (*directoryports.UserCorrelation, *scimports.ScimUserRef, error) {
	corr, err := d.Correlations.FindByUser(ctx, tenantID, userID)
	if err != nil || corr != nil || d.ScimRefs == nil {
		return corr, nil, err
	}
	ref, err := d.ScimRefs.FindUserRefByUserID(ctx, tenantID, userID)
	if err != nil || ref == nil || ref.DelegationConnectorID == "" {
		return nil, nil, err
	}
	return &directoryports.UserCorrelation{TenantID: tenantID, UserID: userID, ConnectorID: ref.DelegationConnectorID, ExternalID: ref.DelegationExternalID}, ref, nil
}

func (d *Delegation) CorrelationForUser(ctx context.Context, tenantID, userID string) (*directoryports.UserCorrelation, error) {
	corr, _, err := d.passwordCorrelation(ctx, tenantID, userID)
	return corr, err
}

func (d *Delegation) verifyCorrelation(ctx context.Context, c directorydomain.Connector, externalID, password, attributeKey, identifier string, ref *scimports.ScimUserRef) (directorydomain.PasswordResult, error) {
	if ref != nil && (c.ScimSourceTokenID == "" || c.ScimSourceTokenID != ref.SourceTokenID || !c.DelegatedAuthentication) {
		return directorydomain.PasswordInvalid, nil
	}
	result, err := d.verify(ctx, c, externalID, password, attributeKey, identifier)
	if err != nil || ref == nil || result != directorydomain.PasswordAccepted {
		return result, err
	}
	latest, err := d.ScimRefs.FindUserRefByScimID(ctx, ref.TenantID, ref.ScimID)
	if err != nil || latest == nil || latest.DelegationRevision != ref.DelegationRevision {
		return directorydomain.PasswordInvalid, err
	}
	return result, nil
}

func validObjectGUID(value string) bool {
	raw, err := base64.StdEncoding.Strict().DecodeString(value)
	return err == nil && len(raw) == 16 && base64.StdEncoding.EncodeToString(raw) == value
}

func (d *Delegation) LinkSCIMUser(ctx context.Context, connectorID, userID, externalID string) error {
	tenantID := tenantports.TenantID(ctx)
	if d.ScimRefs == nil || !validObjectGUID(externalID) {
		return directoryinternalports.ErrDelegationUnavailable
	}
	c, err := d.Service.Get(ctx, tenantID, connectorID)
	if err != nil {
		return err
	}
	ref, err := d.ScimRefs.FindUserRefByUserID(ctx, tenantID, userID)
	if err != nil {
		return err
	}
	if ref == nil || c.ScimSourceTokenID == "" || ref.SourceTokenID != c.ScimSourceTokenID || !validObjectGUID(ref.SourceAnchor) || !c.DelegatedAuthentication || ref.DelegationConnectorID != "" && (ref.DelegationConnectorID != connectorID || ref.DelegationExternalID != externalID) {
		return directoryinternalports.ErrDelegationUnavailable
	}
	result, err := d.challenge(ctx, c, directorydomain.PasswordPayload{Operation: "verify_source_anchor", ExternalID: externalID, SourceAnchor: ref.SourceAnchor})
	if err != nil {
		return err
	}
	if result != directorydomain.PasswordAccepted {
		return directoryinternalports.ErrDelegationUnavailable
	}
	return d.WithPasswordConfigurationLock(ctx, func() error {
		latest, err := d.Service.Get(ctx, tenantID, connectorID)
		if err != nil {
			return err
		}
		if latest.Revision != c.Revision {
			return directoryinternalports.ErrDelegationUnavailable
		}
		user, err := d.Users.FindBySub(ctx, userID)
		if err != nil {
			return err
		}
		if user == nil || user.TenantID != tenantID || user.PasswordHash != "" || user.IsSoftDeleted() || user.IsDeleted() {
			return directoryinternalports.ErrDelegationUnavailable
		}
		corr, err := d.Correlations.FindByUser(ctx, tenantID, userID)
		if err != nil {
			return err
		}
		if corr != nil {
			return directoryinternalports.ErrDelegationUnavailable
		}
		ref.DelegationConnectorID, ref.DelegationExternalID = connectorID, externalID
		return delegationConflict(d.ScimRefs.SetUserDelegation(ctx, *ref))
	})
}

func (d *Delegation) UnlinkSCIMUser(ctx context.Context, connectorID, userID string) error {
	if d.ScimRefs == nil {
		return ErrNotFound
	}
	return d.WithPasswordConfigurationLock(ctx, func() error {
		ref, err := d.ScimRefs.FindUserRefByUserID(ctx, tenantports.TenantID(ctx), userID)
		if err != nil {
			return err
		}
		if ref == nil || ref.DelegationConnectorID != connectorID {
			return ErrNotFound
		}
		ref.DelegationConnectorID, ref.DelegationExternalID = "", ""
		return delegationConflict(d.ScimRefs.SetUserDelegation(ctx, *ref))
	})
}

func delegationConflict(err error) error {
	if errors.Is(err, scimports.ErrSourceConflict) || errors.Is(err, directoryinternalports.ErrRunBusy) {
		return directoryinternalports.ErrDelegationUnavailable
	}
	return err
}
