import { useState } from 'react'
import { tenantURL } from '../../api'
import { RELATION_TUPLE_LIST_LIMIT } from '../../api/admin'
import { AdminShell } from '../../components/AdminShell'
import { CopyableValue } from '../../components/CopyableValue'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { SearchableSelect } from '../../components/ui/combobox'
import { Label } from '../../components/ui/label'
import { CLAUDE_CODE_METADATA_URL, claudeCodeCommand } from '../../lib/claudeCode'
import { useDictionary } from '../../lib/i18n'
import { stageTools } from '../../lib/mcpAccess'
import type { AdminAgent, McpResourceServer, RelationTuple } from '../../types'
import { StageAssignmentPanel } from '../mcp-assignments/StageAssignmentPanel'
import { useStageAssignments } from '../mcp-assignments/useStageAssignments'
import { agentResourcesDictionary } from './agentResources.i18n'

// AdminAgentResourcesPage は、Agent に直接付けた MCP サーバーの割当を示し、その場で追加、変更、
// 取り消しする (REQ-IDMANAGEMENT-120)。書き方は MCP サーバーの画面と同じである。
export function AdminAgentResourcesPage({
  csrfToken,
  actorUsername,
  agent,
  resourceServers,
  tuples,
}: {
  csrfToken: string
  actorUsername?: string
  agent: AdminAgent
  resourceServers: McpResourceServer[]
  tuples: RelationTuple[]
}) {
  const t = useDictionary(agentResourcesDictionary)
  const { busy, apply, assignmentsOf } = useStageAssignments(csrfToken, tuples)
  const [serverID, setServerID] = useState('')
  const subject = { type: 'agent' as const, id: agent.id }

  const granted = resourceServers.flatMap((server) =>
    assignmentsOf(server.id)
      .filter((item) => item.subject.type === 'agent' && item.subject.id === agent.id)
      .map((item) => ({ server, stage: item.stage })),
  )
  const grantedIDs = new Set(granted.map(({ server }) => server.id))
  const candidates = resourceServers.filter(
    (server) => server.state === 'active' && !grantedIDs.has(server.id),
  )
  const chosen = candidates.find((server) => server.id === serverID)
  const usable = granted.filter(({ server }) => server.state === 'active')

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
        <StageAssignmentPanel
          id="agent-servers"
          leadingColumns={[t.server]}
          trailingColumns={[t.tools]}
          rows={granted.map(({ server, stage }) => ({
            key: server.id,
            name: server.name,
            stage,
            leading: [
              <>
                <a
                  className="underline"
                  href={tenantURL(`/admin/mcp-resource-servers/${encodeURIComponent(server.id)}`)}
                >
                  {server.name}
                </a>
                {server.state !== 'active' ? ` (${t.disabled})` : ''}
              </>,
            ],
            trailing: [
              server.hosting
                ? stageTools(server, stage)
                    .map((tool) => tool.name)
                    .join(', ') || t.noTools
                : t.toolsInGateway,
            ],
          }))}
          emptyNotice={t.noAccess}
          truncated={tuples.length >= RELATION_TUPLE_LIST_LIMIT}
          busy={busy}
          onApply={(id, next) => apply(id, subject, next)}
          addHeading={t.addHeading}
          addTarget={chosen ? { key: chosen.id, name: chosen.name } : undefined}
          onAdded={() => setServerID('')}
          addFields={
            <div className="space-y-1 sm:col-span-2">
              <Label htmlFor="agent-servers-server">{t.server}</Label>
              <SearchableSelect
                id="agent-servers-server"
                aria-label={t.server}
                value={serverID}
                disabled={busy}
                onValueChange={setServerID}
                options={candidates.map((server) => ({ value: server.id, label: server.name }))}
              />
            </div>
          }
        />
        <a className="text-sm underline" href={tenantURL('/admin/mcp-resource-servers')}>
          {t.setup}
        </a>
      </Card>
      {agent.client_ids.includes(CLAUDE_CODE_METADATA_URL) && usable.length > 0 ? (
        <Card className="mt-6 space-y-3 p-6">
          <h2 className="font-semibold">{t.claudeCodeHeading}</h2>
          <p className="text-sm text-slate-600">{t.claudeCodeHelp}</p>
          {usable.map(({ server }) => (
            <CopyableValue
              key={server.id}
              value={claudeCodeCommand(server)}
              copyLabel={t.copyCommand.replace('{name}', server.name)}
            />
          ))}
        </Card>
      ) : null}
    </AdminShell>
  )
}
