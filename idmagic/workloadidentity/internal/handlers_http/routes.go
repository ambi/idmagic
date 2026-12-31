// Package handlers_http は WorkloadIdentity モジュールの管理 API を
// 所有する。federation provider (WorkloadTrustBundle) と subject mapping
// (AgentWorkloadBinding) の CRUD を、テナント解決済みグループに登録する。
package handlers_http

import (
	"context"
	"errors"
	"time"

	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadports "github.com/ambi/idmagic/idmagic/workloadidentity/internal/ports"
	workloadusecases "github.com/ambi/idmagic/idmagic/workloadidentity/internal/usecases"

	"github.com/labstack/echo/v5"
)

type Deps struct {
	support.Deps
	*support.Authenticator
	TrustBundleRepo workloadports.WorkloadTrustBundleRepository
	BindingRepo     workloadports.AgentWorkloadBindingRepository
	AgentRepo       agentports.AgentRepository
	WAG             workloadusecases.WAG
	// FetchJWKS performs the live JWKS lookup for RefreshWorkloadTrustBundleJWKS
	// and is also the source for WorkloadVerifier's own cache (composition root
	// wires the same adapter to both).
	FetchJWKS func(ctx context.Context, bundle *workloaddomain.WorkloadTrustBundle) ([]map[string]any, error)
	lookup    Lookups
}

// Lookups は、入力の候補を外部から読む取得である。結果は保存しない。
type Lookups struct {
	// Issuer は発行者の Discovery 文書を検証し、JWKS URI を返す (REQ-WORKLOADIDENTITY-015)。
	Issuer func(ctx context.Context, issuer string) (jwksURI string, err error)
	// GitHubRepository は公開リポジトリの ID を返す (REQ-WORKLOADIDENTITY-027)。
	GitHubRepository func(ctx context.Context, repository string) (workloaddomain.GitHubRepository, error)
}

func (d Deps) adminDeps() workloadusecases.AdminWorkloadIdentityDeps {
	return workloadusecases.AdminWorkloadIdentityDeps{
		TrustBundleRepo: d.TrustBundleRepo, BindingRepo: d.BindingRepo,
		FetchJWKS: d.FetchJWKS, Emit: d.Emit,
	}
}

func (d Deps) adminBindingDeps() workloadusecases.AdminAgentWorkloadBindingDeps {
	return workloadusecases.AdminAgentWorkloadBindingDeps{AdminWorkloadIdentityDeps: d.adminDeps(), AgentRepo: d.AgentRepo}
}

// RegisterRoutes はテナント解決済みグループに WorkloadIdentity 管理 API を登録する。
func RegisterRoutes(g *echo.Group, d Deps, lookup Lookups) {
	d.lookup = lookup
	registerWAGRoutes(g, d)
	g.POST("/api/admin/v1/workload-identity/issuer-metadata", d.handleDiscoverIssuerMetadata)
	g.POST("/api/admin/v1/workload-identity/github-repository", d.handleFindGitHubRepository)
	g.POST("/api/admin/v1/workload-identity/trust-bundles/:trust_bundle_id/bindings/preview", d.handlePreviewBindings)
	g.PATCH("/api/admin/v1/workload-identity/bindings/:binding_id", d.handleUpdateBinding)
	g.GET("/api/admin/v1/workload-identity/trust-bundles", d.handleListTrustBundles)
	g.POST("/api/admin/v1/workload-identity/trust-bundles", d.handleRegisterTrustBundle)
	g.GET("/api/admin/v1/workload-identity/trust-bundles/:trust_bundle_id", d.handleGetTrustBundle)
	g.PATCH("/api/admin/v1/workload-identity/trust-bundles/:trust_bundle_id", d.handleUpdateTrustBundle)
	g.POST("/api/admin/v1/workload-identity/trust-bundles/:trust_bundle_id/disable", d.handleDisableTrustBundle)
	g.POST("/api/admin/v1/workload-identity/trust-bundles/:trust_bundle_id/enable", d.handleEnableTrustBundle)
	g.DELETE("/api/admin/v1/workload-identity/trust-bundles/:trust_bundle_id", d.handleDeleteTrustBundle)
	g.POST("/api/admin/v1/workload-identity/trust-bundles/:trust_bundle_id/refresh", d.handleRefreshTrustBundleJWKS)
	g.GET("/api/admin/v1/workload-identity/trust-bundles/:trust_bundle_id/bindings", d.handleListBindings)
	g.POST("/api/admin/v1/workload-identity/trust-bundles/:trust_bundle_id/bindings", d.handleCreateBinding)
	g.POST("/api/admin/v1/workload-identity/bindings/:binding_id/disable", d.handleDisableBinding)
	g.POST("/api/admin/v1/workload-identity/bindings/:binding_id/enable", d.handleEnableBinding)
	g.DELETE("/api/admin/v1/workload-identity/bindings/:binding_id", d.handleDeleteBinding)
}

// ---- WorkloadTrustBundle ----

type trustBundleResponse struct {
	ID                        string     `json:"id"`
	TenantID                  string     `json:"tenant_id"`
	Name                      string     `json:"name"`
	Profile                   string     `json:"profile"`
	TrustDomain               string     `json:"trust_domain"`
	Issuer                    string     `json:"issuer,omitempty"`
	JWKSURI                   *string    `json:"jwks_uri,omitempty"`
	HasInlineJWKS             bool       `json:"has_inline_jwks"`
	AcceptedAudiences         []string   `json:"accepted_audiences"`
	MaxSubjectTokenTTLSeconds int        `json:"max_subject_token_ttl_seconds"`
	IncludeSubjectInTokens    bool       `json:"include_subject_in_tokens"`
	Status                    string     `json:"status"`
	CreatedAt                 time.Time  `json:"created_at"`
	UpdatedAt                 *time.Time `json:"updated_at,omitempty"`
	JWKSCachedAt              *time.Time `json:"jwks_cached_at,omitempty"`
}

func toTrustBundleResponse(b *workloaddomain.WorkloadTrustBundle) trustBundleResponse {
	audiences := b.AcceptedAudiences
	if audiences == nil {
		audiences = []string{}
	}
	return trustBundleResponse{
		ID: b.ID, TenantID: b.TenantID, Name: b.Name, Profile: string(b.Profile), TrustDomain: b.TrustDomain,
		Issuer: b.Issuer, JWKSURI: b.JWKSURI, HasInlineJWKS: b.JWKS != nil, AcceptedAudiences: audiences,
		MaxSubjectTokenTTLSeconds: b.MaxSubjectTokenTTLSeconds, IncludeSubjectInTokens: b.IncludeSubjectInTokens,
		Status:    string(b.Status),
		CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt, JWKSCachedAt: b.JWKSCachedAt,
	}
}

type registerTrustBundleRequest struct {
	Name                      string         `json:"name"`
	Profile                   string         `json:"profile"`
	TrustDomain               string         `json:"trust_domain"`
	Issuer                    string         `json:"issuer"`
	JWKSURI                   *string        `json:"jwks_uri"`
	JWKS                      map[string]any `json:"jwks"`
	AcceptedAudiences         []string       `json:"accepted_audiences"`
	MaxSubjectTokenTTLSeconds *int           `json:"max_subject_token_ttl_seconds"`
	IncludeSubjectInTokens    bool           `json:"include_subject_in_tokens"`
}

type updateTrustBundleRequest struct {
	Name                      *string        `json:"name"`
	JWKSURI                   *string        `json:"jwks_uri"`
	JWKS                      map[string]any `json:"jwks"`
	AcceptedAudiences         []string       `json:"accepted_audiences"`
	MaxSubjectTokenTTLSeconds *int           `json:"max_subject_token_ttl_seconds"`
	IncludeSubjectInTokens    *bool          `json:"include_subject_in_tokens"`
}

func (d Deps) handleListTrustBundles(c *echo.Context) error {
	r := contract.ListWorkloadTrustBundles{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	bundles, err := workloadusecases.ListWorkloadTrustBundles(c.Request().Context(), d.adminDeps())
	if err != nil {
		return err
	}
	out := make([]trustBundleResponse, len(bundles))
	for i, b := range bundles {
		out[i] = toTrustBundleResponse(b)
	}
	return r.Status200(c, contract.JSON(map[string]any{"trust_bundles": out}))
}

func (d Deps) handleGetTrustBundle(c *echo.Context) error {
	r := contract.GetWorkloadTrustBundle{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	bundle, err := workloadusecases.GetWorkloadTrustBundle(c.Request().Context(), d.adminDeps(), c.Param("trust_bundle_id"))
	if body, ok := workloadMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(toTrustBundleResponse(bundle)))
}

func (d Deps) handleRegisterTrustBundle(c *echo.Context) error {
	r := contract.RegisterWorkloadTrustBundle{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req registerTrustBundleRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	bundle, err := workloadusecases.RegisterWorkloadTrustBundle(c.Request().Context(), d.adminDeps(), workloadusecases.RegisterWorkloadTrustBundleInput{
		Name: req.Name, Profile: workloaddomain.WorkloadTrustBundleProfile(req.Profile), TrustDomain: req.TrustDomain,
		Issuer: req.Issuer, JWKSURI: req.JWKSURI,
		JWKS: req.JWKS, AcceptedAudiences: req.AcceptedAudiences, MaxSubjectTokenTTLSeconds: req.MaxSubjectTokenTTLSeconds,
		IncludeSubjectInTokens: req.IncludeSubjectInTokens,
	}, clock.Now())
	if body, ok := workloadRequestInvalid(err); ok {
		return r.Status400(c, body)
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
	return r.Status201(c, contract.JSON(toTrustBundleResponse(bundle)))
}

func (d Deps) handleUpdateTrustBundle(c *echo.Context) error {
	r := contract.UpdateWorkloadTrustBundle{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req updateTrustBundleRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	bundle, err := workloadusecases.UpdateWorkloadTrustBundle(c.Request().Context(), d.adminDeps(), c.Param("trust_bundle_id"), workloadusecases.UpdateWorkloadTrustBundleInput{
		Name: req.Name, JWKSURI: req.JWKSURI, JWKS: req.JWKS, AcceptedAudiences: req.AcceptedAudiences,
		MaxSubjectTokenTTLSeconds: req.MaxSubjectTokenTTLSeconds, IncludeSubjectInTokens: req.IncludeSubjectInTokens,
	}, clock.Now())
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
	return r.Status200(c, contract.JSON(toTrustBundleResponse(bundle)))
}

func (d Deps) handleDisableTrustBundle(c *echo.Context) error {
	return d.changeTrustBundleStatus(c, contract.DisableWorkloadTrustBundle{}, func(id string, now time.Time) error {
		_, err := workloadusecases.DisableWorkloadTrustBundle(c.Request().Context(), d.adminDeps(), id, now)
		return err
	})
}

func (d Deps) handleEnableTrustBundle(c *echo.Context) error {
	return d.changeTrustBundleStatus(c, contract.EnableWorkloadTrustBundle{}, func(id string, now time.Time) error {
		_, err := workloadusecases.EnableWorkloadTrustBundle(c.Request().Context(), d.adminDeps(), id, now)
		return err
	})
}

func (d Deps) handleDeleteTrustBundle(c *echo.Context) error {
	return d.changeTrustBundleStatus(c, contract.DeleteWorkloadTrustBundle{}, func(id string, now time.Time) error {
		return workloadusecases.DeleteWorkloadTrustBundle(c.Request().Context(), d.adminDeps(), id, now)
	})
}

// statusChangeResponses は、信頼バンドルと結び付けを無効、有効、削除にする操作の型が満たす。
type statusChangeResponses interface {
	Status204(c *echo.Context, body contract.Body) error
	Status404(c *echo.Context, body contract.Body) error
}

func (d Deps) changeTrustBundleStatus(c *echo.Context, r statusChangeResponses, action func(id string, now time.Time) error) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err := action(c.Param("trust_bundle_id"), clock.Now())
	if body, ok := workloadMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

type refreshTrustBundleResponse struct {
	Reachable    bool       `json:"reachable"`
	KeyCount     int        `json:"key_count,omitempty"`
	JWKSCachedAt *time.Time `json:"jwks_cached_at,omitempty"`
}

func (d Deps) handleRefreshTrustBundleJWKS(c *echo.Context) error {
	r := contract.RefreshWorkloadTrustBundleJWKS{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	res, err := workloadusecases.RefreshWorkloadTrustBundleJWKS(c.Request().Context(), d.adminDeps(), c.Param("trust_bundle_id"), clock.Now())
	if body, ok := workloadMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(refreshTrustBundleResponse{
		Reachable: res.Reachable, KeyCount: res.KeyCount, JWKSCachedAt: res.JWKSCachedAt,
	}))
}

// ---- AgentWorkloadBinding ----

type bindingResponse struct {
	ID             string     `json:"id"`
	TenantID       string     `json:"tenant_id"`
	TrustBundleID  string     `json:"trust_bundle_id"`
	SubjectPattern string     `json:"subject_pattern"`
	AgentID        string     `json:"agent_id"`
	Status         string     `json:"status"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      *time.Time `json:"updated_at,omitempty"`
	DisabledAt     *time.Time `json:"disabled_at,omitempty"`
}

func toBindingResponse(b *workloaddomain.AgentWorkloadBinding) bindingResponse {
	return bindingResponse{
		ID: b.ID, TenantID: b.TenantID, TrustBundleID: b.TrustBundleID, SubjectPattern: b.SubjectPattern,
		AgentID: b.AgentID, Status: string(b.Status), CreatedAt: b.CreatedAt, UpdatedAt: b.UpdatedAt,
		DisabledAt: b.DisabledAt,
	}
}

type createBindingRequest struct {
	SubjectPattern string `json:"subject_pattern"`
	AgentID        string `json:"agent_id"`
}

func (d Deps) handleListBindings(c *echo.Context) error {
	r := contract.ListAgentWorkloadBindings{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	bindings, err := workloadusecases.ListAgentWorkloadBindings(c.Request().Context(), d.adminBindingDeps(), c.Param("trust_bundle_id"))
	if body, ok := workloadMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	out := make([]bindingResponse, len(bindings))
	for i, b := range bindings {
		out[i] = toBindingResponse(b)
	}
	return r.Status200(c, contract.JSON(map[string]any{"bindings": out}))
}

func (d Deps) handleCreateBinding(c *echo.Context) error {
	r := contract.CreateAgentWorkloadBinding{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req createBindingRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	binding, err := workloadusecases.CreateAgentWorkloadBinding(c.Request().Context(), d.adminBindingDeps(), c.Param("trust_bundle_id"), workloadusecases.CreateAgentWorkloadBindingInput{
		SubjectPattern: req.SubjectPattern, AgentID: req.AgentID,
	}, clock.Now())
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
	return r.Status201(c, contract.JSON(toBindingResponse(binding)))
}

func (d Deps) handleDisableBinding(c *echo.Context) error {
	return d.changeBindingStatus(c, contract.DisableAgentWorkloadBinding{}, func(id string, now time.Time) error {
		_, err := workloadusecases.DisableAgentWorkloadBinding(c.Request().Context(), d.adminBindingDeps(), id, now)
		return err
	})
}

func (d Deps) handleEnableBinding(c *echo.Context) error {
	return d.changeBindingStatus(c, contract.EnableAgentWorkloadBinding{}, func(id string, now time.Time) error {
		_, err := workloadusecases.EnableAgentWorkloadBinding(c.Request().Context(), d.adminBindingDeps(), id, now)
		return err
	})
}

func (d Deps) handleDeleteBinding(c *echo.Context) error {
	return d.changeBindingStatus(c, contract.DeleteAgentWorkloadBinding{}, func(id string, now time.Time) error {
		return workloadusecases.DeleteAgentWorkloadBinding(c.Request().Context(), d.adminBindingDeps(), id, now)
	})
}

func (d Deps) changeBindingStatus(c *echo.Context, r statusChangeResponses, action func(id string, now time.Time) error) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err := action(c.Param("binding_id"), clock.Now())
	if body, ok := workloadMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

// Workload Identity の管理の操作が返す Problem Details を、状態コードの種類ごとに分類する。
// どの状態コードで書くかは、操作が宣言した型のメソッドで選ぶ。判定の関数は本文だけを返す。
var problemInvalidJSONBody = contract.Problem("invalid_request", "The JSON request body is invalid.")

// workloadRequestInvalid は、要求の形の誤りを invalid_request の本文にする。
func workloadRequestInvalid(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, workloadusecases.ErrBindingInvalidInput):
		return contract.Problem("invalid_request", "The binding pattern or preview input is invalid."), true
	case errors.Is(err, workloadusecases.ErrTrustBundleInvalidProfile):
		return contract.Problem("invalid_request", "profile must be oidc or spiffe."), true
	}
	return contract.Body{}, false
}

// workloadMissing は、対象の信頼バンドルか結び付けがなければ、その本文を返す。
func workloadMissing(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, workloadusecases.ErrTrustBundleNotFound):
		return contract.Problem("workload_trust_bundle_not_found", "The workload trust bundle does not exist."), true
	case errors.Is(err, workloadusecases.ErrBindingNotFound):
		return contract.Problem("agent_workload_binding_not_found", "The binding does not exist."), true
	}
	return contract.Body{}, false
}

// workloadConflict は、登録済みの名前、発行者、信頼ドメイン、主体のパターンと重なれば、その本文を返す。
func workloadConflict(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, workloadusecases.ErrTrustBundleNameConflict):
		return contract.Problem("workload_trust_bundle_name_conflict", "The trust bundle name is already in use."), true
	case errors.Is(err, workloadusecases.ErrTrustBundleIssuerConflict):
		return contract.Problem("workload_trust_bundle_issuer_conflict", "The issuer is already registered."), true
	case errors.Is(err, workloadusecases.ErrTrustBundleTrustDomainConflict):
		return contract.Problem("workload_trust_bundle_trust_domain_conflict", "The trust domain is already registered for a spiffe trust bundle."), true
	case errors.Is(err, workloadusecases.ErrBindingSubjectPatternExists):
		return contract.Problem("agent_workload_binding_pattern_conflict", "subject_pattern is already registered for this trust bundle."), true
	}
	return contract.Body{}, false
}

// invalidWorkload は、信頼バンドルか結び付けの内容が意味の検証に失敗していれば、その本文を返す。
func invalidWorkload(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, workloadusecases.ErrTrustBundleInvalidIssuer):
		return contract.Problem("workload_trust_bundle_invalid_issuer", "issuer must be an https URL."), true
	case errors.Is(err, workloadusecases.ErrTrustBundleInvalidTrustDomain):
		return contract.Problem("workload_trust_bundle_invalid_trust_domain", "trust_domain is missing or is not a valid SPIFFE trust domain."), true
	case errors.Is(err, workloadusecases.ErrTrustBundleMissingJWKS):
		return contract.Problem("workload_trust_bundle_jwks_required", "jwks_uri or jwks is required."), true
	case errors.Is(err, workloadusecases.ErrTrustBundleJWKSSourceConflict):
		return contract.Problem("workload_trust_bundle_jwks_source_conflict", "Specify either jwks_uri or jwks, not both."), true
	case errors.Is(err, workloadusecases.ErrTrustBundleNameRequired):
		return contract.Problem("workload_trust_bundle_name_required", "The trust bundle name is required."), true
	case errors.Is(err, workloadusecases.ErrTrustBundleIssuerRequired):
		return contract.Problem("workload_trust_bundle_issuer_required", "The issuer is required."), true
	case errors.Is(err, workloadusecases.ErrTrustBundleAudiencesEmpty):
		return contract.Problem("workload_trust_bundle_audiences_required", "accepted_audiences must not be empty."), true
	case errors.Is(err, workloadusecases.ErrTrustBundleInvalidTTL):
		return contract.Problem("workload_trust_bundle_invalid_ttl", "max_subject_token_ttl_seconds must be positive."), true
	case errors.Is(err, workloadusecases.ErrBindingAgentNotFound):
		return contract.Problem("agent_workload_binding_agent_not_found", "The agent does not exist in this tenant."), true
	case errors.Is(err, workloadusecases.ErrBindingSubjectPatternEmpty):
		return contract.Problem("agent_workload_binding_pattern_required", "subject_pattern is required."), true
	}
	return contract.Body{}, false
}
