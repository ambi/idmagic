import { useState } from 'react'
import { AuthenticationAPIError, discoverMcpTools } from '../../api'
import { Button } from '../../components/ui/button'
import type { DiscoveredTool, McpToolDiscoveryResult, ToolChanges } from '../../types'
import { type Dictionary, type FormState, parseScopes, TIER_SCOPES } from './mcpResourceServerForm'

// ToolDiscoveryPanel は公開された MCP サーバーから PRM と一覧を取得する操作と結果を示す (REQ-OAUTH2-095)。
// メタデータのスコープも取得したツールも、選ぶまで登録や規則へ加えない。マネージド型では、ツールを注釈から
// 提案した変更度とともに編集中の規則へ加えられる (REQ-OAUTH2-123)。保存するまで何も変えない。
export function ToolDiscoveryPanel({
  csrfToken,
  gatewayID,
  path,
  managed,
  form,
  onChange,
  t,
}: {
  csrfToken: string
  gatewayID: string
  path: string
  managed: boolean
  form: FormState
  onChange: (next: FormState) => void
  t: Dictionary
}) {
  const [result, setResult] = useState<McpToolDiscoveryResult | null>(null)
  const [running, setRunning] = useState(false)
  const [error, setError] = useState('')

  async function discover() {
    setRunning(true)
    setError('')
    try {
      const discovered = await discoverMcpTools(csrfToken, gatewayID, path)
      setResult(discovered)
    } catch (cause) {
      const limited = cause instanceof AuthenticationAPIError && cause.code === 'rate_limited'
      setError(limited ? t.discoverRateLimited : t.discoverFailed)
    } finally {
      setRunning(false)
    }
  }

  const metadataMessage = result
    ? {
        found: t.discoverMetadataFound,
        not_found: t.discoverMetadataNotFound,
        invalid: t.discoverMetadataInvalid,
        resource_mismatch: t.discoverMetadataResourceMismatch,
        unreachable: t.discoverMetadataUnreachable,
      }[result.metadata.status]
    : ''
  const toolsMessage = result
    ? {
        fetched: t.discoverToolsFetched.replace('{count}', String(result.tools.items?.length ?? 0)),
        skipped: t.discoverToolsSkipped,
        unauthorized: t.discoverToolsUnauthorized,
        forbidden: t.discoverToolsForbidden,
        unreachable: t.discoverToolsUnreachable,
        invalid_response: t.discoverToolsInvalid,
      }[result.tools.status]
    : ''
  const registered = new Set(parseScopes(form.scopes))
  // 段階のスコープは割当から載るので、登録の候補にしない (REQ-OAUTH2-064)。
  const candidates = (result?.metadata.scopes_supported ?? []).filter(
    (scope) => !registered.has(scope) && !TIER_SCOPES.includes(scope),
  )
  return (
    <section className="flex flex-col gap-2 md:col-span-2" aria-labelledby="tool-discovery-heading">
      <p id="tool-discovery-heading" className="text-sm font-medium">
        {t.discoverHeading}
      </p>
      <p className="text-xs leading-5 text-slate-500">{t.discoverHelp}</p>
      <div>
        <Button type="button" variant="outline" disabled={running} onClick={discover}>
          {running ? t.discoverRunning : t.discoverFetch}
        </Button>
      </div>
      {error ? <p className="text-sm text-red-700">{error}</p> : null}
      {result ? (
        <div className="flex flex-col gap-2 rounded-md border p-2 text-sm">
          <p>{metadataMessage}</p>
          {result.metadata.authorization_servers ? (
            <p className="text-xs text-slate-600">
              {t.discoverAuthorizationServers.replace(
                '{servers}',
                result.metadata.authorization_servers.join(', '),
              )}
            </p>
          ) : null}
          {result.metadata.status === 'found' && !result.metadata.issuer_trusted ? (
            <p className="text-amber-800">{t.discoverIssuerNotTrusted}</p>
          ) : null}
          {candidates.length > 0 ? (
            <div className="flex flex-col gap-1">
              <p className="text-xs text-slate-600">{t.discoverScopeSource}</p>
              <ul className="flex flex-wrap gap-2">
                {candidates.map((scope) => (
                  <li key={scope} className="flex items-center gap-2 rounded-md border p-1">
                    <code className="text-xs">{scope}</code>
                    <Button
                      type="button"
                      variant="outline"
                      aria-label={`${t.discoverAddScope} ${scope}`}
                      onClick={() =>
                        onChange({ ...form, scopes: [...registered, scope].join(' ') })
                      }
                    >
                      {t.discoverAddScope}
                    </Button>
                  </li>
                ))}
              </ul>
            </div>
          ) : null}
          <p className={result.tools.status === 'fetched' ? '' : 'text-amber-800'}>
            {toolsMessage}
            {result.tools.status === 'fetched' && !result.tools.complete
              ? ` ${t.discoverToolsIncomplete}`
              : ''}
          </p>
          {result.tools.items?.length ? (
            <DiscoveredToolList
              items={result.tools.items}
              managed={managed}
              form={form}
              onChange={onChange}
              t={t}
            />
          ) : null}
          {result.tools.status === 'fetched' ? null : (
            <p className="text-xs text-slate-600">
              {t.discoverClientIDHint} <code>{result.client_id}</code>
            </p>
          )}
        </div>
      ) : null}
    </section>
  )
}

// DiscoveredToolList は取得したツールと、注釈から提案した変更度を示す。注釈は MCP サーバーの自己申告なので、
// 提案は規則の初期値にだけ使い、保存する前に管理者が確かめる (REQ-OAUTH2-095、REQ-OAUTH2-123)。
function DiscoveredToolList({
  items,
  managed,
  form,
  onChange,
  t,
}: {
  items: DiscoveredTool[]
  managed: boolean
  form: FormState
  onChange: (next: FormState) => void
  t: Dictionary
}) {
  const impactLabel: Record<ToolChanges, string> = {
    none: t.toolImpactNone,
    reversible: t.toolImpactReversible,
    irreversible: t.toolImpactIrreversible,
  }
  return (
    <div className="flex flex-col gap-1">
      <p className="text-xs text-slate-600">
        {managed ? t.discoverToolsManagedHelp : t.discoverToolsSelfHostedHelp}
      </p>
      <ul className="flex flex-col gap-2">
        {items.map((tool) => (
          <li
            key={tool.name}
            className="flex flex-wrap items-center justify-between gap-2 rounded-md border p-2"
          >
            <span className="flex flex-col">
              <span className="text-sm font-medium">{tool.title || tool.name}</span>
              <code className="text-xs text-slate-600">{tool.name}</code>
              <span className="text-xs text-slate-600">
                {t.discoverSuggestedImpact.replace('{impact}', impactLabel[tool.suggested_impact])}
              </span>
            </span>
            {managed ? (
              Object.hasOwn(form.gatewayRules, tool.name) ? (
                <span className="text-xs text-slate-600">{t.discoverToolInRules}</span>
              ) : (
                <Button
                  type="button"
                  variant="outline"
                  aria-label={`${t.discoverAddTool} ${tool.name}`}
                  onClick={() =>
                    onChange({
                      ...form,
                      gatewayRules: {
                        ...form.gatewayRules,
                        [tool.name]: { impact: tool.suggested_impact },
                      },
                    })
                  }
                >
                  {t.discoverAddTool}
                </Button>
              )
            ) : null}
          </li>
        ))}
      </ul>
    </div>
  )
}
