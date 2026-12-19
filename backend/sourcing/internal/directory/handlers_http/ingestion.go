package handlers_http

import (
	"errors"
	"strconv"
	"time"

	"github.com/labstack/echo/v5"

	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	directorydomain "github.com/ambi/idmagic/backend/sourcing/internal/directory/domain"
)

type runResponse struct {
	Protection  *protectionResponse `json:"protection,omitempty"`
	ID          string              `json:"id"`
	Mode        string              `json:"mode"`
	Status      string              `json:"status"`
	StartedAt   time.Time           `json:"started_at"`
	CompletedAt *time.Time          `json:"completed_at,omitempty"`
}

type protectionResponse struct {
	disableThresholdsResponse
	CandidateCount      int        `json:"candidate_count"`
	ActiveCount         int        `json:"active_count"`
	GroupCandidateCount int        `json:"group_candidate_count"`
	GroupCount          int        `json:"group_count"`
	HeldAt              time.Time  `json:"held_at"`
	ApprovedAt          *time.Time `json:"approved_at,omitempty"`
	ApprovedBy          string     `json:"approved_by,omitempty"`
	DiscardedAt         *time.Time `json:"discarded_at,omitempty"`
}

type countsResponse struct {
	Batches       int `json:"batches"`
	Items         int `json:"items"`
	Created       int `json:"created"`
	Updated       int `json:"updated"`
	Unchanged     int `json:"unchanged"`
	Deleted       int `json:"deleted"`
	Failed        int `json:"failed"`
	Disabled      int `json:"disabled"`
	DeletedGroups int `json:"deleted_groups"`
}

type runSummaryResponse struct {
	runResponse
	Counts countsResponse `json:"counts"`
}

// runDetailResponse は一つの実行の取得の応答で、要約に失敗した項目の一覧を足す。
type runDetailResponse struct {
	runSummaryResponse
	Failures []failureResponse `json:"failures"`
}

type failureResponse struct {
	Kind       directorydomain.ItemKind `json:"kind"`
	BatchID    string                   `json:"batch_id"`
	ExternalID string                   `json:"external_id"`
	Error      string                   `json:"error"`
}

func runJSON(run directorydomain.IngestionRun) runResponse {
	r := runResponse{ID: run.ID, Mode: string(run.Mode), Status: string(run.Status), StartedAt: run.StartedAt, CompletedAt: run.CompletedAt}
	if p := run.Protection; p != nil {
		r.Protection = &protectionResponse{disableThresholdsResponse: toDisableThresholdsResponse(p.Thresholds), CandidateCount: len(p.Candidates), ActiveCount: p.ActiveCount, GroupCandidateCount: len(p.GroupCandidates), GroupCount: p.GroupCount, HeldAt: p.HeldAt, ApprovedAt: p.ApprovedAt, ApprovedBy: p.ApprovedBy, DiscardedAt: p.DiscardedAt}
	}
	return r
}

func runSummaryJSON(run directorydomain.IngestionRun) runSummaryResponse {
	c := run.Counts
	return runSummaryResponse{runResponse: runJSON(run), Counts: countsResponse{
		Batches: c.Batches, Items: c.Items, Created: c.Created, Updated: c.Updated,
		Unchanged: c.Unchanged, Deleted: c.Deleted, Failed: c.Failed, Disabled: c.Disabled, DeletedGroups: c.DeletedGroups,
	}}
}

// userItemRequest は項目の本文である。enabled を省いた項目は有効として扱う。
type userItemRequest struct {
	directorydomain.UserItem
	Enabled *bool `json:"enabled"`
}

func (h handler) startIngestionRun(c *echo.Context) error {
	r := contract.StartDirectoryIngestionRun{}
	connector, ok, err := h.authenticateConnector(c, r)
	if !ok {
		return err
	}
	if connector.ScimSourceTokenID != "" {
		return r.Status409(c, problemDelegationUnavailable)
	}
	var request struct {
		Mode string `json:"mode"`
	}
	if err := support.DecodeJSON(c.Request(), &request); err != nil {
		return r.Status400(c, invalidRequest("invalid ingestion run request"))
	}
	run, err := h.deps.Ingestion.StartRun(c.Request().Context(), support.RequestTenantID(c), connector.ID, request.Mode)
	if errors.Is(err, directorydomain.ErrInvalidMode) {
		return r.Status400(c, invalidRequest("mode must be full or incremental"))
	}
	if body, ok := runConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(runJSON(run)))
}

func (h handler) sendUserBatch(c *echo.Context) error {
	r := contract.SendDirectoryUserBatch{}
	connector, ok, err := h.authenticateConnector(c, r)
	if !ok {
		return err
	}
	var request struct {
		BatchID string            `json:"batch_id"`
		Items   []userItemRequest `json:"items"`
	}
	if err := support.DecodeJSON(c.Request(), &request); err != nil {
		return r.Status400(c, invalidRequest("invalid user batch"))
	}
	items := make([]directorydomain.UserItem, len(request.Items))
	for n, item := range request.Items {
		items[n] = item.UserItem
		items[n].Enabled = item.Enabled == nil || *item.Enabled
	}
	results, err := h.deps.Ingestion.ApplyUserBatch(c.Request().Context(), support.RequestTenantID(c), connector.ID, c.Param("run_id"), request.BatchID, items)
	if body, ok := invalidBatch(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := runMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := runConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"batch_id": request.BatchID, "results": toItemResultResponses(results)}))
}

func (h handler) sendGroupBatch(c *echo.Context) error {
	r := contract.SendDirectoryGroupBatch{}
	connector, ok, err := h.authenticateConnector(c, r)
	if !ok {
		return err
	}
	var request struct {
		BatchID string                      `json:"batch_id"`
		Items   []directorydomain.GroupItem `json:"items"`
	}
	if err := support.DecodeJSON(c.Request(), &request); err != nil {
		return r.Status400(c, invalidRequest("invalid group batch"))
	}
	results, err := h.deps.Ingestion.ApplyGroupBatch(c.Request().Context(), support.RequestTenantID(c), connector.ID, c.Param("run_id"), request.BatchID, request.Items)
	if body, ok := invalidBatch(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := runMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := runConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"batch_id": request.BatchID, "results": toItemResultResponses(results)}))
}

func (h handler) completeIngestionRun(c *echo.Context) error {
	r := contract.CompleteDirectoryIngestionRun{}
	connector, ok, err := h.authenticateConnector(c, r)
	if !ok {
		return err
	}
	var request struct {
		ItemCount *int `json:"item_count"`
	}
	if err := support.DecodeJSON(c.Request(), &request); err != nil || request.ItemCount == nil || *request.ItemCount < 0 {
		return r.Status400(c, invalidRequest("item_count must be a non-negative integer"))
	}
	run, err := h.deps.Ingestion.CompleteRun(c.Request().Context(), support.RequestTenantID(c), connector.ID, c.Param("run_id"), *request.ItemCount)
	if body, ok := runMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := runConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(runJSON(run)))
}

func (h handler) listIngestionRuns(c *echo.Context) error {
	r := contract.ListDirectoryIngestionRuns{}
	connectorID, ok, err := h.administeredConnector(c, r)
	if !ok {
		return err
	}
	runs, err := h.deps.Ingestion.ListRuns(c.Request().Context(), support.RequestTenantID(c), connectorID)
	if err != nil {
		return err
	}
	result := make([]runSummaryResponse, len(runs))
	for n, run := range runs {
		result[n] = runSummaryJSON(run)
	}
	return r.Status200(c, contract.JSON(map[string]any{"runs": result}))
}

func (h handler) getIngestionRun(c *echo.Context) error {
	r := contract.GetDirectoryIngestionRun{}
	connectorID, ok, err := h.administeredConnector(c, r)
	if !ok {
		return err
	}
	run, failures, err := h.deps.Ingestion.GetRun(c.Request().Context(), support.RequestTenantID(c), connectorID, c.Param("run_id"))
	if body, ok := runMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	listed := make([]failureResponse, len(failures))
	for n, failure := range failures {
		listed[n] = failureResponse{Kind: failure.Kind, BatchID: failure.BatchID, ExternalID: failure.ExternalID, Error: failure.Error}
	}
	return r.Status200(c, contract.JSON(runDetailResponse{runSummaryJSON(run), listed}))
}

// administeredConnector は管理者を認可し、要求したテナントの Connector の ID を返す。
func (h handler) administeredConnector(c *echo.Context, r notFoundResponse) (string, bool, error) {
	if err := h.requireAdministrator(c); err != nil {
		return "", false, err
	}
	connector, err := h.deps.Service.Get(c.Request().Context(), support.RequestTenantID(c), c.Param("connector_id"))
	if body, ok := connectorMissing(err); ok {
		return "", false, r.Status404(c, body)
	}
	if err != nil {
		return "", false, err
	}
	return connector.ID, true, nil
}

func (h handler) updateThresholds(c *echo.Context) error {
	if err := h.requireAdministratorChange(c); err != nil {
		return err
	}
	r := contract.UpdateDirectoryConnectorThresholds{}
	var request struct {
		Count   *int `json:"accidental_deletion_count_threshold"`
		Percent *int `json:"accidental_deletion_percent_threshold"`
	}
	if err := support.DecodeJSON(c.Request(), &request); err != nil || request.Count == nil || request.Percent == nil {
		return r.Status400(c, invalidRequest("both deletion thresholds are required"))
	}
	connector, err := h.deps.Service.UpdateThresholds(c.Request().Context(), support.RequestTenantID(c), c.Param("connector_id"), directorydomain.DisableThresholds{Count: *request.Count, Percent: *request.Percent})
	if errors.Is(err, directorydomain.ErrInvalidThresholds) {
		return r.Status400(c, invalidRequest(err.Error()))
	}
	if body, ok := connectorMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(connectorJSON(connector)))
}

func (h handler) approveRun(c *echo.Context) error {
	return h.decideRun(c, true, contract.ApproveDirectoryIngestionRun{})
}

func (h handler) discardRun(c *echo.Context) error {
	return h.decideRun(c, false, contract.DiscardDirectoryIngestionRun{})
}

// runDecisionResponses は、保留した取り込みの実行を承認する操作と破棄する操作の型が満たす。
type runDecisionResponses interface {
	notFoundResponse
	Status200(c *echo.Context, body contract.Body) error
	Status409(c *echo.Context, body contract.Body) error
}

func (h handler) decideRun(c *echo.Context, approve bool, r runDecisionResponses) error {
	if err := h.deps.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := h.deps.RequireAdministrator(c)
	if err != nil {
		return h.deps.WriteAdminAccessError(c, err)
	}
	tenantID := support.RequestTenantID(c)
	connector, err := h.deps.Service.Get(c.Request().Context(), tenantID, c.Param("connector_id"))
	if body, ok := connectorMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	var run directorydomain.IngestionRun
	if approve {
		run, err = h.deps.Ingestion.ApproveRun(c.Request().Context(), tenantID, connector.ID, c.Param("run_id"), actor.ID)
	} else {
		run, err = h.deps.Ingestion.DiscardRun(c.Request().Context(), tenantID, connector.ID, c.Param("run_id"), actor.ID)
	}
	if body, ok := runMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := runConflict(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(runJSON(run)))
}

func (h handler) listCandidates(c *echo.Context) error {
	r := contract.ListDirectoryIngestionCandidates{}
	connectorID, ok, err := h.administeredConnector(c, r)
	if !ok {
		return err
	}
	offset, limit := 0, 100
	if value := c.QueryParam("offset"); value != "" {
		offset, err = strconv.Atoi(value)
		if err != nil || offset < 0 {
			return r.Status400(c, invalidRequest("invalid offset"))
		}
	}
	if value := c.QueryParam("limit"); value != "" {
		limit, err = strconv.Atoi(value)
		if err != nil || limit < 1 || limit > 100 {
			return r.Status400(c, invalidRequest("invalid limit"))
		}
	}
	run, _, err := h.deps.Ingestion.GetRun(c.Request().Context(), support.RequestTenantID(c), connectorID, c.Param("run_id"))
	if body, ok := runMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	type candidate struct {
		Kind       directorydomain.ItemKind `json:"kind"`
		UserID     string                   `json:"user_id,omitempty"`
		GroupID    string                   `json:"group_id,omitempty"`
		ExternalID string                   `json:"external_id"`
	}
	// User の候補、Group の候補の順に並べ、一つの列としてページに切る。
	all := []candidate{}
	if run.Protection != nil {
		for _, v := range run.Protection.Candidates {
			all = append(all, candidate{Kind: directorydomain.KindUser, UserID: v.UserID, ExternalID: v.ExternalID})
		}
		for _, v := range run.Protection.GroupCandidates {
			all = append(all, candidate{Kind: directorydomain.KindGroup, GroupID: v.GroupID, ExternalID: v.ExternalID})
		}
	}
	total := len(all)
	start := min(offset, total)
	listed := all[start : start+min(limit, total-start)]
	return r.Status200(c, contract.JSON(struct {
		Candidates []candidate `json:"candidates"`
		Total      int         `json:"total"`
	}{listed, total}))
}
