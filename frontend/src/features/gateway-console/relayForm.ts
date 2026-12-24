import type { UpstreamOAuthConnectorCreateInput, UpstreamOAuthConnector } from '../../types'
import type { GatewayToolRule, McpGatewayUpstream } from '../../types'
import {
  type FieldSchema,
  formSchema,
  optionalUrl,
  requiredSecret,
  requiredText,
  requiredUrl,
  rule,
  scopeText,
  text,
  when,
} from '../../lib/form'
import type { FormValidation } from '../../lib/form'
import { LENGTH } from '../../lib/lengthLimits'
import { accessRuleProblems, hasProblems } from './accessRuleProblems'
import type { gatewayConsoleDictionary } from './gatewayConsole.i18n'
import { type ServiceTemplate, serviceTemplates } from './serviceTemplates'

export type Dictionary = (typeof gatewayConsoleDictionary)['en']

export type ToolRules = Record<string, GatewayToolRule>

// ConnectorForm は、中継先が使う外部サービスの OAuth の設定の入力である。
export type ConnectorForm = {
  authorizationEndpoint: string
  tokenEndpoint: string
  revocationEndpoint: string
  authMethod: UpstreamOAuthConnector['token_endpoint_auth_method']
  clientId: string
  clientSecret: string
  scopes: string
}

export type RelayForm = {
  name: string
  // path は公開 URL を決める公開パスで、保存した後は変えられない。
  path: string
  upstreamURL: string
  authentication: NonNullable<McpGatewayUpstream['authentication']>
  // service は外部サービスの選択で、登録済みのコネクタ (id:)、テンプレート (template:)、カスタムのどれかである。
  service: string
  connector: ConnectorForm
  rest?: NonNullable<McpGatewayUpstream['rest']>
  rules: ToolRules
}

export const CUSTOM_SERVICE = 'custom'
export const connectorService = (id: string) => `id:${id}`
export const templateService = (key: ServiceTemplate['key']) => `template:${key}`

export function selectedConnectorID(form: RelayForm): string | undefined {
  return form.service.startsWith('id:') ? form.service.slice('id:'.length) : undefined
}

export function selectedTemplate(service: string): ServiceTemplate | undefined {
  return serviceTemplates.find((item) => templateService(item.key) === service)
}

export const emptyConnector: ConnectorForm = {
  authorizationEndpoint: '',
  tokenEndpoint: '',
  revocationEndpoint: '',
  authMethod: 'client_secret_basic',
  clientId: '',
  clientSecret: '',
  scopes: '',
}

export const emptyRelayForm: RelayForm = {
  name: '',
  path: '',
  upstreamURL: '',
  authentication: 'token_exchange',
  service: '',
  connector: emptyConnector,
  rules: {},
}

// chooseService は選んだテンプレートの初期値を入れる。カスタムへ移るときは入力した値を残す (REQ-UPSTREAMOAUTH-019)。
export function chooseService(form: RelayForm, service: string): RelayForm {
  const template = selectedTemplate(service)
  if (!template) return { ...form, service }
  return {
    ...form,
    service,
    connector: {
      ...form.connector,
      authorizationEndpoint: template.authorization_endpoint,
      tokenEndpoint: template.token_endpoint,
      revocationEndpoint: template.revocation_endpoint,
      authMethod: template.token_endpoint_auth_method,
      scopes: template.allowed_scopes,
    },
  }
}

// PUBLIC_PATH は oauth2/domain の公開パスの形と同じである。
const PUBLIC_PATH = /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/

export function publicPath(t: Dictionary): FieldSchema<string> {
  return rule(requiredText(), (value) =>
    PUBLIC_PATH.test(value) ? undefined : { kind: 'message', text: t.publicPathInvalid },
  )
}

// 規則は oauth2/domain の Gateway の上流と upstreamoauth/domain のコネクタの検証に従う。
export function relaySchema(t: Dictionary, form: RelayForm, connectorRequired: boolean) {
  const oauth = form.authentication === 'upstream_oauth'
  const registered = selectedConnectorID(form) !== undefined
  const creates = oauth && form.service !== '' && !registered
  const custom = oauth && form.service === CUSTOM_SERVICE
  return formSchema({
    name: requiredText(LENGTH.displayName),
    path: publicPath(t),
    upstreamURL: requiredUrl({ https: true, noFragment: true }),
    service: when(oauth, requiredText()),
    authorizationEndpoint: when(custom, requiredUrl({ https: true })),
    tokenEndpoint: when(custom, requiredUrl({ https: true })),
    revocationEndpoint: when(custom, optionalUrl({ https: true })),
    clientId: when(creates || connectorRequired, requiredText()),
    clientSecret: when(creates, requiredSecret()),
    scopes: when(creates || connectorRequired, scopeText()),
    rest: when(
      form.rest !== undefined,
      rule(text(), () =>
        restComplete(form) ? undefined : { kind: 'message', text: t.restIncomplete },
      ),
    ),
    rules: rule(text(), () =>
      Object.values(form.rules).some((item) => hasProblems(accessRuleProblems(item)))
        ? { kind: 'message', text: t.rulesInvalid }
        : undefined,
    ),
  })
}

function restComplete({ rest, rules }: RelayForm): boolean {
  const tools = rest?.tools ?? []
  return (
    tools.length > 0 &&
    tools.every((tool) => tool.name && tool.description && rules[tool.name]?.impact)
  )
}

export type RelayValidation = FormValidation<ReturnType<typeof relaySchema>>

/** 検証へ渡す値。ツールの行は relaySchema が form から直接検査するので、欄の値を渡さない。 */
export function relayValues(form: RelayForm) {
  const { authMethod: _authMethod, ...connector } = form.connector
  return {
    name: form.name,
    path: form.path,
    upstreamURL: form.upstreamURL,
    service: form.service,
    ...connector,
    rest: '',
    rules: '',
  }
}

export const splitScopes = (value: string) => value.split(/\s+/).filter(Boolean)

/** 上流の保存の入力。saved の、画面で編集しない項目は保存済みの値を引き継ぐ。 */
export function upstreamInput(
  form: RelayForm,
  saved?: McpGatewayUpstream,
): Omit<McpGatewayUpstream, 'resource_server_id' | 'downstream'> {
  const connectorID = selectedConnectorID(form)
  return {
    path: form.path.trim(),
    upstream_url: form.upstreamURL.trim(),
    authentication: form.authentication,
    ...(form.authentication === 'upstream_oauth' && connectorID
      ? { connector_id: connectorID }
      : {}),
    ...(form.rest ? { rest: form.rest } : {}),
    ...(saved?.allowed_origins?.length ? { allowed_origins: saved.allowed_origins } : {}),
    gateway_rules: { tools: form.rules },
  }
}

/** 中継と同時に登録する外部サービス。登録済みのコネクタを選んだときと、OAuth を使わないときは undefined を返す。 */
export function connectorInput(
  form: RelayForm,
  connectors: UpstreamOAuthConnector[],
): UpstreamOAuthConnectorCreateInput | undefined {
  if (form.authentication !== 'upstream_oauth' || selectedConnectorID(form)) return undefined
  const { connector } = form
  const server = form.name.trim()
  const template = selectedTemplate(form.service)?.name
  // 外部サービスの名前はテナントで重複できないので、二つ目からは MCP サーバーの名前を添える。
  const name = !template
    ? server
    : connectors.some((item) => item.name === template)
      ? `${template} (${server})`
      : template
  return {
    name,
    authorization_endpoint: connector.authorizationEndpoint.trim(),
    token_endpoint: connector.tokenEndpoint.trim(),
    ...(connector.revocationEndpoint.trim()
      ? { revocation_endpoint: connector.revocationEndpoint.trim() }
      : {}),
    client_id: connector.clientId.trim(),
    token_endpoint_auth_method: connector.authMethod,
    client_secret: connector.clientSecret,
    allowed_scopes: splitScopes(connector.scopes),
  }
}
