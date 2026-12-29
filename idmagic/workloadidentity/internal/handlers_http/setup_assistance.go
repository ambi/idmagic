package handlers_http

import (
	"strings"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	workloadusecases "github.com/ambi/idmagic/idmagic/workloadidentity/internal/usecases"
	"github.com/labstack/echo/v5"
)

type updateBindingRequest struct {
	SubjectPattern *string `json:"subject_pattern"`
	AgentID        *string `json:"agent_id"`
}

func (d Deps) handleUpdateBinding(c *echo.Context) error {
	r := contract.UpdateAgentWorkloadBinding{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req updateBindingRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	binding, err := workloadusecases.UpdateAgentWorkloadBinding(c.Request().Context(), d.adminBindingDeps(), c.Param("binding_id"), workloadusecases.UpdateAgentWorkloadBindingInput{SubjectPattern: req.SubjectPattern, AgentID: req.AgentID}, clock.Now())
	if body, ok := workloadRequestInvalid(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := workloadMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := workloadConflict(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := invalidWorkload(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toBindingResponse(binding)))
}

type previewBindingsRequest struct {
	Subject          *string `json:"subject"`
	SubjectPattern   *string `json:"subject_pattern"`
	ExcludeBindingID string  `json:"exclude_binding_id"`
}

type previewBindingsResponse struct {
	Matches          []bindingResponse `json:"matches"`
	PossibleOverlaps []bindingResponse `json:"possible_overlaps"`
	CandidateMatches *bool             `json:"candidate_matches,omitempty"`
}

func (d Deps) handlePreviewBindings(c *echo.Context) error {
	r := contract.PreviewAgentWorkloadBindings{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req previewBindingsRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	result, err := workloadusecases.PreviewAgentWorkloadBindings(c.Request().Context(), d.adminBindingDeps(), c.Param("trust_bundle_id"), workloadusecases.PreviewAgentWorkloadBindingsInput{Subject: req.Subject, SubjectPattern: req.SubjectPattern, ExcludeBindingID: req.ExcludeBindingID})
	if body, ok := workloadRequestInvalid(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := workloadMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	out := previewBindingsResponse{Matches: make([]bindingResponse, len(result.Matches)), PossibleOverlaps: make([]bindingResponse, len(result.PossibleOverlaps)), CandidateMatches: result.CandidateMatches}
	for i, b := range result.Matches {
		out.Matches[i] = toBindingResponse(b)
	}
	for i, b := range result.PossibleOverlaps {
		out.PossibleOverlaps[i] = toBindingResponse(b)
	}
	return r.Status200(c, contract.JSON(out))
}

type (
	issuerMetadataRequest struct {
		Issuer string `json:"issuer"`
	}
	issuerMetadataResponse struct {
		Issuer  string `json:"issuer"`
		JWKSURI string `json:"jwks_uri"`
	}
)

func (d Deps) handleDiscoverIssuerMetadata(c *echo.Context) error {
	r := contract.DiscoverWorkloadIssuerMetadata{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req issuerMetadataRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil || strings.TrimSpace(req.Issuer) == "" {
		return r.Status400(c, contract.Problem("invalid_request", "issuer is required."))
	}
	issuer := strings.TrimSpace(req.Issuer)
	uri, err := d.lookup.Issuer(c.Request().Context(), issuer)
	if err != nil {
		return r.Status400(c, contract.Problem("workload_issuer_metadata_invalid", "Could not fetch valid issuer metadata. Check the issuer URL."))
	}
	return r.Status200(c, contract.JSON(issuerMetadataResponse{Issuer: issuer, JWKSURI: uri}))
}

type (
	githubRepositoryRequest struct {
		Repository string `json:"repository"`
	}
	githubRepositoryResponse struct {
		Repository   string `json:"repository"`
		RepositoryID int64  `json:"repository_id"`
		OwnerID      int64  `json:"owner_id"`
	}
)

func (d Deps) handleFindGitHubRepository(c *echo.Context) error {
	r := contract.FindGitHubRepository{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req githubRepositoryRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil || strings.TrimSpace(req.Repository) == "" {
		return r.Status400(c, contract.Problem("invalid_request", "repository is required."))
	}
	found, err := d.lookup.GitHubRepository(c.Request().Context(), strings.TrimSpace(req.Repository))
	if err != nil {
		return r.Status400(c, contract.Problem("github_repository_unavailable", "Could not read the repository from GitHub. Private repositories cannot be read."))
	}
	return r.Status200(c, contract.JSON(githubRepositoryResponse{Repository: found.FullName, RepositoryID: found.ID, OwnerID: found.OwnerID}))
}
