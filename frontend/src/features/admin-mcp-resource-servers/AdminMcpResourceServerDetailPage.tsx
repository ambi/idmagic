import { tenantURL } from '../../api'
import type { WagProvider } from '../../api/wag'
import { AdminShell } from '../../components/AdminShell'
import { CopyableValue } from '../../components/CopyableValue'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { gatewayURLOf } from '../../lib/gatewayNav'
import { useDictionary } from '../../lib/i18n'
import { claudeCodeCommand } from '../../lib/claudeCode'
import { MCP_STAGES, MCP_TIER_SCOPES, stageTools } from '../../lib/mcpAccess'
import type {
  AdminAgent,
  AdminGroup,
  AdminUser,
  McpResourceServer,
  RelationTuple,
} from '../../types'
import { adminMcpResourceServerDetailDictionary } from './AdminMcpResourceServerDetailPage.i18n'
import { McpStageAssignments } from './McpStageAssignments'
import { stageLabel } from '../mcp-assignments/StageAssignmentPanel'
import { stageAssignmentsDictionary } from '../mcp-assignments/stageAssignments.i18n'

// AdminMcpResourceServerDetailPage は、MCP サーバーを使えるユーザーとエージェントの割当を分けて示し、
// URL と接続の手順を同じ画面に置く (REQ-OAUTH2-119)。
export function AdminMcpResourceServerDetailPage({
  csrfToken,
  actorUsername,
  server,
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
  tuples: RelationTuple[]
  truncated: boolean
  users: AdminUser[]
  groups: AdminGroup[]
  agents: AdminAgent[]
  // null は WAG 発行ポリシーを取得できなかったことを表す。
  wagProviders?: WagProvider[] | null
}) {
  const t = useDictionary(adminMcpResourceServerDetailDictionary)
  const stages = useDictionary(stageAssignmentsDictionary)
  const stageChanges = {
    use_read: t.stageChangesRead,
    use_reversible: t.stageChangesReversible,
    use_all: t.stageChangesAll,
  }
  const gateway = gatewayURLOf(server)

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
          {gateway ? (
            <a className="text-sm underline" href={gateway}>
              {t.openInGateway}
            </a>
          ) : null}
        </Card>
        <Card className="p-6">
          <McpStageAssignments
            audience="users"
            csrfToken={csrfToken}
            server={server}
            tuples={tuples}
            truncated={truncated}
            users={users}
            groups={groups}
          />
        </Card>
        <Card className="p-6">
          <McpStageAssignments
            audience="agents"
            csrfToken={csrfToken}
            server={server}
            tuples={tuples}
            truncated={truncated}
            groups={groups}
            agents={agents}
            wagProviders={wagProviders}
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
                  <dt className="font-medium">{stageLabel(stages, stage)}</dt>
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
        <Card className="space-y-2 p-6">
          <h2 className="text-lg font-semibold">{t.claudeCodeHeading}</h2>
          <p className="text-sm text-slate-600">{t.claudeCodeHelp}</p>
          <CopyableValue
            id="claude-code-command"
            value={claudeCodeCommand(server)}
            copyLabel={t.copyCommand}
          />
        </Card>
      </div>
    </AdminShell>
  )
}
