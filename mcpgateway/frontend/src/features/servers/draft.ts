// MCP サーバーの編集中の値と、保存する設定との変換である。
import type {
  Aggregation,
  Features,
  LimitUnit,
  ListedTool,
  Settings,
  ToolRule,
  Upstream,
} from '../../api'
import type { Translate } from '../../lib/i18n'
import { words } from '../../lib/utils'
import type { Operation } from './openapi'

export type LimitDraft = {
  /** key は、行を取り除いても残りの行の入力を保つための識別子である。 */
  key: string
  calls: string
  seconds: string
  by: LimitUnit[]
}

/** PolicyDraft は一つのツールのポリシーである。何も設定しなければ保存しない。 */
export type PolicyDraft = {
  tool: ListedTool
  /** scopes は選んだスコープで、MCP サーバーのスコープから消えたものも、書き直しに備えて残す。 */
  scopes: string[]
  denyWhen: string
  requireApproval: boolean
  requireApprovalWhen: string
  limits: LimitDraft[]
}

export type ServerDraft = {
  kind: 'mcp' | 'rest'
  path: string
  upstream: string
  scopes: string
  audience: string
  connectorID: string
  downstreamResource: string
  policies: PolicyDraft[]
  openapi: string
  operations: Operation[]
}

export const newLimit = (): LimitDraft => ({
  key: crypto.randomUUID(),
  calls: '10',
  seconds: '60',
  by: [],
})

export const newPolicy = (tool: ListedTool, rule: ToolRule = {}): PolicyDraft => ({
  tool,
  scopes: rule.scopes ?? [],
  denyWhen: rule.deny_when ?? '',
  requireApproval: rule.require_approval ?? false,
  requireApprovalWhen: rule.require_approval_when ?? '',
  limits: (rule.limits ?? []).map((limit) => ({
    ...newLimit(),
    calls: String(limit.max_requests),
    seconds: String(limit.window_seconds),
    by: limit.by ?? [],
  })),
})

export const toDraft = (server?: Upstream): ServerDraft => ({
  kind: server?.rest ? 'rest' : 'mcp',
  path: server?.path ?? '',
  upstream: server?.upstream ?? '',
  scopes: (server?.scopes ?? []).join(' '),
  audience: server?.audience ?? '',
  connectorID: server?.connector_id ?? '',
  downstreamResource: server?.downstream_resource ?? '',
  policies: Object.entries(server?.tools ?? {}).map(([name, rule]) => newPolicy({ name }, rule)),
  openapi: server?.rest?.openapi ?? '',
  operations: (server?.rest?.tools ?? []).map((tool) => ({ ...tool, selected: true })),
})

export const declaredScopes = (draft: ServerDraft): string[] => [...new Set(words(draft.scopes))]

export const selectedTools = (operations: Operation[]) =>
  operations
    .filter((operation) => operation.selected)
    .map(({ operation_id, name, description }) => ({
      operation_id,
      name: name.trim(),
      description: description.trim(),
    }))

function toRule(policy: PolicyDraft, declared: string[], features: Features): ToolRule {
  const scopes = policy.scopes.filter((scope) => declared.includes(scope))
  const denyWhen = policy.denyWhen.trim()
  const requireApprovalWhen = policy.requireApprovalWhen.trim()
  const limits = policy.limits.map((limit) => {
    const by = limit.by.filter((unit) => unit === 'user' || features.agent)
    return {
      ...(by.length > 0 && { by }),
      max_requests: Number(limit.calls),
      window_seconds: Number(limit.seconds),
    }
  })
  return {
    ...(scopes.length > 0 && { scopes }),
    ...(denyWhen && { deny_when: denyWhen }),
    ...(features.approval && policy.requireApproval && { require_approval: true }),
    ...(features.approval && requireApprovalWhen && { require_approval_when: requireApprovalWhen }),
    ...(limits.length > 0 && { limits }),
  }
}

/** toServer は、入力を保存する設定にする。REST API に要る値が足りなければ、理由を投げる。 */
export function toServer(draft: ServerDraft, features: Features, t: Translate): Upstream {
  const audience = draft.audience.trim()
  const downstreamResource = draft.downstreamResource.trim()
  const declared = declaredScopes(draft)
  const tools = Object.fromEntries(
    draft.policies
      .map((policy) => [policy.tool.name, toRule(policy, declared, features)] as const)
      .filter(([, rule]) => Object.keys(rule).length > 0),
  )
  const server: Upstream = {
    path: draft.path.trim(),
    upstream: draft.upstream.trim(),
    scopes: words(draft.scopes),
    ...(audience && { audience }),
    ...(draft.connectorID && { connector_id: draft.connectorID }),
    ...(downstreamResource && { downstream_resource: downstreamResource }),
    ...(Object.keys(tools).length > 0 && { tools }),
  }
  return draft.kind === 'rest' ? { ...server, rest: toREST(draft, features, t) } : server
}

function toREST(
  draft: ServerDraft,
  features: Features,
  t: Translate,
): NonNullable<Upstream['rest']> {
  if (!draft.openapi.trim())
    throw new Error(t('Choose an OpenAPI file.', 'OpenAPI のファイルを選んでください。'))
  const tools = selectedTools(draft.operations)
  if (tools.length === 0)
    throw new Error(
      t('Choose at least one operation.', 'ツールとして公開する操作を一つ以上選んでください。'),
    )
  if (Boolean(draft.connectorID) === Boolean(draft.downstreamResource.trim()))
    throw new Error(
      features.downstream
        ? t(
            'A REST API needs either an OAuth client or an audience after token exchange.',
            'REST API には、OAuth クライアントか、トークン交換後のオーディエンスの、どちらか一方が必要です。',
          )
        : t('A REST API needs an OAuth client.', 'REST API には OAuth クライアントが必要です。'),
    )
  return { openapi: draft.openapi, tools }
}

/** placeServer は、current を next に置き換えるか、current がなければ加える。名前を変えたら、仮想 MCP サーバーの参照も変える。 */
export function placeServer(
  settings: Settings,
  current: Upstream | undefined,
  next: Upstream,
): Settings {
  if (!current) return { ...settings, upstreams: [...settings.upstreams, next] }
  const rename = (aggregation: Aggregation): Aggregation => ({
    ...aggregation,
    members: aggregation.members.map((member) =>
      member.upstream_path === current.path ? { ...member, upstream_path: next.path } : member,
    ),
  })
  return {
    upstreams: settings.upstreams.map((server) => (server === current ? next : server)),
    aggregations: settings.aggregations.map(rename),
  }
}
