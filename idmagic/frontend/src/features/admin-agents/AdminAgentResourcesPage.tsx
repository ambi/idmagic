import type { AgentSummaryResponse, McpAssignment, McpResourceServerResponse } from '../../types'
import { useState } from 'react'
import { tenantURL } from '../../api'
import { RELATION_TUPLE_LIST_LIMIT } from '../../api/admin'
import { AdminShell } from '../../components/AdminShell'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { SearchableSelect } from '../../components/ui/combobox'
import { Label } from '../../components/ui/label'
import { useDictionary } from '../../lib/i18n'
import { MCP_CLIENTS } from '../../lib/mcpClients'
import { McpAssignmentPanel } from '../mcp-assignments/McpAssignmentPanel'
import { McpClientCommands } from '../mcp-assignments/McpClientCommands'
import { useMcpAssignments } from '../mcp-assignments/useMcpAssignments'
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
  agent: AgentSummaryResponse
  resourceServers: McpResourceServerResponse[]
  tuples: McpAssignment[]
}) {
  const t = useDictionary(agentResourcesDictionary)
  const { busy, apply, assignmentsOf } = useMcpAssignments(csrfToken, tuples)
  const [serverID, setServerID] = useState('')
  const subject = { type: 'agent' as const, id: agent.id }

  const granted = resourceServers.flatMap((server) =>
    assignmentsOf(server.id)
      .filter((item) => item.subject.type === 'agent' && item.subject.id === agent.id)
      .map((item) => ({ server, range: item.range })),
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
        <McpAssignmentPanel
          id="agent-servers"
          leadingColumns={[t.server]}
          rows={granted.map(({ server, range }) => ({
            key: server.id,
            name: server.name,
            range,
            scopes: server.scopes,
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
          }))}
          emptyNotice={t.noAccess}
          truncated={tuples.length >= RELATION_TUPLE_LIST_LIMIT}
          busy={busy}
          onApply={(id, next) => apply(id, subject, next)}
          addHeading={t.addHeading}
          addTarget={
            chosen ? { key: chosen.id, name: chosen.name, scopes: chosen.scopes } : undefined
          }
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
      {usable.length > 0
        ? MCP_CLIENTS.filter((client) => agent.client_ids.includes(client.metadataURL)).map(
            (client) => (
              <Card key={client.name} className="mt-6 space-y-3 p-6">
                <h2 className="font-semibold">
                  {t.connectHeading.replace('{client}', client.name)}
                </h2>
                <p className="text-sm text-slate-600">{t.connectHelp}</p>
                {usable.map(({ server }) => (
                  <McpClientCommands key={server.id} client={client} server={server} />
                ))}
              </Card>
            ),
          )
        : null}
    </AdminShell>
  )
}
