// 管理 API の設定と応答の型と、その呼び出しである。型は mcpgateway/internal/management_http の JSON に対応する。

export type Features = {
  audience: boolean
  approval: boolean
  agent: boolean
  downstream: boolean
}

export type Session = {
  tenant: string
  csrf: string
  features: Features
  mcp_base_url: string
  connections_url: string
}

export type LimitUnit = 'user' | 'agent'

export type Limit = { by?: LimitUnit[]; max_requests: number; window_seconds: number }

export type ToolRule = {
  scopes?: string[]
  deny_when?: string
  require_approval?: boolean
  require_approval_when?: string
  limits?: Limit[]
}

export type RESTTool = { operation_id: string; name: string; description: string }

export type Upstream = {
  path: string
  upstream: string
  scopes: string[] | null
  audience?: string
  tools?: Record<string, ToolRule>
  connector_id?: string
  downstream_resource?: string
  rest?: { openapi: string; tools: RESTTool[] }
}

/** tools を省いた項目は、すべてのツールを載せる。 */
export type Member = { upstream_path: string; tools?: string[] }

export type Aggregation = { path: string; audience?: string; members: Member[] }

export type Settings = { upstreams: Upstream[]; aggregations: Aggregation[] }

export type SettingsDocument = { version: number; settings: Settings }

export type ConnectorStatus = 'active' | 'disabled'

export type ConnectorDefinition = {
  name: string
  status: ConnectorStatus
  authorization_endpoint: string
  token_endpoint: string
  revocation_endpoint: string
  client_id: string
  client_secret?: string
  token_endpoint_auth_method: string
  allowed_scopes: string[]
}

export type Connector = Omit<ConnectorDefinition, 'client_secret'> & {
  id: string
  version: number
  registration_method: string
  issuer?: string
}

export type DiscoveredServer = {
  issuer: string
  authorization_endpoint: string
  token_endpoint: string
  revocation_endpoint?: string
  scopes: string[]
  registration_method: string
}

export type DiscoveryFailure =
  | 'authentication_not_required'
  | 'metadata_not_found'
  | 'metadata_invalid'
  | 'resource_mismatch'
  | 'authorization_server_metadata_not_found'
  | 'authorization_server_metadata_invalid'
  | 'issuer_mismatch'
  | 'pkce_not_supported'
  | 'unreachable'

export type Discovery = {
  authentication: string
  authorization_server?: DiscoveredServer
  failure?: DiscoveryFailure
}

export type DiscoveredConnector = {
  name: string
  upstream: string
  issuer: string
  client_id?: string
  client_secret?: string
  allowed_scopes: string[]
}

export type ListedTool = {
  name: string
  title?: string
  read_only_hint?: boolean
  destructive_hint?: boolean
}

export type ToolListing =
  | { status: 'fetched'; tools: ListedTool[]; complete: boolean }
  | {
      status:
        | 'connection_required'
        | 'unauthorized'
        | 'forbidden'
        | 'unreachable'
        | 'invalid_response'
    }

export type Connection = {
  user_id: string
  subject: string
  connectors: string[]
  last_used_at: string | null
}

/** ApiError は管理 API が返した失敗である。code を文言にするのは errorMessage が行う。 */
export class ApiError extends Error {
  constructor(
    readonly code: string | undefined,
    message: string,
    readonly paths: string[] = [],
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

export type Api = ReturnType<typeof createApi>

export function createApi(base: string, csrf = '') {
  async function call<T>(method: string, path: string, body?: unknown): Promise<T> {
    const response = await fetch(`${base}/api/${path}`, {
      method,
      headers: {
        'X-CSRF-Token': csrf,
        ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
    })
    if (response.status === 401) {
      location.assign(`${base}/login?return_to=${encodeURIComponent(location.pathname)}`)
      throw new ApiError('login_required', 'log in to the gateway administration')
    }
    if (response.status === 204) return undefined as T
    const result = await response.json().catch(() => ({}))
    if (response.ok) return result as T
    const { code, message = '', paths } = result.error ?? {}
    throw new ApiError(code, message, paths)
  }
  const id = encodeURIComponent
  return {
    session: () => call<Session>('GET', 'session'),
    logout: () => call<void>('POST', 'logout'),
    settings: () => call<SettingsDocument>('GET', 'settings'),
    saveSettings: (next: SettingsDocument) => call<SettingsDocument>('PUT', 'settings', next),
    connectors: async () =>
      (await call<{ connectors: Connector[] }>('GET', 'connectors')).connectors,
    createConnector: (next: ConnectorDefinition) => call<Connector>('POST', 'connectors', next),
    createDiscoveredConnector: (next: DiscoveredConnector) =>
      call<Connector>('POST', 'connectors/discovered', next),
    updateConnector: (current: Connector, next: ConnectorDefinition) =>
      call<Connector>('PUT', `connectors/${id(current.id)}`, { version: current.version, ...next }),
    deleteConnector: (connector: Connector) =>
      call<void>('DELETE', `connectors/${id(connector.id)}`),
    discover: (url: string) => call<Discovery>('POST', 'discoveries', { url }),
    listTools: (upstream: string, connectorID?: string) =>
      call<ToolListing>('POST', 'tool-listings', {
        upstream,
        ...(connectorID ? { connector_id: connectorID } : {}),
      }),
    connections: async () =>
      (await call<{ connections: Connection[] }>('GET', 'connections')).connections,
    deleteConnections: (userID: string) => call<void>('DELETE', `connections/${id(userID)}`),
  }
}
