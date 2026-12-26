package usecases

import (
	"context"
	"encoding/base64"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	scimdomain "github.com/ambi/idmagic/idmagic/sourcing/internal/scim/domain"
	"github.com/ambi/idmagic/idmagic/sourcing/internal/sourceuser"
	scimports "github.com/ambi/idmagic/idmagic/sourcing/scim/ports"
)

func (u *Usecases) sourceSettings(ctx context.Context, tenantID, tokenID string) (string, bool, error) {
	if u.SourceSettings == nil || tokenID == "" {
		return "", false, nil
	}
	return u.SourceSettings(ctx, tenantID, tokenID)
}

func (u *Usecases) DirectoryExtension(ctx context.Context, tenantID string) (bool, error) {
	_, trusted, err := u.sourceSettings(ctx, tenantID, scimports.TokenID(ctx))
	return trusted, err
}

func (u *Usecases) applyDirectoryAttributes(ctx context.Context, ref *scimports.ScimUserRef, user *userdomain.User, anchor, upn *string, replace bool) error {
	if anchor == nil && upn == nil && !replace {
		return nil
	}
	key, trusted, err := u.sourceSettings(ctx, ref.TenantID, scimports.TokenID(ctx))
	if err != nil {
		return err
	}
	trusted = trusted && ref.SourceTokenID == scimports.TokenID(ctx)
	if anchor == nil && upn == nil && (!trusted || key == "") {
		return nil
	}
	if !trusted {
		return scimdomain.NewMutationError("invalidValue", "SCIM directory attributes require the trusted source")
	}
	if anchor != nil && *anchor == "" && ref.SourceAnchor == "" {
		anchor = nil
	}
	if anchor != nil {
		raw, err := base64.StdEncoding.Strict().DecodeString(*anchor)
		if err != nil || len(raw) != 16 || base64.StdEncoding.EncodeToString(raw) != *anchor || ref.SourceAnchor != "" && ref.SourceAnchor != *anchor {
			return scimdomain.NewMutationError("invalidValue", "invalid or changed source anchor")
		}
		existing, err := u.ScimRepo.FindUserRefByAnchor(ctx, ref.TenantID, ref.SourceTokenID, *anchor)
		if err != nil {
			return err
		}
		if existing != nil && existing.ScimID != ref.ScimID {
			return scimports.ErrSourceConflict
		}
		ref.SourceAnchor = *anchor
	}
	if replace && upn == nil && key != "" {
		upn = new("")
	}
	if upn != nil {
		if key == "" {
			return scimdomain.NewMutationError("invalidValue", "AD UPN mapping is not configured")
		}
		sourceuser.SetString(user, key, *upn)
	}
	return nil
}

func (u *Usecases) writeDirectoryUser(ctx context.Context, tenantID string, apply func() (map[string]any, error)) (map[string]any, error) {
	_, trusted, err := u.sourceSettings(ctx, tenantID, scimports.TokenID(ctx))
	if err != nil {
		return nil, err
	}
	if !trusted || u.SourceLock == nil {
		return apply()
	}
	var result map[string]any
	err = u.SourceLock(ctx, tenantID, func() error {
		var err error
		result, err = apply()
		return err
	})
	return result, err
}

func (u *Usecases) directoryRef(ctx context.Context, tenantID, scimID string) (*scimports.ScimUserRef, error) {
	ref, err := u.ScimRepo.FindUserRefByScimID(ctx, tenantID, scimID)
	if err != nil {
		return nil, err
	}
	if ref == nil {
		return nil, ErrNotFound
	}
	return ref, nil
}

func (u *Usecases) projectDirectoryAttributes(ctx context.Context, tenantID, scimID string, user *userdomain.User) (map[string]any, error) {
	ref, err := u.ScimRepo.FindUserRefByScimID(ctx, tenantID, scimID)
	if err != nil {
		return nil, err
	}
	if ref == nil {
		return map[string]any{}, nil
	}
	if ref.SourceTokenID != scimports.TokenID(ctx) {
		return map[string]any{}, nil
	}
	ext := map[string]any{}
	if ref.SourceAnchor != "" {
		ext["onPremisesImmutableId"] = ref.SourceAnchor
	}
	key, trusted, err := u.sourceSettings(ctx, tenantID, ref.SourceTokenID)
	if err != nil {
		return nil, err
	}
	if trusted && key != "" {
		if value, ok := sourceuser.String(user.Attributes, key); ok {
			ext["onPremisesUserPrincipalName"] = value
		}
	}
	return ext, nil
}
