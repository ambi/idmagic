import { useState } from 'react'
import { tenantURL } from '../../api'
import type { WagProvider } from '../../api/wag'
import { AdminShell } from '../../components/AdminShell'
import { CopyableValue } from '../../components/CopyableValue'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { useDictionary } from '../../lib/i18n'
import { MCP_STAGES, MCP_TIER_SCOPES, stageTools } from '../../lib/mcpAccess'
import type {
  AdminAgent,
  AdminApplication,
  AdminGroup,
  AdminUser,
  McpResourceServer,
  RelationTuple,
} from '../../types'
import { adminMcpResourceServerDetailDictionary } from './AdminMcpResourceServerDetailPage.i18n'
import { McpAiApplications } from './McpAiApplications'
import { McpExecutionCheck } from './McpExecutionCheck'
import { McpStageAssignments, stageLabel } from './McpStageAssignments'

// AdminMcpResourceServerDetailPage は、社員の AI アプリから接続先を使うための許可を一か所に集める。
// AI アプリの許可 (REQ-OAUTH2-121)、主体への段階の割当 (REQ-OAUTH2-119)、実行できるかの確認
// (REQ-OAUTH2-120)、接続の手順を同じ画面に置く。
export function AdminMcpResourceServerDetailPage({
  csrfToken,
  actorUsername,
  server: initialServer,
  applications: initialApplications,
  tuples,
  truncated,
  users,
  groups,
  agents,
  wagProviders,
}: {
  csrfToken: string
  actorUsername?: string
  server: McpResourceServer
  applications: AdminApplication[]
  tuples: RelationTuple[]
  truncated: boolean
  users: AdminUser[]
  groups: AdminGroup[]
  agents: AdminAgent[]
  // null は WAG 発行ポリシーを取得できなかったことを表す。
  wagProviders?: WagProvider[] | null
}) {
  const t = useDictionary(adminMcpResourceServerDetailDictionary)
  const stageChanges = {
    use_read: t.stageChangesRead,
    use_reversible: t.stageChangesReversible,
    use_all: t.stageChangesAll,
  }
  const [server, setServer] = useState(initialServer)
  const [applications, setApplications] = useState(initialApplications)

  return (
    <AdminShell
      active="mcp-resource-servers"
      actorUsername={actorUsername}
      title={server.name}
      description={t.pageDescription}
      actions={
        <div className="flex gap-2">
          <Button
            variant="outline"
            nativeButton={false}
            render={<a href={tenantURL('/admin/mcp-resource-servers')} />}
          >
            {t.backToList}
          </Button>
          <Button
            variant="outline"
            nativeButton={false}
            render={
              <a
                href={tenantURL(
                  `/admin/mcp-resource-servers/${encodeURIComponent(server.id)}/edit`,
                )}
              />
            }
          >
            {t.edit}
          </Button>
        </div>
      }
    >
      <div className="space-y-5">
        {server.state !== 'active' ? <Alert variant="destructive">{t.disabledNotice}</Alert> : null}
        <Card className="space-y-2 p-6">
          <h2 className="text-lg font-semibold">{t.connectionURL}</h2>
          {/* マネージド型の resource は公開 URL、セルフホスト型の resource は Gateway を公開する URL である。 */}
          <CopyableValue
            id="connection-url"
            value={server.resource}
            copyLabel={t.copyConnectionURL}
          />
          <p className="text-sm font-medium">
            {t.accessTokenLifetime.replace(
              '{seconds}',
              String(server.access_token_ttl_seconds ?? 600),
            )}
          </p>
          <p className="text-sm text-slate-600">{t.accessTokenLifetimeHelp}</p>
          {server.gateway_id && (
            <a
              className="text-sm underline"
              href={tenantURL(`/admin/mcp-gateways/${server.gateway_id}`)}
            >
              {t.gatewayName} / {server.gateway_path}
            </a>
          )}
        </Card>
        <Card className="p-6">
          <McpAiApplications
            csrfToken={csrfToken}
            server={server}
            applications={applications}
            onChange={(next, nextApplications) => {
              setServer({ ...server, ...next })
              setApplications(nextApplications)
            }}
          />
        </Card>
        <Card className="space-y-3 p-6">
          <h2 className="text-lg font-semibold">{t.stagesHeading}</h2>
          <p className="text-sm text-slate-600">{t.stagesHelp}</p>
          <dl className="grid gap-3 sm:grid-cols-3">
            {MCP_STAGES.map((stage) => {
              const tools = stageTools(server, stage)
              return (
                <div key={stage} className="flex flex-col gap-1 rounded-md border p-3 text-sm">
                  <dt className="font-medium">{stageLabel(t, stage)}</dt>
                  <dd className="font-mono text-xs">{MCP_TIER_SCOPES[stage].join(' ')}</dd>
                  <dd className="text-slate-600">{stageChanges[stage]}</dd>
                  {/* ツール名はマネージド型の規則にだけある。セルフホスト型の規則は Gateway の設定にある (REQ-OAUTH2-119)。 */}
                  {server.hosting ? (
                    <dd>
                      {tools.length === 0 ? (
                        <span className="text-slate-600">{t.stageNoTools}</span>
                      ) : (
                        <ul className="list-disc pl-5">
                          {tools.map((tool) => (
                            <li key={tool.name}>
                              <code>{tool.name}</code>
                              {tool.impact ? null : ` ${t.stageUnclassified}`}
                            </li>
                          ))}
                        </ul>
                      )}
                    </dd>
                  ) : null}
                </div>
              )
            })}
          </dl>
          {server.hosting ? null : (
            <p className="text-sm text-slate-600">
              {server.gateway_hosting === 'self_hosted' ? t.stagesSelfHosted : t.stagesExternal}
            </p>
          )}
        </Card>
        <Card className="p-6">
          <McpStageAssignments
            csrfToken={csrfToken}
            server={server}
            tuples={tuples}
            truncated={truncated}
            users={users}
            groups={groups}
            agents={agents}
            wagProviders={wagProviders}
          />
        </Card>
        <Card className="p-6">
          <McpExecutionCheck csrfToken={csrfToken} serverID={server.id} agents={agents} />
        </Card>
      </div>
    </AdminShell>
  )
}
