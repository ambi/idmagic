package handlers_http

import (
	"errors"
	"io"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenancyusecases "github.com/ambi/idmagic/idmagic/tenancy/internal/usecases"

	"github.com/labstack/echo/v5"
)

type brandingUpdateRequest struct {
	ProductName  *string                          `json:"product_name,omitempty"`
	PrimaryColor *string                          `json:"primary_color,omitempty"`
	AccentColor  *string                          `json:"accent_color,omitempty"`
	FooterLink1  *tenancydomain.TenantFooterLink  `json:"footer_link_1,omitempty"`
	FooterLink2  *tenancydomain.TenantFooterLink  `json:"footer_link_2,omitempty"`
	FooterText   *string                          `json:"footer_text,omitempty"`
	SignInAside  *tenancydomain.TenantSignInAside `json:"sign_in_aside,omitempty"`
}

func brandingChangedFields(input brandingUpdateRequest) []string {
	fields := []string{}
	if input.ProductName != nil {
		fields = append(fields, "product_name")
	}
	if input.PrimaryColor != nil {
		fields = append(fields, "primary_color")
	}
	if input.AccentColor != nil {
		fields = append(fields, "accent_color")
	}
	if input.FooterLink1 != nil {
		fields = append(fields, "footer_link_1")
	}
	if input.FooterLink2 != nil {
		fields = append(fields, "footer_link_2")
	}
	if input.FooterText != nil {
		fields = append(fields, "footer_text")
	}
	if input.SignInAside != nil {
		fields = append(fields, "sign_in_aside")
	}
	return fields
}

var problemInvalidBrandingAssetKind = contract.Problem("invalid_request", "kind must be either logo or favicon.")

// brandingRejected は、ブランディングの設定か画像の誤りを 400 の本文にする。
func brandingRejected(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, tenancyusecases.ErrInvalidBranding):
		return contract.Problem("invalid_branding",
			"The branding settings are invalid. Check the colors, links, and sign-in panel settings."), true
	case errors.Is(err, tenancyusecases.ErrInvalidBrandingAssetKind):
		return problemInvalidBrandingAssetKind, true
	case errors.Is(err, tenancyusecases.ErrBrandingAssetRequired):
		return contract.Problem("invalid_request", "Specify an image file."), true
	case errors.Is(err, tenancyusecases.ErrBrandingAssetTooLarge):
		return contract.Problem("invalid_request", "The image must not exceed 256 KiB."), true
	case errors.Is(err, tenancyusecases.ErrBrandingAssetFormat):
		return contract.Problem("invalid_request", "The image must be PNG, JPEG, WebP, or GIF."), true
	}
	return contract.Body{}, false
}

func (d Deps) handleUpdateBranding(c *echo.Context) error {
	r := contract.UpdateTenantBranding{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.requireTenantAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var input brandingUpdateRequest
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	condition, err := support.ReadIfMatch(c)
	if err != nil {
		return err
	}
	branding, err := tenancyusecases.UpdateBranding(c.Request().Context(), d.BrandingRepo, actor.TenantID, tenancyusecases.BrandingUpdateInput{
		CheckCurrent: func(current *tenancydomain.TenantBranding) error {
			return condition.Match(brandingETag(current), true)
		},
		ProductName:  input.ProductName,
		PrimaryColor: input.PrimaryColor,
		AccentColor:  input.AccentColor,
		FooterLink1:  input.FooterLink1,
		FooterLink2:  input.FooterLink2,
		FooterText:   input.FooterText,
		SignInAside:  input.SignInAside,
	}, clock.Now())
	if body, ok := brandingRejected(err); ok {
		return r.Status400(c, body)
	}
	if err != nil {
		return err
	}
	if d.Emit != nil {
		d.Emit(&tenancydomain.TenantBrandingUpdated{
			At: clock.Now(), ActorUserID: actor.ID, TenantID: actor.TenantID,
			ChangedFields: brandingChangedFields(input),
		})
	}
	return r.Status200(c, contract.ETagJSON(toBrandingResponse(branding), brandingETag(branding)))
}

func (d Deps) handleUploadBrandingAsset(c *echo.Context) error {
	r := contract.UploadTenantBrandingAsset{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.requireTenantAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	kind := tenancydomain.TenantBrandingAssetKind(c.Param("kind"))
	if !kind.Valid() {
		return r.Status400(c, problemInvalidBrandingAssetKind)
	}
	file, err := c.FormFile("file")
	if err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "Specify an image file."))
	}
	src, err := file.Open()
	if err != nil {
		return err
	}
	data, err := io.ReadAll(io.LimitReader(src, tenancyusecases.MaxTenantBrandingAssetBytes+1))
	if closeErr := src.Close(); closeErr != nil && err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	objectKey, err := spec.NewUUIDv4()
	if err != nil {
		return err
	}
	assetURL := support.TenantRoute(c, "/tenant-branding-assets/"+string(kind)+"/"+objectKey)
	branding, err := tenancyusecases.UploadBrandingAsset(c.Request().Context(), d.BrandingRepo, d.BrandingAssetStore, actor.TenantID, tenancyusecases.UploadBrandingAssetInput{
		Kind: kind, ObjectKey: objectKey, Data: data, URL: assetURL, Now: clock.Now(),
	})
	if body, ok := brandingRejected(err); ok {
		return r.Status400(c, body)
	}
	if err != nil {
		return err
	}
	if d.Emit != nil {
		d.Emit(&tenancydomain.TenantBrandingUpdated{
			At: clock.Now(), ActorUserID: actor.ID, TenantID: actor.TenantID, ChangedFields: []string{string(kind)},
		})
	}
	return r.Status200(c, contract.JSON(map[string]any{"branding": toBrandingResponse(branding)}))
}

func (d Deps) handleDeleteBrandingAsset(c *echo.Context) error {
	r := contract.DeleteTenantBrandingAsset{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.requireTenantAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	kind := tenancydomain.TenantBrandingAssetKind(c.Param("kind"))
	if !kind.Valid() {
		return r.Status400(c, problemInvalidBrandingAssetKind)
	}
	branding, err := tenancyusecases.DeleteBrandingAsset(
		c.Request().Context(), d.BrandingRepo, d.BrandingAssetStore, actor.TenantID, kind, clock.Now(),
	)
	if body, ok := brandingRejected(err); ok {
		return r.Status400(c, body)
	}
	if err != nil {
		return err
	}
	if d.Emit != nil {
		d.Emit(&tenancydomain.TenantBrandingUpdated{
			At: clock.Now(), ActorUserID: actor.ID, TenantID: actor.TenantID, ChangedFields: []string{string(kind)},
		})
	}
	return r.Status200(c, contract.JSON(map[string]any{"branding": toBrandingResponse(branding)}))
}
