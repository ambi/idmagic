import { describe, expect, it } from 'bun:test'
import {
  collectGoHandlers,
  collectGoStructs,
  collectGroupPrefixes,
  collectRoutes,
  diffContract,
  type OpenAPIDocument,
  routeHandler,
  shapeIndex,
} from './contract-drift.ts'

/**
 * The chain these tests exercise is the one wi-382 walked by hand: operationId
 * to route to handler to the struct the handler decodes into. Each step is
 * tested for the shape it actually has to survive in this repository, and the
 * unresolved cases are asserted as loudly as the findings — a checker that
 * silently drops what it cannot follow is worse than none.
 */

const route = (source: string) => collectRoutes([{ path: 'routes.go', source }])

describe('collectRoutes', () => {
  it('normalizes echo :param to the OpenAPI {param} form', () => {
    const routes = route(`
func Register(g *echo.Group, d Deps) {
	g.POST("/api/admin/v1/applications/:id/provisioning", d.handleRegisterConnection)
}`)
    expect(routes.get('POST /api/admin/v1/applications/{id}/provisioning')).toBe(
      'handleRegisterConnection',
    )
  })

  it('reads a handler registered without a receiver', () => {
    const routes = route(`g.GET("/healthz", handleHealth)`)
    expect(routes.get('GET /healthz')).toBe('handleHealth')
  })

  it('follows a route registered through a delegating closure', () => {
    // The Authentication package registers most of its account routes this way,
    // and reading only the direct form left 109 operations unresolved.
    const routes = route(
      `g.GET("/api/account/v1/consents", func(c *echo.Context) error { return handleListAccountConsents(d, c) })`,
    )
    expect(routes.get('GET /api/account/v1/consents')).toBe('handleListAccountConsents')
  })

  it('keeps the registered parameter name so a caller can compare it', () => {
    const routes = route(`g.GET("/api/admin/v1/tenants/:target_tenant_id", d.handleGetTenant)`)
    expect(routes.get('GET /api/admin/v1/tenants/{target_tenant_id}')).toBe('handleGetTenant')
  })

  it('keeps every HTTP method apart', () => {
    const routes = route(`
	g.GET("/a", d.get)
	g.DELETE("/a", d.remove)`)
    expect(routes.get('GET /a')).toBe('get')
    expect(routes.get('DELETE /a')).toBe('remove')
  })
})

describe('collectGoHandlers', () => {
  it('cuts the body at the matching brace, not the first one', () => {
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	if x {
		return nil
	}
	var req createRequest
	return support.DecodeJSON(c.Request(), &req)
}

func (d Deps) handleB(c *echo.Context) error {
	var other otherRequest
	_ = other
	return nil
}`,
      },
    ])
    expect(handlers.get('handleA')?.body).toContain('createRequest')
    // handleB's local must not leak into handleA's body.
    expect(handlers.get('handleA')?.body).not.toContain('otherRequest')
    expect(handlers.get('handleB')?.body).toContain('otherRequest')
  })

  it('reads a handler that takes its dependencies as a parameter', () => {
    // `func handleX(d Deps, c *echo.Context) error` is the form the delegating
    // closures above call.
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func handleListAccountConsents(d Deps, c *echo.Context) error {
	var req listRequest
	_ = support.DecodeJSON(c.Request(), &req)
	return nil
}`,
      },
    ])
    expect(handlers.get('handleListAccountConsents')?.requestType).toBe('listRequest')
  })

  it('resolves the decoded request type through the local declaration', () => {
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	var req registerConnectionRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return err
	}
	return nil
}`,
      },
    ])
    expect(handlers.get('handleA')?.requestType).toBe('registerConnectionRequest')
  })

  it('resolves c.Bind as well as DecodeJSON', () => {
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	var input updateRequest
	if err := c.Bind(&input); err != nil {
		return err
	}
	return nil
}`,
      },
    ])
    expect(handlers.get('handleA')?.requestType).toBe('updateRequest')
  })

  it('reports no request type when the handler decodes nothing', () => {
    const handlers = collectGoHandlers([
      { path: 'h.go', source: `func (d Deps) handleA(c *echo.Context) error { return nil }` },
    ])
    expect(handlers.get('handleA')?.requestType).toBeUndefined()
  })

  it('reads the keys a converter returns, through a local map and an optional key', () => {
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	view, err := d.view(c,
		thing)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(view))
}

func (d Deps) view(c *echo.Context, t Thing) (map[string]any, error) {
	if t == nil {
		return nil, errMissing
	}
	return toView(t), nil
}

func toView(t Thing) map[string]any {
	out := map[string]any{"id": t.ID}
	if t.Name != "" {
		out["name"] = t.Name
	}
	return out
}`,
      },
    ])
    expect(handlers.get('handleA')?.responseKeys).toEqual(['id', 'name'])
  })

  it('reads the result type of a function literal the handler declares and calls', () => {
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	view := func(current *Tenant) SettingsResponse {
		return SettingsResponse{Name: current.Name}
	}
	return r.Status200(c, contract.ETagJSON(view(tenant)))
}`,
      },
    ])
    expect(handlers.get('handleA')?.responseType).toBe(':SettingsResponse')
  })

  it('reads the type of a field selected from a local of a known struct type', () => {
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
type detailResponse struct {
	Group   *groupResponse    \`json:"group"\`
	Members []memberResponse \`json:"members"\`
}

func detail(c *echo.Context) (*detailResponse, error) { return nil, nil }

func (d Deps) handleA(c *echo.Context) error {
	view, err := detail(c)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.ETagJSON(view.Group, tag))
}

func (d Deps) handleB(c *echo.Context) error {
	view, err := detail(c)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(view.Members))
}`,
      },
    ])
    expect(handlers.get('handleA')?.responseType).toBe(':groupResponse')
    expect(handlers.get('handleB')?.responseType).toBeUndefined()
  })

  it('does not read a local map another function may change', () => {
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	out := map[string]any{"id": id}
	decorate(out)
	return r.Status200(c, contract.JSON(out))
}`,
      },
    ])
    expect(handlers.get('handleA')?.responseKeys).toBeUndefined()
  })

  it('reads an anonymous struct written in place, but not one that embeds a struct', () => {
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	return r.Status200(c, contract.JSON(struct {
		Name string \`json:"name"\`
	}{name}))
}

func (d Deps) handleB(c *echo.Context) error {
	return r.Status200(c, contract.JSON(struct {
		summary
		Name string \`json:"name"\`
	}{s, name}))
}`,
      },
    ])
    expect(handlers.get('handleA')?.responseKeys).toEqual(['name'])
    expect(handlers.get('handleB')?.responseKeys).toBeUndefined()
    expect(handlers.get('handleB')?.responseType).toBeUndefined()
  })

  it('reads the response keys of a map literal written in place', () => {
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{
		"id": id, "status": status,
	})
}`,
      },
    ])
    expect(handlers.get('handleA')?.responseKeys).toEqual(['id', 'status'])
  })

  it('reads only the first level of a nested map literal', () => {
    // The contract compares envelopes, so a nested key is not a response key.
    // Reading them all reported five spurious extras on CheckAccess alone.
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"result": map[string]any{
		"permitted":     result.Permitted,
		"model_version": result.ModelVersion,
	}})
}`,
      },
    ])
    expect(handlers.get('handleA')?.responseKeys).toEqual(['result'])
  })

  it('reads a map literal of any value type, not only map[string]any', () => {
    // Reading only map[string]any left 30-odd operations unchecked for no reason
    // other than the element type the handler happened to write.
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	return support.NoStoreJSON(c, http.StatusOK, map[string]string{"csrf_token": csrf})
}`,
      },
    ])
    expect(handlers.get('handleA')?.responseKeys).toEqual(['csrf_token'])
  })

  it('does not mistake a quoted string value for a key', () => {
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"status": "queued"})
}`,
      },
    ])
    expect(handlers.get('handleA')?.responseKeys).toEqual(['status'])
  })

  it('reads the response type of a struct literal written in place', () => {
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	return c.JSON(http.StatusOK, listResponse{Items: items})
}`,
      },
    ])
    expect(handlers.get('handleA')?.responseType).toBe(':listResponse')
  })

  it('reads the success write, not whichever write comes first', () => {
    // handleReadyz writes 503 twice before its 200. Taking the first match
    // compared the contract's success body against an error body and reported a
    // difference that was not there.
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	if draining {
		return c.JSON(http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
	}
	return c.JSON(http.StatusOK, map[string]any{"status": s, "dependencies": d})
}`,
      },
    ])
    expect(handlers.get('handleA')?.responseKeys?.sort()).toEqual(['dependencies', 'status'])
  })

  it('stays unresolved when two success writes disagree about the shape', () => {
    // Guessing between them is how a checker starts reporting differences that
    // depend on which branch it happened to read.
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	if verbose {
		return c.JSON(http.StatusOK, map[string]any{"status": s, "dependencies": d})
	}
	return c.JSON(http.StatusOK, map[string]string{"status": s})
}`,
      },
    ])
    expect(handlers.get('handleA')?.responseKeys).toBeUndefined()
  })

  it('leaves the response unresolved when a variable is returned', () => {
    // This is the honest half: `conn` needs type inference the regex does not do.
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `
func (d Deps) handleA(c *echo.Context) error {
	return support.NoStoreJSON(c, http.StatusCreated, conn)
}`,
      },
    ])
    const handler = handlers.get('handleA')
    expect(handler?.responseKeys).toBeUndefined()
    expect(handler?.responseType).toBeUndefined()
  })

  it('reads an ETag JSON body built by a typed converter in the handler package', () => {
    const handlers = collectGoHandlers([
      {
        path: 'handlers/routes.go',
        source: `func handleA(c *echo.Context) error {
          result := toResponse(entity)
          return support.ETagJSON(c, http.StatusOK, result)
        }`,
      },
      {
        path: 'handlers/response.go',
        source: 'func toResponse(entity Entity) *outputResponse { return &outputResponse{} }',
      },
      {
        path: 'other/response.go',
        source: 'func toResponse(entity Entity) otherResponse { return otherResponse{} }',
      },
    ])
    expect(handlers.get('handleA')?.responseType).toBe('handlers:outputResponse')
  })

  it('reads the type a function of another package returns, through its import', () => {
    const handlers = collectGoHandlers([
      {
        path: 'module/handlers/routes.go',
        source: `import (
	views "example.com/app/module/usecases"
)

func handleA(c *echo.Context) error {
	view, err := views.Load(c)
	if err != nil {
		return err
	}
	return r.Status200(c, contract.JSON(view))
}`,
      },
      {
        path: 'module/usecases/load.go',
        source: 'func Load(c *echo.Context) (*View, error) { return nil, nil }',
      },
    ])
    expect(handlers.get('handleA')?.responseType).toBe('module/usecases:View')
  })

  it('reads the JSON body a typed response writes, and ignores its error bodies', () => {
    // contract_http の型付きの応答は、状態コードをメソッド名で、本文を contract.JSON で渡す。
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `func handleA(c *echo.Context) error {
	r := contract.StartTotpEnrollment{}
	if enrolled {
		return r.Status409(c, contract.Problem("mfa_already_enrolled", "x"))
	}
	return r.Status200(c, contract.JSON(totpResponse{Secret: secret}))
}

func handleB(c *echo.Context) error {
	return contract.GetThing{}.Status200(c, contract.ETagJSON(map[string]any{"id": id}))
}

func handleC(c *echo.Context) error {
	return contract.DeleteThing{}.Status204(c, contract.NoContent())
}

func handleD(c *echo.Context) error {
	return contract.GetThing{}.Status200(c, contract.ETagJSON(map[string]any{"id": id}, thingTag(id)))
}`,
      },
    ])
    expect(handlers.get('handleA')?.responseType).toBe(':totpResponse')
    expect(handlers.get('handleB')?.responseKeys).toEqual(['id'])
    expect(handlers.get('handleC')?.responseType).toBeUndefined()
    // 明示したタグ（第 2 引数）は本文の形に含めない。
    expect(handlers.get('handleD')?.responseKeys).toEqual(['id'])
  })

  it('leaves a handler with an unknown JSON status unresolved even when another write is readable', () => {
    const handlers = collectGoHandlers([
      {
        path: 'h.go',
        source: `func handleA(c *echo.Context) error {
          if condition {
            return c.JSON(status, body)
          }
          return c.JSON(http.StatusOK, response{ID: id})
        }`,
      },
    ])
    expect(handlers.get('handleA')?.responseType).toBeUndefined()
  })
})

describe('collectGoStructs', () => {
  it('collects json tag names and drops omitempty and the ignore marker', () => {
    const structs = collectGoStructs([
      {
        path: 's.go',
        source: `
type registerConnectionRequest struct {
	BaseURL    string            \`json:"base_url"\`
	Credential credentialRequest \`json:"credential,omitempty"\`
	internal   string            \`json:"-"\`
	NoTag      string
}`,
      },
    ])
    expect(structs.get('registerConnectionRequest')).toEqual(['base_url', 'credential'])
  })

  it('keeps two structs in one file apart', () => {
    const structs = collectGoStructs([
      {
        path: 's.go',
        source: `
type a struct {
	X string \`json:"x"\`
}

type b struct {
	Y string \`json:"y"\`
}`,
      },
    ])
    expect(structs.get('a')).toEqual(['x'])
    expect(structs.get('b')).toEqual(['y'])
  })

  // encoding/json は埋め込んだ構造体の項目を外側の項目として読む。辿らないと、
  // 共有の型に一項目を足しただけの要求を、ほぼ全項目の欠落として報告する。
  it('reads the structs of a grouped type declaration', () => {
    const structs = collectGoStructs([
      {
        path: 's.go',
        source: `
type (
	first struct {
		ID string \`json:"id"\`
	}
	second struct {
		Name string \`json:"name"\`
	}
)`,
      },
    ])
    expect(structs.get('first')).toEqual(['id'])
    expect(structs.get('second')).toEqual(['name'])
  })

  it('reads an inline struct-typed field as one field of the outer struct', () => {
    const structs = collectGoStructs([
      {
        path: 's.go',
        source: `
type Config struct {
	Patch struct {
		Supported bool \`json:"supported"\`
	} \`json:"patch"\`
	Name string \`json:"name"\`
}`,
      },
    ])
    expect(structs.get('Config')).toEqual(['patch', 'name'])
  })

  it('promotes the json fields of an embedded struct, declared before or after it', () => {
    const structs = collectGoStructs([
      {
        path: 's.go',
        source: `
type outer struct {
	shared
	*pointerShared
	Extra string \`json:"extra"\`
}

type shared struct {
	X string \`json:"x"\`
}

type pointerShared struct {
	Y string \`json:"y"\`
}`,
      },
    ])
    expect(structs.get('outer')?.toSorted()).toEqual(['extra', 'x', 'y'])
  })
})

/** A minimal compiled-OpenAPI shape carrying one operation. */
function documentWith(operation: Record<string, unknown>): OpenAPIDocument {
  return {
    paths: { '/api/admin/v1/things/{id}': { post: { operationId: 'CreateThing', ...operation } } },
    components: { schemas: {} },
  } as OpenAPIDocument
}

const goSources = (handlerBody: string, structs: string) => ({
  routes: collectRoutes([
    { path: 'routes.go', source: `g.POST("/api/admin/v1/things/:id", d.handleCreate)` },
  ]),
  handlers: [
    { path: 'h.go', source: `func (d Deps) handleCreate(c *echo.Context) error {${handlerBody}}` },
  ],
  structs: [{ path: 's.go', source: structs }],
})

describe('diffContract', () => {
  const requestBody = (properties: Record<string, unknown>) => ({
    requestBody: {
      content: { 'application/json': { schema: { type: 'object', properties } } },
    },
  })

  it('does not expect a request to decode a readOnly property', () => {
    const go = goSources(
      `
	var req createThingRequest
	_ = support.DecodeJSON(c.Request(), &req)
	return nil`,
      `type createThingRequest struct {
	Name string \`json:"name"\`
}`,
    )
    const result = diffContract(
      documentWith(requestBody({ name: {}, version: { readOnly: true } })),
      go.routes,
      [...go.handlers, ...go.structs],
    )
    expect(result.findings.map((f) => f.message)).toEqual([])
  })

  it('reports a request property the Go struct does not decode', () => {
    // wi-381's defect: the contract declares fields the handler never reads.
    const go = goSources(
      `
	var req createThingRequest
	_ = support.DecodeJSON(c.Request(), &req)
	return nil`,
      `type createThingRequest struct {
	Name string \`json:"name"\`
}`,
    )
    const result = diffContract(
      documentWith(requestBody({ name: {}, description: {} })),
      go.routes,
      [...go.handlers, ...go.structs],
    )
    const messages = result.findings.map((f) => f.message)
    expect(messages.some((m) => m.includes('D1') && m.includes('description'))).toBe(true)
  })

  it('compares a request decoded into an anonymous struct', () => {
    const go = goSources(
      `
	var req struct {
		Name string \`json:"name"\`
	}
	_ = support.DecodeJSON(c.Request(), &req)
	return nil`,
      '',
    )
    const result = diffContract(
      documentWith(requestBody({ name: {}, description: {} })),
      go.routes,
      [...go.handlers, ...go.structs],
    )
    expect(result.unresolved).toEqual([])
    expect(result.findings.map((f) => f.key)).toEqual(['D1 CreateThing'])
  })

  it('reads a request decoded by a function the handler passes the request to', () => {
    const go = goSources(
      `
	raw, err := io.ReadAll(c.Request().Body)
	if err != nil {
		return err
	}
	thing, err := domain.DecodeThing(raw)
	_ = json.Unmarshal(other, &ignored)
	return nil`,
      '',
    )
    const result = diffContract(
      documentWith(requestBody({ name: {}, description: {} })),
      go.routes,
      [
        ...go.handlers,
        {
          path: 'domain/thing.go',
          source: `func DecodeThing(body []byte) (Thing, error) {
	request := thingRequest{}
	if err := json.Unmarshal(body, &request); err != nil {
		return Thing{}, err
	}
	return Thing{}, nil
}

type thingRequest struct {
	Name string \`json:"name"\`
}`,
        },
      ],
    )
    expect(result.unresolved).toEqual([])
    expect(result.findings.map((f) => f.key)).toEqual(['D1 CreateThing'])
  })

  it('finds a route handler that takes more than the context', () => {
    const result = diffContract(
      documentWith(requestBody({ name: {} })),
      collectRoutes([
        {
          path: 'routes.go',
          source: `g.POST("/api/admin/v1/things/:id", func(c *echo.Context) error {
		return d.create(c, "fixed")
	})`,
        },
      ]),
      [
        {
          path: 'h.go',
          source: `func (d Deps) create(c *echo.Context, mode string) error {
	var req struct {
		Name string \`json:"name"\`
	}
	_ = support.DecodeJSON(c.Request(), &req)
	return nil
}`,
        },
      ],
    )
    expect(result.unresolved).toEqual([])
    expect(result.findings).toEqual([])
  })

  it('reports a Go field the contract does not declare', () => {
    const go = goSources(
      `
	var req createThingRequest
	_ = support.DecodeJSON(c.Request(), &req)
	return nil`,
      `type createThingRequest struct {
	Name        string \`json:"name"\`
	Description string \`json:"description"\`
}`,
    )
    const result = diffContract(documentWith(requestBody({ name: {} })), go.routes, [
      ...go.handlers,
      ...go.structs,
    ])
    expect(result.findings.some((f) => f.message.includes('description'))).toBe(true)
  })

  it('keeps the properties a schema declares beside its allOf', () => {
    // TypeSpec emits `model B extends A { ... }` as allOf [A] plus B's own properties.
    const go = goSources(
      `
	var req createThingRequest
	_ = support.DecodeJSON(c.Request(), &req)
	return nil`,
      `type createThingRequest struct {
	Name     string \`json:"name"\`
	Revision int64  \`json:"revision"\`
}`,
    )
    const document = documentWith({
      requestBody: {
        content: {
          'application/json': {
            schema: {
              type: 'object',
              allOf: [{ $ref: '#/components/schemas/ThingInput' }],
              properties: { revision: {} },
            },
          },
        },
      },
    })
    document.components = { schemas: { ThingInput: { type: 'object', properties: { name: {} } } } }
    const result = diffContract(document, go.routes, [...go.handlers, ...go.structs])
    expect(result.findings.map((f) => f.message)).toEqual([])
  })

  it('passes when the property sets match', () => {
    const go = goSources(
      `
	var req createThingRequest
	_ = support.DecodeJSON(c.Request(), &req)
	return nil`,
      `type createThingRequest struct {
	Name string \`json:"name"\`
}`,
    )
    const result = diffContract(documentWith(requestBody({ name: {} })), go.routes, [
      ...go.handlers,
      ...go.structs,
    ])
    expect(result.findings).toEqual([])
    expect(result.unresolved).toEqual([])
  })

  it('reports a path parameter also declared as a request body property', () => {
    // wi-382's other defect class: the id is in the path and in the body.
    const go = goSources(
      `
	var req createThingRequest
	_ = support.DecodeJSON(c.Request(), &req)
	return nil`,
      `type createThingRequest struct {
	ID   string \`json:"id"\`
	Name string \`json:"name"\`
}`,
    )
    const document = documentWith({
      parameters: [{ name: 'id', in: 'path' }],
      ...requestBody({ id: {}, name: {} }),
    })
    const result = diffContract(document, go.routes, [...go.handlers, ...go.structs])
    expect(result.findings.some((f) => f.message.includes('D2') && f.message.includes('id'))).toBe(
      true,
    )
  })

  it('reports a response envelope the handler does not produce', () => {
    // wi-382's fictitious wrapper: the contract says {"response": {...}}, the
    // handler writes the resource itself.
    const go = goSources(
      `
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"id": id})`,
      '',
    )
    const document = documentWith({
      responses: {
        '200': {
          content: {
            'application/json': {
              schema: { type: 'object', properties: { response: {} } },
            },
          },
        },
      },
    })
    const result = diffContract(document, go.routes, [...go.handlers, ...go.structs])
    expect(
      result.findings.some((f) => f.message.includes('D3') && f.message.includes('response')),
    ).toBe(true)
  })

  describe('a success response written by a shared body', () => {
    // ジョブやエクスポートは、操作の型を共有の本体へ渡し、本体が成功応答を書く。
    const document = documentWith({
      responses: {
        '200': {
          content: {
            'application/json': { schema: { type: 'object', properties: { job: {} } } },
          },
        },
      },
    })
    const shared = (handlerBody: string, extra = '') => [
      ...goSources(handlerBody, '').handlers,
      {
        path: 'shared.go',
        source: `func (d Deps) getJob(c *echo.Context, r jobResponses) error {
	return r.Status200(c, contract.JSON(map[string]any{"item": job}))
}
${extra}`,
      },
    ]

    it('resolves a shared body named like one in another package to the same package', () => {
      const result = diffContract(document, goSources('', '').routes, [
        ...shared(`
	return d.getJob(c, contract.GetJob{})`),
        {
          path: 'other/shared.go',
          source: `func (d Deps) getJob(c *echo.Context, r jobResponses) error {
	return r.Status200(c, contract.JSON(map[string]any{"job": job}))
}`,
        },
      ])
      expect(result.unresolved).toEqual([])
      expect(result.findings.map((f) => f.key)).toEqual(['D3 CreateThing', 'D3 CreateThing'])
    })

    it('does not compare a type that writes its own JSON', () => {
      const go = goSources(
        `
	return r.Status200(c, contract.JSON(view{}))`,
        `type view struct {
	Item string \`json:"item"\`
}

func (v view) MarshalJSON() ([]byte, error) { return nil, nil }`,
      )
      const result = diffContract(document, go.routes, [
        { path: 'h.go', source: go.handlers[0]?.source ?? '' },
        { path: 'h.go', source: go.structs[0]?.source ?? '' },
      ])
      expect(result.findings).toEqual([])
      expect(result.unresolved.map((u) => u.reason)).toEqual(['response-not-a-literal'])
    })

    it('decides a writer that takes the status from the constant each call passes', () => {
      const writer = {
        path: 'writer.go',
        source: `func (d Deps) writeThing(c *echo.Context, status int, t Thing) error {
	return support.NoStoreJSON(c, status, map[string]any{"item": t})
}

func (d Deps) writeError(c *echo.Context, status int, message string) error {
	return c.JSON(status, map[string]any{"detail": message})
}`,
      }
      const created = diffContract(document, goSources('', '').routes, [
        ...goSources(
          `
	if bad {
		return d.writeError(c, http.StatusBadRequest, "bad")
	}
	return d.writeThing(c, http.StatusCreated, thing)`,
          '',
        ).handlers,
        writer,
      ])
      expect(created.unresolved).toEqual([])
      expect(created.findings.map((f) => f.message)).toEqual([
        'D3 CreateThing: the contract declares response keys the handler does not write: job',
        'D3 CreateThing: the handler writes response keys the contract does not declare: item',
      ])

      const dynamic = diffContract(document, goSources('', '').routes, [
        ...goSources(
          `
	return d.writeError(c, code, "bad")`,
          '',
        ).handlers,
        writer,
      ])
      expect(dynamic.unresolved.map((u) => u.reason)).toEqual(['response-not-a-literal'])
    })

    it('carries a status passed through a parameter to the writer that uses it', () => {
      const writers = {
        path: 'problem.go',
        source: `func WriteProblem(c *echo.Context, status int, code string) error {
	return WriteProblemBody(c, status, code)
}

func WriteProblemBody(c *echo.Context, status int, body any) error {
	return NoStoreJSON(c, status, body)
}`,
      }
      const handled = (status: string) =>
        diffContract(document, goSources('', '').routes, [
          ...shared(`
	if bad {
		return WriteProblem(c, ${status}, "bad")
	}
	return d.getJob(c, contract.GetJob{})`),
          writers,
        ])
      expect(handled('http.StatusBadRequest').unresolved).toEqual([])
      // 成功の状態コードを渡すと、本文の形を読めない書き込みが成功応答になるので判定しない。
      expect(handled('http.StatusOK').unresolved.map((u) => u.reason)).toEqual([
        'response-not-a-literal',
      ])
    })

    it('reads the response the shared body writes', () => {
      const result = diffContract(
        document,
        goSources('', '').routes,
        shared(`
	return d.getJob(c, contract.GetJob{})`),
      )
      expect(result.unresolved).toEqual([])
      expect(result.findings.map((f) => f.message)).toEqual([
        'D3 CreateThing: the contract declares response keys the handler does not write: job',
        'D3 CreateThing: the handler writes response keys the contract does not declare: item',
      ])
    })

    it('does not decide when another error-returning callee cannot be resolved', () => {
      // 同じ名前の定義が二つあると引けず、その呼び出し先が成功応答を書くかがわからない。
      const result = diffContract(
        document,
        goSources('', '').routes,
        shared(
          `
	if err := d.refresh(c); err != nil {
		return err
	}
	return d.getJob(c, contract.GetJob{})`,
          `func (d Deps) refresh(c *echo.Context) error { return nil }
func (s Store) refresh(c *echo.Context) error { return c.JSON(http.StatusOK, map[string]any{"job": 1}) }`,
        ),
      )
      expect(result.unresolved.map((entry) => entry.reason)).toEqual(['response-not-a-literal'])
    })

    it('passes over a callee named twice when neither definition writes a success response', () => {
      const result = diffContract(
        document,
        goSources('', '').routes,
        shared(
          `
	if err := d.refresh(c); err != nil {
		return err
	}
	return d.getJob(c, contract.GetJob{})`,
          `func (d Deps) refresh(c *echo.Context) error { return nil }
func (s Store) refresh(c *echo.Context) error { return c.JSON(http.StatusBadRequest, nil) }`,
        ),
      )
      expect(result.unresolved).toEqual([])
    })
  })

  it('matches a route whose parameter is spelled differently, when the shape is unique', () => {
    // The contract says {tenant_id}; the code registers :target_tenant_id. The
    // bodies are still comparable, and refusing to compare them would hide a
    // real body drift behind a naming difference.
    const routes = collectRoutes([
      { path: 'routes.go', source: `g.POST("/api/admin/v1/things/:thing_id", d.handleCreate)` },
    ])
    const go = goSources(
      `
	var req createThingRequest
	_ = support.DecodeJSON(c.Request(), &req)
	return nil`,
      `type createThingRequest struct {
	Name string \`json:"name"\`
}`,
    )
    const result = diffContract(documentWith(requestBody({ name: {}, extra: {} })), routes, [
      ...go.handlers,
      ...go.structs,
    ])
    expect(result.unresolved).toEqual([])
    expect(result.findings.some((f) => f.message.includes('extra'))).toBe(true)
  })

  it('stays unresolved when two routes share the same shape', () => {
    // Falling back to shape is only safe while it names one handler. Comparing
    // against the wrong one is the silent-wrong-answer this check must not give.
    const routes = collectRoutes([
      {
        path: 'routes.go',
        source: `
	g.POST("/api/admin/v1/things/:a", d.handleCreate)
	g.POST("/api/admin/v1/things/:b", d.handleOther)`,
      },
    ])
    const result = diffContract(documentWith(requestBody({ name: {} })), routes, [])
    expect(result.unresolved[0]?.reason).toBe('route-not-found')
  })

  it('keys a finding by rule and operation so the baseline survives a rename', () => {
    const go = goSources(
      `
	var req createThingRequest
	_ = support.DecodeJSON(c.Request(), &req)
	return nil`,
      `type createThingRequest struct {
	Name string \`json:"name"\`
}`,
    )
    const result = diffContract(documentWith(requestBody({ name: {}, extra: {} })), go.routes, [
      ...go.handlers,
      ...go.structs,
    ])
    expect(result.findings[0]?.key).toBe('D1 CreateThing')
  })

  it('compares a nested object property against the nested Go struct', () => {
    // wi-381's defect lived in UserAttributeDef, which is nested inside another
    // model rather than being a request body itself. A check that only reads the
    // first level would not fail if that defect came back — which is the one
    // thing this work item's Verification asks for by name.
    const go = goSources(
      `
	var req createThingRequest
	_ = support.DecodeJSON(c.Request(), &req)
	return nil`,
      `type createThingRequest struct {
	Name       string            \`json:"name"\`
	Credential credentialRequest \`json:"credential"\`
}

type credentialRequest struct {
	AuthMethod string \`json:"auth_method"\`
}`,
    )
    const document = {
      paths: {
        '/api/admin/v1/things/{id}': {
          post: {
            operationId: 'CreateThing',
            requestBody: {
              content: {
                'application/json': {
                  schema: {
                    type: 'object',
                    properties: {
                      name: {},
                      credential: { $ref: '#/components/schemas/Credential' },
                    },
                  },
                },
              },
            },
          },
        },
      },
      components: {
        schemas: {
          Credential: {
            type: 'object',
            properties: { auth_method: {}, bearer_token: {} },
          },
        },
      },
    } as unknown as OpenAPIDocument
    const result = diffContract(document, go.routes, [...go.handlers, ...go.structs])
    expect(
      result.findings.some(
        (f) => f.message.includes('credential') && f.message.includes('bearer_token'),
      ),
    ).toBe(true)
  })

  it('does not recurse into a nested property the Go struct does not name', () => {
    // The missing property is already reported at the level above; descending
    // into it would report the same drift twice.
    const go = goSources(
      `
	var req createThingRequest
	_ = support.DecodeJSON(c.Request(), &req)
	return nil`,
      `type createThingRequest struct {
	Name string \`json:"name"\`
}`,
    )
    const document = {
      paths: {
        '/api/admin/v1/things/{id}': {
          post: {
            operationId: 'CreateThing',
            requestBody: {
              content: {
                'application/json': {
                  schema: {
                    type: 'object',
                    properties: { name: {}, nested: { type: 'object', properties: { a: {} } } },
                  },
                },
              },
            },
          },
        },
      },
      components: { schemas: {} },
    } as unknown as OpenAPIDocument
    const result = diffContract(document, go.routes, [...go.handlers, ...go.structs])
    expect(result.findings).toHaveLength(1)
    expect(result.findings[0]?.message).toContain('nested')
  })

  it('records an operation whose route is not registered as unresolved', () => {
    const result = diffContract(documentWith(requestBody({ name: {} })), new Map(), [])
    expect(result.findings).toEqual([])
    expect(result.unresolved).toHaveLength(1)
    expect(result.unresolved[0]?.reason).toBe('route-not-found')
  })

  it('records an unfollowable decode target as unresolved rather than passing it', () => {
    // The rule the Risk Notes ask for: what the checker cannot follow must not
    // be counted as agreement.
    const go = goSources(
      `
	_ = support.DecodeJSON(c.Request(), &d.buffer)
	return nil`,
      '',
    )
    const result = diffContract(documentWith(requestBody({ name: {} })), go.routes, [
      ...go.handlers,
      ...go.structs,
    ])
    expect(result.findings).toEqual([])
    expect(result.unresolved[0]?.reason).toBe('request-type-not-found')
  })

  it('does not fault an operation that declares no request body', () => {
    const go = goSources('\n\treturn nil', '')
    const result = diffContract(documentWith({}), go.routes, [...go.handlers, ...go.structs])
    expect(result.findings).toEqual([])
    expect(result.unresolved).toEqual([])
  })

  it('does not fault a nested response key against a first-level contract key', () => {
    // The regression that produced five spurious extras on CheckAccess: the
    // handler writes {"result": {...}} and the contract declares `result`.
    const go = goSources(
      `
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"result": map[string]any{
		"permitted": p, "model_version": v,
	}})`,
      '',
    )
    const document = documentWith({
      responses: {
        '200': {
          content: {
            'application/json': { schema: { type: 'object', properties: { result: {} } } },
          },
        },
      },
    })
    const result = diffContract(document, go.routes, [...go.handlers, ...go.structs])
    expect(result.findings).toEqual([])
  })

  it('resolves a $ref request schema through components', () => {
    const document = {
      paths: {
        '/api/admin/v1/things/{id}': {
          post: {
            operationId: 'CreateThing',
            requestBody: {
              content: {
                'application/json': { schema: { $ref: '#/components/schemas/CreateThingBody' } },
              },
            },
          },
        },
      },
      components: {
        schemas: { CreateThingBody: { type: 'object', properties: { name: {}, extra: {} } } },
      },
    } as unknown as OpenAPIDocument
    const go = goSources(
      `
	var req createThingRequest
	_ = support.DecodeJSON(c.Request(), &req)
	return nil`,
      `type createThingRequest struct {
	Name string \`json:"name"\`
}`,
    )
    const result = diffContract(document, go.routes, [...go.handlers, ...go.structs])
    expect(result.findings.some((f) => f.message.includes('extra'))).toBe(true)
  })
})

describe('routeHandler', () => {
  // echo の Group の下に登録した経路は、接頭辞を除いた形でしか collectRoutes に現れない。
  const files = [
    {
      path: 'server.go',
      source: `tenantGroup := e.Group("/realms/:tenant_id", pathTenant)
d.SigningKeys.Register(tenantGroup)`,
    },
    { path: 'keys.go', source: 'g.GET("/jwks", d.handleJWKS)' },
  ]
  const routes = collectRoutes(files)
  const shapes = shapeIndex(routes)

  it('finds a route registered under a group by removing the group prefix', () => {
    expect(collectGroupPrefixes(files)).toEqual(['/realms/{tenant_id}'])
    expect(
      routeHandler('GET /realms/{tenant_id}/jwks', routes, shapes, collectGroupPrefixes(files)),
    ).toBe('handleJWKS')
  })

  it('does not strip a prefix no group declares', () => {
    expect(
      routeHandler('GET /tenants/{tenant_id}/jwks', routes, shapes, collectGroupPrefixes(files)),
    ).toBe(undefined)
  })
})
