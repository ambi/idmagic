// 管理 API の呼び出しである。型は spec/mcpgateway の契約から生成する。
import type {
  Connector,
  ConnectorDefinition,
  DiscoveredConnector,
  ErrorCode,
  Operations,
  SettingsDocument,
} from './contract.gen'

export type * from './contract.gen'

/** ApiError は管理 API が返した失敗である。code を文言にするのは errorMessage が行う。 */
export class ApiError extends Error {
  constructor(
    readonly code: ErrorCode | undefined,
    message: string,
    readonly paths: string[] = [],
  ) {
    super(message)
    this.name = 'ApiError'
  }
}

type Operation = keyof Operations

/** Input は、契約が求める経路の値と本文である。 */
type Input<O extends Operation> = Omit<Operations[O], 'response'>

export function createApi(base: string, csrf = '') {
  async function call<O extends Operation>(
    operation: O,
    input: Input<O>,
  ): Promise<Operations[O]['response']> {
    const { params = {}, body } = input as { params?: Record<string, string>; body?: unknown }
    const [method, template = ''] = operation.split(' ')
    const path = template.replace(/\{(\w+)\}/g, (_, name) => encodeURIComponent(params[name] ?? ''))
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
    if (response.status === 204) return undefined as Operations[O]['response']
    const result = await response.json().catch(() => ({}))
    if (response.ok) return result
    const { code, message = '', paths } = result.error ?? {}
    throw new ApiError(code, message, paths)
  }
  return {
    session: () => call('GET session', {}),
    logout: () => call('POST logout', {}),
    settings: () => call('GET settings', {}),
    saveSettings: (body: SettingsDocument) => call('PUT settings', { body }),
    connectors: async () => (await call('GET connectors', {})).connectors,
    createConnector: (body: ConnectorDefinition) => call('POST connectors', { body }),
    createDiscoveredConnector: (body: DiscoveredConnector) =>
      call('POST connectors/discovered', { body }),
    updateConnector: ({ id, version }: Connector, next: ConnectorDefinition) =>
      call('PUT connectors/{id}', { params: { id }, body: { version, ...next } }),
    deleteConnector: ({ id }: Connector) => call('DELETE connectors/{id}', { params: { id } }),
    discover: (url: string) => call('POST discoveries', { body: { url } }),
    listTools: (upstream: string, connectorID?: string) =>
      call('POST tool-listings', {
        body: { upstream, ...(connectorID ? { connector_id: connectorID } : {}) },
      }),
    connections: async () => (await call('GET connections', {})).connections,
    deleteConnections: (user: string) => call('DELETE connections/{user}', { params: { user } }),
  }
}

export type Api = ReturnType<typeof createApi>
