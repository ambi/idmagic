import {
  type FormValidation,
  formSchema,
  integerInRange,
  optionalList,
  requiredList,
  requiredText,
  requiredUrl,
  rule,
  text,
  when,
} from '../../lib/form'
import { LENGTH } from '../../lib/lengthLimits'
import { MCP_TIER_SCOPES } from '../../lib/mcpAccess'
import type {
  GatewayToolRule,
  McpGatewayUpstream,
  McpResourceServer,
  ResourceAccessRule,
} from '../../types'
import { accessRuleProblems, hasProblems } from './accessRuleProblems'
import type { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { operationRuleProblems } from './operationRuleProblems'

export type Dictionary = (typeof adminMcpResourceServersDictionary)['en']

export type FormState = {
  scopeHints: NonNullable<McpResourceServer['scope_hints']>
  // connection は接続方法で、登録のときだけ選ぶ (REQ-OAUTH2-140)。
  connection: 'direct' | 'relay'
  // path は中継の公開 URL を決める公開パスである。
  path: string
  upstreamURL: string
  upstreamAuthentication: 'token_exchange' | 'upstream_oauth'
  connectorId: string
  allowedOrigins: string
  rest?: NonNullable<McpGatewayUpstream['rest']>
  gatewayRules: Record<string, GatewayToolRule>
  gatewayRulesVersion?: string
  resource: string
  name: string
  accessTokenTTLSeconds: string
  dpopRequired: boolean
  scopes: string
  accessRules: ResourceAccessRule[]
  state: McpResourceServer['state']
  // downstreamResource と downstreamScopes は、セルフホスト型が交換で得るトークンの宛先である (REQ-OAUTH2-117)。
  downstreamResource: string
  downstreamScopes: string
}

// TIER_SCOPES はトークンに載る段階のスコープで、登録のスコープには入れられない (REQ-OAUTH2-064)。
export const TIER_SCOPES = MCP_TIER_SCOPES.use_all

// GATEWAY_PATH は oauth2/domain の公開パスの形と同じである。
const GATEWAY_PATH = /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/

export const emptyForm: FormState = {
  scopeHints: {},
  connection: 'direct',
  path: '',
  upstreamURL: '',
  upstreamAuthentication: 'token_exchange',
  connectorId: '',
  allowedOrigins: '',
  gatewayRules: {},
  resource: '',
  name: '',
  accessTokenTTLSeconds: '600',
  dpopRequired: true,
  scopes: '',
  accessRules: [],
  state: 'active',
  downstreamResource: '',
  downstreamScopes: '',
}

export function toForm(resourceServer: McpResourceServer): FormState {
  return {
    ...emptyForm,
    scopeHints: resourceServer.scope_hints ?? {},
    resource: resourceServer.resource,
    name: resourceServer.name,
    accessTokenTTLSeconds: String(resourceServer.access_token_ttl_seconds ?? 600),
    dpopRequired: resourceServer.dpop_bound_access_tokens_required ?? true,
    scopes: resourceServer.scopes.join(' '),
    accessRules: resourceServer.access_rules ?? [],
    state: resourceServer.state,
  }
}

export function parseScopes(scopes: string): string[] {
  return scopes.split(/[\s,]+/).filter(Boolean)
}

/** 画面が示す欄の集まり。示さない欄は検査も送信もしない。 */
export type FormFields = {
  resource?: boolean
  path?: boolean
  upstream?: boolean
  connector?: boolean
  rest?: boolean
  downstream?: boolean
}

// 規則は oauth2/domain の接続先と Gateway の検証に従う。resource は RFC 8707 のリソース指示子
// （フラグメントのない絶対 URI）、名前は表示名の上限を守る。
export function resourceServerSchema(t: Dictionary, fields: FormFields, registeredScopes: string) {
  return formSchema({
    resource: when(!!fields.resource, requiredUrl({ noFragment: true })),
    path: when(
      !!fields.path,
      rule(requiredText(), (value) =>
        GATEWAY_PATH.test(value) ? undefined : { kind: 'message', text: t.publicPathInvalid },
      ),
    ),
    // 宛先は入力したときだけ検証し、サーバーと同じ制約を送信前に示す (REQ-OAUTH2-117)。
    downstreamResource: when(!!fields.downstream, requiredUrl({ https: true, noFragment: true })),
    downstreamScopes: when(
      !!fields.downstream,
      rule(requiredList(parseScopes), (scopes) =>
        scopes.some((scope) => scope === 'offline_access' || scope.startsWith('account:'))
          ? { kind: 'message', text: t.downstreamScopesReserved }
          : undefined,
      ),
    ),
    upstreamURL: when(!!fields.upstream, requiredUrl({ https: true, noFragment: true })),
    connectorId: when(!!fields.connector, requiredText()),
    name: requiredText(LENGTH.displayName),
    accessTokenTTLSeconds: integerInRange(60, 600, { required: true }),
    // Gateway が執行する構成ではスコープを入れなくてよい。段階のスコープはトークンにだけ載る。
    scopes: rule(optionalList(parseScopes), (scopes) =>
      scopes.some((scope) => TIER_SCOPES.includes(scope))
        ? { kind: 'message', text: t.scopesTierReserved }
        : undefined,
    ),
    accessRules: rule(text(), (value) => {
      const problems = operationRuleProblems(
        JSON.parse(value) as ResourceAccessRule[],
        parseScopes(registeredScopes),
      )
      if (problems.some((row) => Object.keys(row).length > 0)) {
        return { kind: 'message', text: t.accessRulesRowsInvalid }
      }
    }),
    rest: when(
      !!fields.rest,
      rule(text(), (value) => {
        const { rest, rules } = JSON.parse(value) as Pick<FormState, 'rest'> & {
          rules: FormState['gatewayRules']
        }
        const tools = rest?.tools ?? []
        if (
          tools.length === 0 ||
          tools.some((tool) => !tool.name || !tool.description || !rules[tool.name]?.impact)
        ) {
          return { kind: 'message', text: t.restIncomplete }
        }
      }),
    ),
    gatewayRules: when(
      !!fields.upstream,
      rule(text(), (value) => {
        const rules = JSON.parse(value) as Record<string, GatewayToolRule>
        if (Object.values(rules).some((toolRule) => hasProblems(accessRuleProblems(toolRule)))) {
          return { kind: 'message', text: t.accessRulesRowsInvalid }
        }
      }),
    ),
  })
}

export type ResourceServerValidation = FormValidation<ReturnType<typeof resourceServerSchema>>

/** 検証へ渡す値。行で編集する規則は、検証の欄が文字列なので JSON にして渡す。 */
export function formValues(form: FormState) {
  return {
    resource: form.resource,
    path: form.path,
    name: form.name,
    accessTokenTTLSeconds: form.accessTokenTTLSeconds,
    scopes: form.scopes,
    accessRules: JSON.stringify(form.accessRules),
    rest: JSON.stringify({ rest: form.rest, rules: form.gatewayRules }),
    gatewayRules: JSON.stringify(form.gatewayRules),
    upstreamURL: form.upstreamURL,
    connectorId: form.connectorId,
    downstreamResource: form.downstreamResource,
    downstreamScopes: form.downstreamScopes,
  }
}

/** 登録したスコープだけの影響を送る。消したスコープの入力は捨てる。 */
export function scopeHintsInput(form: FormState, scopes: string[]) {
  return Object.fromEntries(
    scopes.flatMap((scope) => (form.scopeHints[scope] ? [[scope, form.scopeHints[scope]]] : [])),
  )
}

/** IdMagic が転送する上流の設定。接続先の登録と、ゲートウェイの上流の編集で同じ形を送る。 */
export function relayedUpstreamInput(form: FormState) {
  return {
    upstream_url: form.upstreamURL.trim(),
    authentication: form.upstreamAuthentication,
    ...(form.upstreamAuthentication === 'upstream_oauth'
      ? { connector_id: form.connectorId.trim() }
      : {}),
    ...(form.rest ? { rest: form.rest } : {}),
    allowed_origins: form.allowedOrigins.split(/\s+/).filter(Boolean),
    gateway_rules: { tools: form.gatewayRules },
  }
}

// usesDownstream は、セルフホスト型の上流で宛先を入力しているかを返す。
export function usesDownstream(form: FormState): boolean {
  return form.downstreamResource.trim() !== '' || form.downstreamScopes.trim() !== ''
}
