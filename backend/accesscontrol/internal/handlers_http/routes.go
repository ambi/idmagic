// Package handlers_http は AccessControl モジュールの管理 API を所有する。
// 認可モデルと関係タプルの管理、および診断用の判定エンドポイントを、テナント解決済み
// グループに登録する。
package handlers_http

import (
	"encoding/json"
	"errors"
	"strconv"
	"time"

	accessdomain "github.com/ambi/idmagic/backend/accesscontrol/internal/domain"
	accessinternalports "github.com/ambi/idmagic/backend/accesscontrol/internal/ports"
	accesscontrolusecases "github.com/ambi/idmagic/backend/accesscontrol/internal/usecases"
	accessports "github.com/ambi/idmagic/backend/accesscontrol/ports"
	contract "github.com/ambi/idmagic/backend/shared/http/contract_http"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

// Deps は AccessControl の HTTP ハンドラーが必要とする依存。
type Deps struct {
	support.Deps
	*support.Authenticator
	TupleRepo  accessinternalports.RelationTupleRepository
	ModelRepo  accessinternalports.AuthorizationModelRepository
	Principals accessinternalports.PrincipalStatusResolver
	Groups     accessinternalports.PrincipalGroupResolver
	// Authorizer は認可の問い合わせの境界で、合成規則はこの先の評価器にある。
	Authorizer accessports.Authorizer
	// MaxDepth と MaxEnumeratedResources はゼロなら usecases / domain の既定を使う。
	MaxDepth               int
	MaxEnumeratedResources int
}

func (d Deps) usecaseDeps() accesscontrolusecases.Deps {
	return accesscontrolusecases.Deps{
		Tuples: d.TupleRepo, Models: d.ModelRepo, Principals: d.Principals, Groups: d.Groups,
		Authorizer: d.Authorizer, Emit: d.Emit,
		MaxDepth: d.MaxDepth, MaxEnumeratedResources: d.MaxEnumeratedResources,
	}
}

// RegisterRoutes はテナント解決済みグループに AccessControl の管理 API を登録する。
func RegisterRoutes(g *echo.Group, d Deps) {
	g.GET("/api/admin/v1/policy/roles", d.handleListAdminRolePolicies)
	g.GET("/api/admin/v1/authorization/model", d.handleGetAuthorizationModel)
	g.POST("/api/admin/v1/authorization/model", d.handlePutAuthorizationModel)
	g.GET("/api/admin/v1/authorization/relation-tuples", d.handleListRelationTuples)
	g.POST("/api/admin/v1/authorization/relation-tuples", d.handleWriteRelationTuples)
	g.POST("/api/admin/v1/authorization/check", d.handleCheckAccess)
	g.POST("/api/admin/v1/authorization/list-accessible-resources", d.handleListAccessibleResources)
}

// ---- ワイヤ表現 ----

type relationRewriteWire struct {
	Kind               string   `json:"kind"`
	ComputedRelation   string   `json:"computed_relation,omitempty"`
	TuplesetRelation   string   `json:"tupleset_relation,omitempty"`
	DirectSubjectTypes []string `json:"direct_subject_types,omitempty"`
}

type relationDefinitionWire struct {
	Name     string                `json:"name"`
	Rewrites []relationRewriteWire `json:"rewrites"`
}

type resourceTypeWire struct {
	Name      string                   `json:"name"`
	Relations []relationDefinitionWire `json:"relations"`
}

type authorizationModelWire struct {
	ID            string             `json:"id"`
	TenantID      string             `json:"tenant_id"`
	Version       int                `json:"version"`
	ResourceTypes []resourceTypeWire `json:"resource_types"`
	CreatedAt     time.Time          `json:"created_at"`
}

type relationTupleWire struct {
	ResourceType    string `json:"resource_type"`
	ResourceID      string `json:"resource_id"`
	Relation        string `json:"relation"`
	SubjectType     string `json:"subject_type"`
	SubjectID       string `json:"subject_id"`
	SubjectRelation string `json:"subject_relation,omitempty"`
}

type objectReferenceWire struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

type actorWire struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

func toResourceTypes(wire []resourceTypeWire) []accessdomain.ResourceTypeDefinition {
	out := make([]accessdomain.ResourceTypeDefinition, 0, len(wire))
	for _, t := range wire {
		relations := make([]accessdomain.RelationDefinition, 0, len(t.Relations))
		for _, r := range t.Relations {
			rewrites := make([]accessdomain.RelationRewrite, 0, len(r.Rewrites))
			for _, rw := range r.Rewrites {
				rewrites = append(rewrites, accessdomain.RelationRewrite{
					Kind:               accessdomain.RelationRewriteKind(rw.Kind),
					ComputedRelation:   rw.ComputedRelation,
					TuplesetRelation:   rw.TuplesetRelation,
					DirectSubjectTypes: rw.DirectSubjectTypes,
				})
			}
			relations = append(relations, accessdomain.RelationDefinition{Name: r.Name, Rewrites: rewrites})
		}
		out = append(out, accessdomain.ResourceTypeDefinition{Name: t.Name, Relations: relations})
	}
	return out
}

func toModelWire(model *accessdomain.AuthorizationModel) authorizationModelWire {
	types := make([]resourceTypeWire, 0, len(model.ResourceTypes))
	for _, t := range model.ResourceTypes {
		relations := make([]relationDefinitionWire, 0, len(t.Relations))
		for _, r := range t.Relations {
			rewrites := make([]relationRewriteWire, 0, len(r.Rewrites))
			for _, rw := range r.Rewrites {
				rewrites = append(rewrites, relationRewriteWire{
					Kind:             string(rw.Kind),
					ComputedRelation: rw.ComputedRelation,
					TuplesetRelation: rw.TuplesetRelation,
					// nil と空配列を分けず、常に宣言された形の一覧として返す。
					DirectSubjectTypes: rw.DirectSubjectTypes,
				})
			}
			relations = append(relations, relationDefinitionWire{Name: r.Name, Rewrites: rewrites})
		}
		types = append(types, resourceTypeWire{Name: t.Name, Relations: relations})
	}
	return authorizationModelWire{
		ID: model.ID, TenantID: model.TenantID, Version: model.Version,
		ResourceTypes: types, CreatedAt: model.CreatedAt,
	}
}

func toTuple(wire relationTupleWire) accessdomain.RelationTuple {
	return accessdomain.RelationTuple{
		Resource: accessdomain.ObjectRef{Type: wire.ResourceType, ID: wire.ResourceID},
		Relation: wire.Relation,
		Subject: accessdomain.SubjectRef{
			Type: wire.SubjectType, ID: wire.SubjectID, Relation: wire.SubjectRelation,
		},
	}
}

func toTupleWire(t accessdomain.RelationTuple) relationTupleWire {
	return relationTupleWire{
		ResourceType: t.Resource.Type, ResourceID: t.Resource.ID, Relation: t.Relation,
		SubjectType: t.Subject.Type, SubjectID: t.Subject.ID, SubjectRelation: t.Subject.Relation,
	}
}

func toActors(wire []actorWire) []accesscontrolusecases.Actor {
	out := make([]accesscontrolusecases.Actor, 0, len(wire))
	for _, a := range wire {
		out = append(out, accesscontrolusecases.Actor{Type: a.Type, ID: a.ID})
	}
	return out
}

// ---- 認可モデル ----

func (d Deps) handleGetAuthorizationModel(c *echo.Context) error {
	r := contract.GetAuthorizationModel{}
	if err := d.requireAuthorizationAdmin(c); err != nil {
		return err
	}
	version, err := strconv.Atoi(c.Request().URL.Query().Get("version"))
	if err != nil {
		version = 0
	}
	published, err := accesscontrolusecases.GetAuthorizationModel(c.Request().Context(), d.usecaseDeps(), support.RequestTenantID(c), version)
	if body, ok := modelMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{
		"authorization_model": toModelWire(published.Model),
		"consistency":         published.Consistency,
	}))
}

type putAuthorizationModelRequest struct {
	// ExpectedVersion は必須なので、欠落と 0 を区別できるようにポインタで受ける。
	ExpectedVersion *int32             `json:"expected_version"`
	ResourceTypes   []resourceTypeWire `json:"resource_types"`
}

func (d Deps) handlePutAuthorizationModel(c *echo.Context) error {
	r := contract.PutAuthorizationModel{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if err := d.requireAuthorizationAdmin(c); err != nil {
		return err
	}
	var req putAuthorizationModelRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	if req.ExpectedVersion == nil || *req.ExpectedVersion < 0 {
		return r.Status400(c, contract.Problem("invalid_request",
			"expected_version must be the latest version the model was based on, or 0 when none exists."))
	}
	published, err := accesscontrolusecases.PutAuthorizationModel(c.Request().Context(), d.usecaseDeps(),
		support.RequestTenantID(c), int(*req.ExpectedVersion), toResourceTypes(req.ResourceTypes), time.Now().UTC())
	if body, ok := modelConflict(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := invalidAuthorization(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(map[string]any{
		"authorization_model": toModelWire(published.Model),
		"consistency":         published.Consistency,
	}))
}

// ---- 関係タプル ----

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
	return "authorization:list-relation-tuples|" + q.Encode()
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

func (d Deps) handleListRelationTuples(c *echo.Context) error {
	r := contract.ListRelationTuples{}
	if err := d.requireAuthorizationAdmin(c); err != nil {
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
			ResourceType: query.Get("resource_type"),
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
	Writes        []relationTupleWire   `json:"writes"`
	Deletes       []relationTupleWire   `json:"deletes"`
	DeleteObjects []objectReferenceWire `json:"delete_objects"`
}

func (d Deps) handleWriteRelationTuples(c *echo.Context) error {
	r := contract.WriteRelationTuples{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if err := d.requireAuthorizationAdmin(c); err != nil {
		return err
	}
	var req writeRelationTuplesRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	write := accessinternalports.TupleWrite{}
	for _, t := range req.Writes {
		write.Writes = append(write.Writes, toTuple(t))
	}
	for _, t := range req.Deletes {
		write.Deletes = append(write.Deletes, toTuple(t))
	}
	for _, o := range req.DeleteObjects {
		write.DeleteObjects = append(write.DeleteObjects, accessdomain.ObjectRef{Type: o.Type, ID: o.ID})
	}
	outcome, err := accesscontrolusecases.WriteRelationTuples(c.Request().Context(), d.usecaseDeps(),
		support.RequestTenantID(c), write, time.Now().UTC())
	if body, ok := modelMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidAuthorization(err); ok {
		return r.Status422(c, body)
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

// ---- 判定 ----

type checkAccessRequest struct {
	ResourceType       string      `json:"resource_type"`
	ResourceID         string      `json:"resource_id"`
	Relation           string      `json:"relation"`
	SubjectType        string      `json:"subject_type"`
	SubjectID          string      `json:"subject_id"`
	ActorChain         []actorWire `json:"actor_chain"`
	MinimumConsistency string      `json:"minimum_consistency"`
	GrantedScopes      []string    `json:"granted_scopes"`
	RequiredScopes     []string    `json:"required_scopes"`
}

func (d Deps) handleCheckAccess(c *echo.Context) error {
	r := contract.CheckAccess{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if err := d.requireAuthorizationAdmin(c); err != nil {
		return err
	}
	var req checkAccessRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	result, err := accesscontrolusecases.CheckAccess(c.Request().Context(), d.usecaseDeps(), accesscontrolusecases.CheckAccessInput{
		TenantID:           support.RequestTenantID(c),
		Resource:           accessdomain.ObjectRef{Type: req.ResourceType, ID: req.ResourceID},
		Relation:           req.Relation,
		Subject:            accessdomain.SubjectRef{Type: req.SubjectType, ID: req.SubjectID},
		ActorChain:         toActors(req.ActorChain),
		MinimumConsistency: req.MinimumConsistency,
		GrantedScopes:      req.GrantedScopes,
		RequiredScopes:     req.RequiredScopes,
	}, time.Now().UTC())
	if body, ok := modelMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidAuthorization(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"result": map[string]any{
		"permitted":     result.Permitted,
		"model_version": result.ModelVersion,
		"consistency":   result.Consistency,
		"relation_path": nonNil(result.RelationPath),
		"reasons":       nonNil(result.Reasons),
	}}))
}

type listAccessibleResourcesRequest struct {
	ResourceType       string      `json:"resource_type"`
	Relation           string      `json:"relation"`
	SubjectType        string      `json:"subject_type"`
	SubjectID          string      `json:"subject_id"`
	ActorChain         []actorWire `json:"actor_chain"`
	MinimumConsistency string      `json:"minimum_consistency"`
	GrantedScopes      []string    `json:"granted_scopes"`
	RequiredScopes     []string    `json:"required_scopes"`
}

func (d Deps) handleListAccessibleResources(c *echo.Context) error {
	r := contract.ListAccessibleResources{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	if err := d.requireAuthorizationAdmin(c); err != nil {
		return err
	}
	var req listAccessibleResourcesRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, problemInvalidJSONBody)
	}
	listed, err := accesscontrolusecases.ListAccessibleResources(c.Request().Context(), d.usecaseDeps(), accesscontrolusecases.ListAccessibleResourcesInput{
		TenantID: support.RequestTenantID(c), ResourceType: req.ResourceType, Relation: req.Relation,
		Subject:            accessdomain.SubjectRef{Type: req.SubjectType, ID: req.SubjectID},
		ActorChain:         toActors(req.ActorChain),
		MinimumConsistency: req.MinimumConsistency,
		GrantedScopes:      req.GrantedScopes,
		RequiredScopes:     req.RequiredScopes,
	}, time.Now().UTC())
	if body, ok := modelMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := invalidAuthorization(err); ok {
		return r.Status422(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(map[string]any{"result": map[string]any{
		"resource_ids":  nonNil(listed.ResourceIDs),
		"truncated":     listed.Truncated,
		"model_version": listed.ModelVersion,
		"consistency":   listed.Consistency,
	}}))
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

// requireAuthorizationAdmin は AdminAuthorizationModelManage を要する操作の入口。
// 関係の有無そのものが情報になるため、判定エンドポイントも同じ権限で守る。
func (d Deps) requireAuthorizationAdmin(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return nil
}

var problemInvalidJSONBody = contract.Problem("invalid_request", "The JSON request body is invalid.")

// modelMissing は、テナントが認可モデルを公開していなければ、その本文を返す。
func modelMissing(err error) (contract.Body, bool) {
	if errors.Is(err, accessdomain.ErrModelNotFound) {
		return contract.Problem("authorization_model_not_found", "No authorization model has been published for this tenant."), true
	}
	return contract.Body{}, false
}

// modelConflict は、ほかのバージョンが先に公開されていれば、その本文を返す。
func modelConflict(err error) (contract.Body, bool) {
	if errors.Is(err, accessdomain.ErrModelVersionConflict) {
		return contract.Problem("authorization_model_version_conflict",
			"Another authorization model version was published first. Reload the latest version and review again."), true
	}
	return contract.Body{}, false
}

// invalidAuthorization は、モデルかタプルが意味の検証に失敗したか、整合性トークンに
// ストアが追いついていなければ、その本文を返す。
func invalidAuthorization(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, accessdomain.ErrModelInvalid):
		return contract.Problem("authorization_model_invalid", err.Error()), true
	case errors.Is(err, accessdomain.ErrTupleInvalid):
		return contract.Problem("relation_tuple_invalid", err.Error()), true
	case errors.Is(err, accessdomain.ErrConsistencyNotSatisfied):
		return contract.Problem("consistency_not_satisfied", "The store has not caught up with the supplied consistency token."), true
	}
	return contract.Body{}, false
}
