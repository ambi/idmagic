package handlers_http

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	claimports "github.com/ambi/idmagic/backend/claimmapping/ports"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"

	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	wsfeddomain "github.com/ambi/idmagic/backend/wsfederation/domain"

	"github.com/labstack/echo/v5"
)

const defaultEntraReplyURL = "https://login.microsoftonline.com/login.srf"

type configureEntraRequest struct {
	Domain                string `json:"domain"`
	IssuerURI             string `json:"issuer_uri"`
	SourceAnchorAttribute string `json:"source_anchor_attribute"`
	ReplyURL              string `json:"reply_url"`
	EntraTenantID         string `json:"entra_tenant_id"`
}

func (r configureEntraRequest) validate() error {
	switch {
	case strings.TrimSpace(r.Domain) == "":
		return errBadRequest("domain is required")
	case strings.Contains(strings.TrimSpace(r.Domain), "://"):
		return errBadRequest("domain must be a verified DNS domain, not a URL")
	}
	if strings.TrimSpace(r.SourceAnchorAttribute) == "" {
		return errBadRequest("source_anchor_attribute is required")
	}
	if strings.TrimSpace(r.ReplyURL) != "" {
		parsed, err := url.Parse(strings.TrimSpace(r.ReplyURL))
		if err != nil || parsed.Scheme == "" || parsed.Host == "" {
			return errBadRequest("reply_url must be an absolute URL")
		}
	}
	if _, err := wsfeddomain.NormalizeEntraTenantID(r.EntraTenantID); err != nil {
		return errBadRequest("entra_tenant_id must be a GUID")
	}
	return nil
}

func (d Deps) handleConfigureEntraFederation(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req configureEntraRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON body is invalid.")
	}
	if err := req.validate(); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
	}

	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	sourceAttr := strings.TrimSpace(req.SourceAnchorAttribute)

	passive := support.TenantURL(c, "/wsfed", d.Issuer)
	active := support.TenantURL(c, "/trust/usernamemixed", d.Issuer)
	mex := support.TenantURL(c, "/trust/mex", d.Issuer)
	domain := strings.ToLower(strings.TrimSpace(req.Domain))
	issuerURI := strings.TrimSpace(req.IssuerURI)
	if issuerURI == "" {
		issuerURI = "urn:idmagic:entra:" + domain
	}
	entraTenantID, _ := wsfeddomain.NormalizeEntraTenantID(req.EntraTenantID)
	replyURL := strings.TrimSpace(req.ReplyURL)
	if replyURL == "" {
		replyURL = defaultEntraReplyURL
	}

	now := time.Now().UTC()
	existing, err := d.WsFedRPRepo.FindByWtrealm(ctx, tenantID, wsfeddomain.EntraRealm)
	if err != nil {
		return err
	}
	domainPair := wsfeddomain.EntraDomainFederation{Domain: domain, IssuerURI: issuerURI, EntraTenantID: entraTenantID}
	var configured wsfeddomain.EntraFederationProfile
	if existing != nil && existing.EntraProfile != nil {
		configured = *existing.EntraProfile
	}
	profile, added, err := configured.WithDomain(domainPair, sourceAttr)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
	}
	if handled, err := d.refuseUnusableSourceAnchors(c, profile); handled {
		return err
	}
	unfederated, err := d.unfederatedSourceUsers(c, profile)
	if err != nil {
		return err
	}
	profile.ImmutableIDAttribute = wsfeddomain.EntraImmutableIDAttribute
	profile.PassiveLogOnURI = passive
	profile.ActiveLogOnURI = active
	profile.MetadataExchangeURI = mex
	rp := &wsfeddomain.WsFedRelyingParty{
		TenantID:     tenantID,
		Wtrealm:      wsfeddomain.EntraRealm,
		DisplayName:  "Microsoft Entra federation",
		ReplyURLs:    []string{replyURL},
		Audience:     wsfeddomain.EntraRealm,
		TokenType:    wsfeddomain.TokenTypeSAML11,
		ClaimPolicy:  wsfeddomain.BuildEntraClaimPolicy(),
		EntraProfile: &profile,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	if existing != nil {
		rp.ApplicationID = existing.ApplicationID
		rp.CreatedAt = existing.CreatedAt
	}
	status := http.StatusOK
	if added {
		status = http.StatusCreated
	}
	if d.FederationSigner == nil {
		return fmt.Errorf("federation signing certificate unavailable")
	}
	signer, err := d.FederationSigner.Resolve(ctx)
	if err != nil {
		return err
	}
	if signer == nil || signer.Certificate() == nil {
		return fmt.Errorf("federation signing certificate unavailable")
	}
	preparedCertificate, err := d.FederationSigner.PreparedCertificate(ctx)
	if err != nil {
		return err
	}
	settings := wsfeddomain.ExpectedEntraSettings(profile, domainPair, signer.Certificate(), preparedCertificate).GraphParameters()
	// 新しく加えたドメインに、RP を削除する前の観測を一致として示さない。RP の保存より先に消すので、
	// 保存に失敗しても未確認へ倒れる。
	if added {
		if err := d.EntraObservations.Delete(ctx, tenantID, domain); err != nil {
			return err
		}
	}
	if err := d.relyingParties().SaveEntra(ctx, rp); err != nil {
		return err
	}
	d.emit(&wsfeddomain.EntraFederationConfigured{At: now, TenantID: tenantID, Domain: domain, IssuerURI: issuerURI})

	body := map[string]any{
		"profile":           rp.EntraProfile,
		"relying_party":     rp,
		"powershell":        settings,
		"commands":          entraPowerShellCommands(domain, settings),
		"known_limitations": []map[string]string{{"code": "hybrid_join_not_supported"}},
	}
	if unfederated.UserCount > 0 {
		body["unfederated_source_users"] = unfederated
	}
	return support.NoStoreJSON(c, status, body)
}

// unfederatedSourceUsersBody は、UPN がフェデレーションしない取り込み元の User の件数と先頭のユーザー名である。
type unfederatedSourceUsersBody struct {
	UserCount       int      `json:"user_count"`
	SampleUsernames []string `json:"sample_usernames"`
}

// unfederatedSourceUsers は、取り込み元の管理下の User のうち、構成した後の profile で UPN がどの
// ドメインにも属さない User を数える。取り込み元が配線されていなければ 0 件を返す。
func (d Deps) unfederatedSourceUsers(c *echo.Context, profile wsfeddomain.EntraFederationProfile) (unfederatedSourceUsersBody, error) {
	if d.SourceOwnership == nil {
		return unfederatedSourceUsersBody{}, nil
	}
	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	users, err := d.UserRepo.FindAll(ctx, tenantID)
	if err != nil {
		return unfederatedSourceUsersBody{}, err
	}
	ids := make([]string, len(users))
	for i, user := range users {
		ids[i] = user.ID
	}
	managed, err := d.SourceOwnership.SourceManagedUserIDs(ctx, tenantID, ids)
	if err != nil {
		return unfederatedSourceUsersBody{}, err
	}
	var sourced []*userdomain.User
	for _, user := range users {
		if managed[user.ID] {
			sourced = append(sourced, user)
		}
	}
	count, sample := wsfeddomain.UnfederatedUsers(profile, sourced)
	return unfederatedSourceUsersBody{UserCount: count, SampleUsernames: sample}, nil
}

// sourceAnchorValueProblem は、値に問題のある利用者の件数と先頭のユーザー名を載せた Problem Details である。
type sourceAnchorValueProblem struct {
	support.Problem
	UserCount       int      `json:"user_count"`
	SampleUsernames []string `json:"sample_usernames"`
}

// refuseUnusableSourceAnchors は、構成した後の profile の sourceAnchor の属性の定義と、UPN が
// フェデレーションするドメインの利用者の値を確かめ、使えなければ 422 を書いて handled を返す。
func (d Deps) refuseUnusableSourceAnchors(c *echo.Context, profile wsfeddomain.EntraFederationProfile) (bool, error) {
	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	defs, err := claimports.ResolveTenantAttributeDefs(ctx, tenantID, d.AttrSchemaRepo)
	if err != nil {
		return true, err
	}
	switch err := wsfeddomain.CheckEntraSourceAnchorAttribute(defs, &profile); {
	case errors.Is(err, wsfeddomain.ErrSourceAnchorNotUnique):
		return true, support.WriteProblem(c, http.StatusUnprocessableEntity, "source_anchor_not_unique", "The sourceAnchor attribute must be unique in the attribute schema.")
	case errors.Is(err, wsfeddomain.ErrSourceAnchorEditable):
		return true, support.WriteProblem(c, http.StatusUnprocessableEntity, "source_anchor_editable", "The sourceAnchor attribute must not be editable by the user.")
	}
	users, err := d.UserRepo.FindAll(ctx, tenantID)
	if err != nil {
		return true, err
	}
	problem := wsfeddomain.CheckEntraSourceAnchorValues(profile, users)
	if problem == nil {
		return false, nil
	}
	code, detail := "source_anchor_invalid", "Some federated users have a sourceAnchor value that cannot be an ImmutableID."
	if errors.Is(problem.Err, wsfeddomain.ErrSourceAnchorMissing) {
		code, detail = "source_anchor_missing", "Some federated users have no sourceAnchor value."
	}
	return true, support.WriteProblemBody(c, http.StatusUnprocessableEntity, sourceAnchorValueProblem{
		Problem:         support.NewProblem(c, http.StatusUnprocessableEntity, code, detail),
		UserCount:       problem.UserCount,
		SampleUsernames: problem.SampleUsernames,
	})
}
