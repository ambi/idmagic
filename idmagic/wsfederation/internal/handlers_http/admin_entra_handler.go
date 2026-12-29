package handlers_http

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	claimports "github.com/ambi/idmagic/idmagic/claimmapping/ports"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"

	"github.com/labstack/echo/v5"
)

type configureEntraRequest struct {
	Domain                string `json:"domain"`
	IssuerURI             string `json:"issuer_uri"`
	SourceAnchorAttribute string `json:"source_anchor_attribute"`
	ReplyURL              string `json:"reply_url"`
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
	return nil
}

func (d Deps) handleConfigureEntraFederation(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	r := contract.ConfigureEntraFederation{}
	var req configureEntraRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON body is invalid."))
	}
	if err := req.validate(); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", err.Error()))
	}

	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	applicationID := c.Param("application_id")
	sourceAttr := strings.TrimSpace(req.SourceAnchorAttribute)
	endpoints := entraEndpoints(c, d.Issuer, applicationID)
	domain := strings.ToLower(strings.TrimSpace(req.Domain))
	issuerURI := strings.TrimSpace(req.IssuerURI)
	if issuerURI == "" {
		issuerURI = "urn:idmagic:entra:" + domain
	}
	replyURL := strings.TrimSpace(req.ReplyURL)
	if replyURL == "" {
		replyURL = wsfeddomain.DefaultEntraReplyURL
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

	now := clock.Now()
	var (
		saved       *wsfeddomain.WsFedRelyingParty
		domainPair  wsfeddomain.EntraDomainFederation
		added       bool
		unfederated unfederatedSourceUsersBody
	)
	err = d.WsFedRPRepo.UpdateEntra(ctx, tenantID, applicationID, func(rp *wsfeddomain.WsFedRelyingParty, others []*wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
		if rp == nil || rp.EntraProfile == nil {
			return wsfedports.RelyingPartyUnchanged, errEntraApplicationNotFound
		}
		pair := wsfeddomain.EntraDomainFederation{Domain: domain, IssuerURI: issuerURI}
		otherProfiles := make([]wsfeddomain.EntraFederationProfile, 0, len(others))
		for _, other := range others {
			otherProfiles = append(otherProfiles, *other.EntraProfile)
		}
		if err := wsfeddomain.CheckEntraDomainAvailable(pair, otherProfiles); err != nil {
			return wsfedports.RelyingPartyUnchanged, err
		}
		profile, isNew, err := rp.EntraProfile.WithDomain(pair, sourceAttr)
		if err != nil {
			return wsfedports.RelyingPartyUnchanged, err
		}
		if err := d.checkSourceAnchors(ctx, tenantID, profile); err != nil {
			return wsfedports.RelyingPartyUnchanged, err
		}
		if unfederated, err = d.unfederatedSourceUsers(ctx, tenantID, profile); err != nil {
			return wsfedports.RelyingPartyUnchanged, err
		}
		profile.ImmutableIDAttribute = wsfeddomain.EntraImmutableIDAttribute
		profile.PassiveLogOnURI = endpoints.passive
		profile.ActiveLogOnURI = endpoints.active
		profile.MetadataExchangeURI = endpoints.mex
		rp.EntraProfile = &profile
		rp.ReplyURLs = []string{replyURL}
		rp.ClaimPolicy = wsfeddomain.BuildEntraClaimPolicy()
		rp.UpdatedAt = now
		if err := rp.Validate(); err != nil {
			return wsfedports.RelyingPartyUnchanged, err
		}
		// 新しく加えたドメインに、以前に構成したときの観測を一致として示さない。保存より先に消すので、
		// 保存に失敗しても未確認へ倒れる。
		if isNew {
			if err := d.EntraObservations.Delete(ctx, tenantID, domain); err != nil {
				return wsfedports.RelyingPartyUnchanged, err
			}
		}
		for _, configured := range profile.Domains {
			if configured.Domain == domain {
				domainPair = configured
			}
		}
		saved, added = rp, isNew
		return wsfedports.RelyingPartySaved, nil
	})
	var refusal *sourceAnchorRefusal
	switch {
	case errors.As(err, &refusal):
		return r.Status422(c, refusal.body())
	case errors.Is(err, errEntraApplicationNotFound):
		return r.Status404(c, problemEntraApplicationNotFound)
	case errors.Is(err, wsfeddomain.ErrEntraDomainInUse), errors.Is(err, wsfeddomain.ErrEntraIssuerInUse),
		errors.Is(err, wsfeddomain.ErrEntraSourceAnchorChanged):
		return r.Status400(c, contract.Problem("invalid_request", err.Error()))
	case err != nil:
		return err
	}
	d.emit(&wsfeddomain.EntraFederationConfigured{At: now, TenantID: tenantID, Domain: domain, IssuerURI: issuerURI})

	settings := wsfeddomain.ExpectedEntraSettings(*saved.EntraProfile, domainPair, signer.Certificate(), preparedCertificate).GraphParameters()
	body := entraFederationConfigured{
		Profile:          toEntraFederationProfileResponse(saved.EntraProfile),
		RelyingParty:     toRelyingPartyResponse(saved),
		PowerShell:       settings,
		Commands:         entraPowerShellCommands(domain, settings),
		KnownLimitations: []map[string]string{{"code": "hybrid_join_not_supported"}},
	}
	if unfederated.UserCount > 0 {
		body.UnfederatedSourceUsers = &unfederated
	}
	if added {
		return r.Status201(c, contract.JSON(body))
	}
	return r.Status200(c, contract.JSON(body))
}

// entraFederationConfigured は、Entra のフェデレーションを構成した結果である。
type entraFederationConfigured struct {
	Profile                *entraFederationProfileResponse `json:"profile"`
	RelyingParty           *relyingPartyResponse           `json:"relying_party"`
	PowerShell             map[string]string               `json:"powershell"`
	Commands               powerShellCommands              `json:"commands"`
	KnownLimitations       []map[string]string             `json:"known_limitations"`
	UnfederatedSourceUsers *unfederatedSourceUsersBody     `json:"unfederated_source_users,omitempty"`
}

// errEntraApplicationNotFound は、経路のアプリが Microsoft 365 の Application でないことを表す。
var errEntraApplicationNotFound = errors.New("entra federation: the application is not a Microsoft 365 application")

var problemEntraApplicationNotFound = contract.Problem("not_found", "The application is not a Microsoft 365 application.")

func writeEntraApplicationNotFound(c *echo.Context) error {
	return support.WriteProblem(c, http.StatusNotFound, "not_found", "The application is not a Microsoft 365 application.")
}

// entraEndpointSet は、Microsoft 365 の Application ごとの受動、能動、MEX のエンドポイントである。
type entraEndpointSet struct{ passive, active, mex string }

// entraEndpoints は、Entra はどのテナントでも同じ realm を送るので、アプリの ID を経路に含むエンドポイントを返す。
func entraEndpoints(c *echo.Context, issuer, applicationID string) entraEndpointSet {
	base := "/wsfed/entra/" + url.PathEscape(applicationID)
	return entraEndpointSet{
		passive: support.TenantURL(c, base, issuer),
		active:  support.TenantURL(c, base+"/trust/usernamemixed", issuer),
		mex:     support.TenantURL(c, base+"/trust/mex", issuer),
	}
}

// unfederatedSourceUsersBody は、UPN がフェデレーションしない取り込み元の User の件数と先頭のユーザー名である。
type unfederatedSourceUsersBody struct {
	UserCount       int      `json:"user_count"`
	SampleUsernames []string `json:"sample_usernames"`
}

// unfederatedSourceUsers は、取り込み元の管理下の User のうち、構成した後の profile で UPN がどの
// ドメインにも属さない User を数える。取り込み元が配線されていなければ 0 件を返す。
func (d Deps) unfederatedSourceUsers(ctx context.Context, tenantID string, profile wsfeddomain.EntraFederationProfile) (unfederatedSourceUsersBody, error) {
	if d.SourceOwnership == nil {
		return unfederatedSourceUsersBody{}, nil
	}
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

// sourceAnchorRefusal は、sourceAnchor が ImmutableID に使えないことを表す 422 の拒否である。構成は
// 行を固定した更新の中で確かめるので、応答は更新を終えた後に書く。
type sourceAnchorRefusal struct {
	code, detail string
	values       *wsfeddomain.SourceAnchorValueProblem
}

func (r *sourceAnchorRefusal) Error() string { return r.code }

func (r *sourceAnchorRefusal) body() contract.Body {
	if r.values == nil {
		return contract.Problem(r.code, r.detail)
	}
	values := r.values
	return contract.ProblemWith(r.code, r.detail, func(problem support.Problem) any {
		return sourceAnchorValueProblem{Problem: problem, UserCount: values.UserCount, SampleUsernames: values.SampleUsernames}
	})
}

// checkSourceAnchors は、構成した後の profile の sourceAnchor の属性の定義と、UPN がフェデレーション
// するドメインの利用者の値を確かめ、使えなければ sourceAnchorRefusal を返す。
func (d Deps) checkSourceAnchors(ctx context.Context, tenantID string, profile wsfeddomain.EntraFederationProfile) error {
	defs, err := claimports.ResolveTenantAttributeDefs(ctx, tenantID, d.AttrSchemaRepo)
	if err != nil {
		return err
	}
	switch err := wsfeddomain.CheckEntraSourceAnchorAttribute(defs, &profile); {
	case errors.Is(err, wsfeddomain.ErrSourceAnchorNotUnique):
		return &sourceAnchorRefusal{code: "source_anchor_not_unique", detail: "The sourceAnchor attribute must be unique in the attribute schema."}
	case errors.Is(err, wsfeddomain.ErrSourceAnchorEditable):
		return &sourceAnchorRefusal{code: "source_anchor_editable", detail: "The sourceAnchor attribute must not be editable by the user."}
	}
	users, err := d.UserRepo.FindAll(ctx, tenantID)
	if err != nil {
		return err
	}
	problem := wsfeddomain.CheckEntraSourceAnchorValues(profile, users)
	if problem == nil {
		return nil
	}
	refusal := &sourceAnchorRefusal{code: "source_anchor_invalid", detail: "Some federated users have a sourceAnchor value that cannot be an ImmutableID.", values: problem}
	if errors.Is(problem.Err, wsfeddomain.ErrSourceAnchorMissing) {
		refusal.code, refusal.detail = "source_anchor_missing", "Some federated users have no sourceAnchor value."
	}
	return refusal
}
