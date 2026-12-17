import { tenantURL } from '../../api'
import { RELATION_TUPLE_LIST_LIMIT } from '../../api/admin'
import { AdminShell } from '../../components/AdminShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { useDictionary } from '../../lib/i18n'
import { type McpStage, stageAssignments, stageTools } from '../../lib/mcpAccess'
import type { AdminAgent, McpResourceServer, RelationTuple } from '../../types'
import { agentResourcesDictionary } from './agentResources.i18n'

// AdminAgentResourcesPage は、Agent に直接付けた接続先の割当を読み取り専用で示す (REQ-IDMANAGEMENT-106)。
// 割当を変える操作は置かず、各接続先の画面 (REQ-OAUTH2-119) へ案内する。
export function AdminAgentResourcesPage({
  actorUsername,
  agent,
  resourceServers,
  tuples,
}: {
  csrfToken?: string
  actorUsername?: string
  agent: AdminAgent
  resourceServers: McpResourceServer[]
  tuples: RelationTuple[]
}) {
  const t = useDictionary(agentResourcesDictionary)
  const stageLabel: Record<McpStage, string> = {
    use_read: t.stageUseRead,
    use_reversible: t.stageUseReversible,
    use_all: t.stageUseAll,
  }
  const granted = resourceServers.flatMap((server) =>
    stageAssignments(tuples, server.id)
      .filter((item) => item.subject.type === 'agent' && item.subject.id === agent.id)
      .map((item) => ({ server, stage: item.stage })),
  )
  return (
    <AdminShell
      active="agents"
      actorUsername={actorUsername}
      title={t.title}
      description={agent.name}
      actions={
        <Button
          variant="outline"
          nativeButton={false}
          render={<a href={tenantURL(`/admin/agents/${encodeURIComponent(agent.id)}`)} />}
        >
          {t.back}
        </Button>
      }
    >
      <Card className="space-y-5 p-6">
        <p className="text-sm text-slate-600">{t.help}</p>
        {tuples.length >= RELATION_TUPLE_LIST_LIMIT ? (
          <Alert variant="destructive">{t.truncated}</Alert>
        ) : null}
        {granted.length === 0 ? (
          <p>{t.noAccess}</p>
        ) : (
          <table className="w-full text-left text-sm">
            <thead>
              <tr>
                {[t.server, t.stage, t.tools].map((label) => (
                  <th key={label} className="p-2">
                    {label}
                  </th>
                ))}
                <th />
              </tr>
            </thead>
            <tbody>
              {granted.map(({ server, stage }) => {
                const tools = stageTools(server, stage)
                return (
                  <tr key={server.id} className="border-t">
                    <td className="p-2">
                      {server.name}
                      {server.state !== 'active' ? ` (${t.disabled})` : ''}
                    </td>
                    <td className="p-2">{stageLabel[stage]}</td>
                    <td className="p-2">
                      {tools.map((rule) => rule.tool.display_name).join(', ') || t.noTools}
                    </td>
                    <td className="p-2 text-right">
                      <a
                        className="underline"
                        href={tenantURL(
                          `/admin/mcp-resource-servers/${encodeURIComponent(server.id)}`,
                        )}
                      >
                        {t.openConnection}
                      </a>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        )}
        <div className="flex gap-4 text-sm">
          <a
            className="underline"
            href={tenantURL(`/admin/authorization/access?agent=${encodeURIComponent(agent.id)}`)}
          >
            {t.advanced}
          </a>
          <a className="underline" href={tenantURL('/admin/mcp-resource-servers')}>
            {t.setup}
          </a>
          <a
            className="underline"
            href={tenantURL(`/admin/agents/${encodeURIComponent(agent.id)}/credentials`)}
          >
            {t.credentials}
          </a>
        </div>
      </Card>
    </AdminShell>
  )
}
