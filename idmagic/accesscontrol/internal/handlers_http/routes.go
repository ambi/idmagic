// Package handlers_http は AccessControl モジュールの管理 API を所有する。
// MCP 接続先の利用割当を管理する経路をテナント解決済みグループに登録する。
package handlers_http

import (
	"encoding/json"
	"errors"
	"time"

	accessdomain "github.com/ambi/idmagic/idmagic/accesscontrol/internal/domain"
	accessinternalports "github.com/ambi/idmagic/idmagic/accesscontrol/internal/ports"
	accesscontrolusecases "github.com/ambi/idmagic/idmagic/accesscontrol/internal/usecases"
	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"

	"github.com/labstack/echo/v5"
)

// Deps は AccessControl の HTTP ハンドラーが必要とする依存。
type Deps struct {
	support.Deps
	*support.Authenticator
	TupleRepo  accessinternalports.RelationTupleRepository
	Principals accessinternalports.PrincipalStatusResolver
	Groups     accessinternalports.PrincipalGroupResolver
	// Authorizer は認可の問い合わせの境界で、合成規則はこの先の評価器にある。
	Authorizer accessports.Authorizer
	MaxDepth   int
}

func (d Deps) usecaseDeps() accesscontrolusecases.Deps {
	return accesscontrolusecases.Deps{
		Tuples: d.TupleRepo, Principals: d.Principals, Groups: d.Groups,
		Authorizer: d.Authorizer, Emit: d.Emit,
		MaxDepth: d.MaxDepth,
	}
}

// RegisterRoutes はテナント解決済みグループに AccessControl の管理 API を登録する。
func RegisterRoutes(g *echo.Group, d Deps) {
	g.GET("/api/admin/v1/policy/roles", d.handleListAdminRolePolicies)
	g.GET("/api/admin/v1/mcp-assignments", d.handleListMcpAssignments)
	g.POST("/api/admin/v1/mcp-assignments", d.handleWriteMcpAssignments)
	g.POST("/api/admin/v1/mcp-assignments/check", d.handleCheckMcpAssignment)
}

// ---- ワイヤ表現 ----

type relationTupleWire struct {
	ResourceType    string   `json:"resource_type"`
	ResourceID      string   `json:"resource_id"`
	Relation        string   `json:"relation"`
	SubjectType     string   `json:"subject_type"`
	SubjectID       string   `json:"subject_id"`
	SubjectRelation string   `json:"subject_relation,omitempty"`
	Scopes          []string `json:"scopes,omitzero"`
}

type actorWire struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

func toTuple(wire relationTupleWire) accessdomain.RelationTuple {
	return accessdomain.RelationTuple{
		Resource: accessdomain.ObjectRef{Type: wire.ResourceType, ID: wire.ResourceID},
		Relation: wire.Relation,
		Subject: accessdomain.SubjectRef{
			Type: wire.SubjectType, ID: wire.SubjectID, Relation: wire.SubjectRelation,
		},
		Scopes: wire.Scopes,
	}
}

func toTupleWire(t accessdomain.RelationTuple) relationTupleWire {
	return relationTupleWire{
		ResourceType: t.Resource.Type, ResourceID: t.Resource.ID, Relation: t.Relation,
		SubjectType: t.Subject.Type, SubjectID: t.Subject.ID, SubjectRelation: t.Subject.Relation, Scopes: t.Scopes,
	}
}

// ---- 接続先の利用割当 ----

// ページの既定値と上限 (REQ-SYSTEM-024)。
const (
	listRelationTuplesDefaultLimit = 50
	listRelationTuplesMaxLimit     = 200
)

// relationTuplesQueryHash はカーソルを発行した絞り込みの指紋。cursor / limit は
// ページ操作であり同一性ではないので外す。
func relationTuplesQueryHash(c *echo.Context) string {
	q := c.Request().URL.Query()
	q.Del("cursor")
	q.Del("limit")
	return "mcp:list-assignments|" + q.Encode()
}

// encodeTupleBoundary はキーセットの基準点を不透明な 1 つの文字列にする。6 項目の
// タプルは並びの 1 列では書けないので、項目の列を JSON で固めて渡す。
func encodeTupleBoundary(t accessdomain.RelationTuple) string {
	raw, err := json.Marshal([]string{
		t.Resource.Type, t.Resource.ID, t.Relation,
		t.Subject.Type, t.Subject.ID, t.Subject.Relation,
	})
	if err != nil {
		return ""
	}
	return string(raw)
}

func decodeTupleBoundary(raw string) (*accessdomain.RelationTuple, error) {
	var fields []string
	if err := json.Unmarshal([]byte(raw), &fields); err != nil || len(fields) != 6 {
		return nil, errors.New("malformed tuple boundary")
	}
	return &accessdomain.RelationTuple{
		Resource: accessdomain.ObjectRef{Type: fields[0], ID: fields[1]},
		Relation: fields[2],
		Subject:  accessdomain.SubjectRef{Type: fields[3], ID: fields[4], Relation: fields[5]},
	}, nil
}

func (d Deps) handleListMcpAssignments(c *echo.Context) error {
	r := contract.ListMcpAssignments{}
	if err := d.requireAssignmentAdmin(c); err != nil {
		return err
	}
	tenantID := support.RequestTenantID(c)
	queryHash := relationTuplesQueryHash(c)
	page, err := support.ParsePageRequest(c, d.PaginationCodec, tenantID, queryHash,
		listRelationTuplesDefaultLimit, listRelationTuplesMaxLimit)
	if err != nil {
		return r.Status400(c, contract.Problem("invalid_request",
			"The cursor or limit is invalid, expired, or does not match this tenant and filter. Start again from the first page."))
	}
	query := c.Request().URL.Query()
	if kind := query.Get("resource_type"); kind != "" && kind != spec.ResourceTypeMcpOperation {
		return r.Status400(c, contract.Problem("invalid_request", "The resource type must be idmagic_mcp_operation."))
	}
	if relation := query.Get("relation"); relation != "" && relation != spec.RelationMcpUse {
		return r.Status400(c, contract.Problem("invalid_request", "The relation must be use."))
	}
	tuplePage := accessinternalports.RelationTuplePage{
		Backward: page.Direction == support.PageBackward,
		Limit:    page.Limit + 1,
	}
	if page.AfterPrimary != "" {
		boundary, err := decodeTupleBoundary(page.AfterPrimary)
		if err != nil {
			return r.Status400(c, contract.Problem("invalid_request",
				"The cursor is invalid, expired, or does not match this tenant and filter. Start again from the first page."))
		}
		tuplePage.Boundary = boundary
	}
	listed, err := accesscontrolusecases.ListRelationTuples(c.Request().Context(), d.usecaseDeps(), tenantID,
		accessinternalports.RelationTupleFilter{
			ResourceType: spec.ResourceTypeMcpOperation,
			ResourceID:   query.Get("resource_id"),
			Relation:     query.Get("relation"),
			SubjectType:  query.Get("subject_type"),
			SubjectID:    query.Get("subject_id"),
		}, tuplePage)
	if err != nil {
		return err
	}
	tuples, hasPrevious, hasNext := support.TrimPage(listed.Tuples, page)
	var firstBoundary, lastBoundary string
	if len(tuples) > 0 {
		firstBoundary = encodeTupleBoundary(tuples[0])
		lastBoundary = encodeTupleBoundary(tuples[len(tuples)-1])
	}
	// タプルのキーセットは 6 項目の組で、単一の id 列を持たない。v3 カーソルは
	// primary と id の両方が必須なので、同じ基準点を両方へ入れる。
	if err := support.SetPageLinks(c, d.PaginationCodec, d.Issuer, tenantID, queryHash,
		firstBoundary, firstBoundary, lastBoundary, lastBoundary,
		hasPrevious, hasNext, page.CurrentPage); err != nil {
		return err
	}
	wires := make([]relationTupleWire, 0, len(tuples))
	for _, t := range tuples {
		wires = append(wires, toTupleWire(t))
	}
	return r.Status200(c, contract.JSON(map[string]any{
		"tuples": wires, "consistency": listed.Consistency,
	}))
}

type writeRelationTuplesRequest struct {
	Writes  []relationTupleWire `json:"writes"`
	Deletes []relationTupleWire `json:"deletes"`
}

func (d Deps) handleWriteMcpAssignments(c *echo.Context) error {
	r := contract.WriteMcpAssignments{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if err := d.requireAssignmentAdmin(c); err != nil {
		return err
	}
	var req writeRelationTuplesRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	for _, assignments := range [][]relationTupleWire{req.Writes, req.Deletes} {
		for _, assignment := range assignments {
			if !isMcpAssignment(assignment.ResourceType, assignment.Relation) {
				return r.Status422(c, contract.Problem("relation_tuple_invalid", "The operation must name an MCP assignment."))
			}
		}
	}
	write := accessinternalports.TupleWrite{}
	for _, t := range req.Writes {
		write.Writes = append(write.Writes, toTuple(t))
	}
	for _, t := range req.Deletes {
		write.Deletes = append(write.Deletes, toTuple(t))
	}
	outcome, err := accesscontrolusecases.WriteRelationTuples(c.Request().Context(), d.usecaseDeps(),
		support.RequestTenantID(c), write, time.Now().UTC())
	if errors.Is(err, accessdomain.ErrTupleInvalid) {
		return r.Status422(c, contract.Problem("relation_tuple_invalid", err.Error()))
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{
		"written_count": outcome.WrittenCount,
		"deleted_count": outcome.DeletedCount,
		"consistency":   outcome.Consistency,
	}))
}

func isMcpAssignment(resourceType, relation string) bool {
	return resourceType == spec.ResourceTypeMcpOperation && relation == spec.RelationMcpUse
}

// ---- 割当の確認 ----

type checkAccessRequest struct {
	ResourceType string      `json:"resource_type"`
	ResourceID   string      `json:"resource_id"`
	Relation     string      `json:"relation"`
	SubjectType  string      `json:"subject_type"`
	SubjectID    string      `json:"subject_id"`
	Scope        string      `json:"scope"`
	ActorChain   []actorWire `json:"actor_chain"`
}

func (d Deps) handleCheckMcpAssignment(c *echo.Context) error {
	r := contract.CheckMcpAssignment{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if err := d.requireAssignmentAdmin(c); err != nil {
		return err
	}
	var req checkAccessRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	if !isMcpAssignment(req.ResourceType, req.Relation) || req.ResourceID == "" || req.SubjectID == "" {
		return r.Status400(c, contract.Problem("invalid_request", "The target, relation and subject are required."))
	}
	if req.SubjectType != "agent" && req.SubjectType != "user" && req.SubjectType != accessdomain.WAGPolicySubjectType {
		return r.Status400(c, contract.Problem("invalid_request", "The subject type is not supported for this check."))
	}
	actors := make([]accessports.PrincipalRef, 0, len(req.ActorChain))
	for _, actor := range req.ActorChain {
		if actor.Type != "agent" || actor.ID == "" {
			return r.Status400(c, contract.Problem("invalid_request", "Every actor must identify an agent."))
		}
		actors = append(actors, accessports.PrincipalRef{Type: actor.Type, ID: actor.ID})
	}
	checker := accesscontrolusecases.RelationChecker{Deps: d.usecaseDeps()}
	result, err := checker.CheckRelation(c.Request().Context(), accessports.RelationCheck{
		TenantID: support.RequestTenantID(c), ResourceType: spec.ResourceTypeMcpOperation,
		ResourceID: req.ResourceID, Relation: req.Relation, Scope: req.Scope, Actors: actors,
		Subject: accessports.PrincipalRef{Type: req.SubjectType, ID: req.SubjectID},
	})
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"result": map[string]any{
		"permitted": result.Permitted, "reasons": nonNil(result.Reasons),
	}}))
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// requireAssignmentAdmin は接続先の割当の一覧、変更、確認を管理者に限る。
func (d Deps) requireAssignmentAdmin(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return nil
}

var problemInvalidJSONBody = contract.Problem("invalid_request", "The JSON request body is invalid.")
