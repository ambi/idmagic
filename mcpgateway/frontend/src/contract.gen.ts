// Code generated from spec/mcpgateway/main.tsp by mise run generate-contract; DO NOT EDIT.

export type Aggregation = {
  path: string
  audience?: string
  members: Array<Member>
}

export type Connection = {
  user_id: string
  subject: string
  connectors: Array<string>
  last_used_at: string | null
}

export type ConnectionList = {
  connections: Array<Connection>
}

export type Connector = {
  id: string
  version: number
  name: string
  status: ConnectorStatus
  authorization_endpoint: string
  token_endpoint: string
  revocation_endpoint: string
  client_id: string
  token_endpoint_auth_method: TokenEndpointAuthMethod
  allowed_scopes: Array<string>
  registration_method: RegistrationMethod
  issuer?: string
  resource?: string
}

export type ConnectorDefinition = {
  name: string
  status: ConnectorStatus
  authorization_endpoint: string
  token_endpoint: string
  revocation_endpoint: string
  client_id: string
  token_endpoint_auth_method: TokenEndpointAuthMethod
  allowed_scopes: Array<string>
  client_secret?: string
}

export type ConnectorFields = {
  name: string
  status: ConnectorStatus
  authorization_endpoint: string
  token_endpoint: string
  revocation_endpoint: string
  client_id: string
  token_endpoint_auth_method: TokenEndpointAuthMethod
  allowed_scopes: Array<string>
}

export type ConnectorList = {
  connectors: Array<Connector>
}

export type ConnectorStatus = 'active' | 'disabled'

export type ConnectorUpdate = {
  version: number
  name: string
  status: ConnectorStatus
  authorization_endpoint: string
  token_endpoint: string
  revocation_endpoint: string
  client_id: string
  token_endpoint_auth_method: TokenEndpointAuthMethod
  allowed_scopes: Array<string>
  client_secret?: string
}

export type DiscoveredAuthentication = 'tenant_token' | 'upstream_oauth' | 'unknown'

export type DiscoveredConnector = {
  name: string
  upstream: string
  issuer: string
  client_id?: string
  client_secret?: string
  allowed_scopes: Array<string>
}

export type DiscoveredServer = {
  issuer: string
  resource: string
  authorization_endpoint: string
  token_endpoint: string
  revocation_endpoint?: string
  scopes: Array<string>
  registration_method: RegistrationMethod
}

export type Discovery = {
  authentication: DiscoveredAuthentication
  authorization_server?: DiscoveredServer
  failure?: DiscoveryFailure
}

export type DiscoveryFailure = 'authentication_not_required' | 'metadata_not_found' | 'metadata_invalid' | 'resource_mismatch' | 'authorization_server_metadata_not_found' | 'authorization_server_metadata_invalid' | 'issuer_mismatch' | 'pkce_not_supported' | 'unreachable'

export type DiscoveryRequest = {
  url: string
}

export type ErrorBody = {
  error: ErrorDetail
}

export type ErrorCode = 'login_required' | 'forbidden' | 'invalid_request' | 'invalid_settings' | 'invalid_connector' | 'too_large' | 'too_many_requests' | 'conflict' | 'connector_in_use' | 'authorization_server_changed' | 'client_registration_failed' | 'not_found' | 'unavailable'

export type ErrorDetail = {
  code: ErrorCode
  message: string
  paths?: Array<string>
}

export type Features = {
  audience: boolean
  approval: boolean
  agent: boolean
  downstream: boolean
}

export type Limit = {
  by?: Array<LimitUnit>
  max_requests: number
  window_seconds: number
}

export type LimitUnit = 'user' | 'agent'

export type ListedTool = {
  name: string
  title?: string
  read_only_hint?: boolean
  destructive_hint?: boolean
}

export type Member = {
  upstream_path: string
  tools?: Array<string>
}

export type RESTSelection = {
  openapi: string
  tools: Array<RESTTool>
}

export type RESTTool = {
  operation_id: string
  name: string
  description: string
}

export type RegistrationMethod = 'manual' | 'client_id_metadata_document' | 'dynamic'

export type Session = {
  tenant: string
  csrf: string
  features: Features
  mcp_base_url: string
  connections_url: string
}

export type Settings = {
  upstreams: Array<Upstream>
  aggregations: Array<Aggregation>
}

export type SettingsDocument = {
  version: number
  settings: Settings
}

export type TokenEndpointAuthMethod = 'client_secret_basic' | 'client_secret_post' | 'none'

export type ToolListing = {
  status: ToolsStatus
  tools?: Array<ListedTool>
  complete: boolean
}

export type ToolListingRequest = {
  upstream: string
  connector_id?: string
}

export type ToolRule = {
  scopes?: Array<string>
  deny_when?: string
  require_approval_when?: string
  require_approval?: boolean
  limits?: Array<Limit>
}

export type ToolsStatus = 'fetched' | 'connection_required' | 'unauthorized' | 'forbidden' | 'unreachable' | 'invalid_response'

export type Upstream = {
  path: string
  upstream: string
  audience?: string
  scopes: Array<string>
  tools?: Record<string, ToolRule>
  connector_id?: string
  downstream_resource?: string
  rest?: RESTSelection
}

/** 操作ごとの、経路と検索の値、要求の本文、成功の応答の本文。paged は総件数つきのページ分割、conditional は If-Match を受けることを表す。 */
export type Operations = {
  'GET connections': {
    response: ConnectionList
  }
  'DELETE connections/{user}': {
    params: { user: string }
    response: undefined
  }
  'GET connectors': {
    response: ConnectorList
  }
  'POST connectors': {
    body: ConnectorDefinition
    response: Connector
  }
  'POST connectors/discovered': {
    body: DiscoveredConnector
    response: Connector
  }
  'PUT connectors/{id}': {
    params: { id: string }
    body: ConnectorUpdate
    response: Connector
  }
  'DELETE connectors/{id}': {
    params: { id: string }
    response: undefined
  }
  'POST discoveries': {
    body: DiscoveryRequest
    response: Discovery
  }
  'POST logout': {
    response: undefined
  }
  'GET session': {
    response: Session
  }
  'GET settings': {
    response: SettingsDocument
  }
  'PUT settings': {
    body: SettingsDocument
    response: SettingsDocument
  }
  'POST tool-listings': {
    body: ToolListingRequest
    response: ToolListing
  }
}
