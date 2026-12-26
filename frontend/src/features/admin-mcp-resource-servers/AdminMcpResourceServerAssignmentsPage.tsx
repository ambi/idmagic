import { IconArrowLeft } from '@tabler/icons-react'
import { AdminShell } from '../../components/AdminShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { useDictionary } from '../../lib/i18n'
import type { McpResourceServer, RelationTuple } from '../../types'
import { adminMcpResourceServerDetailDictionary } from './AdminMcpResourceServerDetailPage.i18n'
import { detailURL } from './AdminMcpResourceServersShared'
import { McpServerAssignments } from './McpServerAssignments'
import type { McpServerSubjects } from './mcpServerSubjects'

// AdminMcpResourceServerAssignmentsPage は、MCP サーバーを使えるユーザーとエージェントの割当を変える
// (REQ-OAUTH2-119)。操作はその場で確定するので、参照だけの詳細から分ける。
export function AdminMcpResourceServerAssignmentsPage({
  csrfToken,
  actorUsername,
  server,
  tuples,
  truncated,
  users,
  groups,
  agents,
  wagProviders,
}: McpServerSubjects & {
  csrfToken: string
  actorUsername?: string
  server: McpResourceServer
  tuples: RelationTuple[]
  truncated: boolean
}) {
  const t = useDictionary(adminMcpResourceServerDetailDictionary)
  const shared = { csrfToken, server, tuples, truncated, groups }
  return (
    <AdminShell
      active="mcp-resource-servers"
      actorUsername={actorUsername}
      title={t.assignmentsTitle}
      description={server.name}
      actions={
        <Button variant="outline" nativeButton={false} render={<a href={detailURL(server.id)} />}>
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.backToDetail}
        </Button>
      }
    >
      <div className="space-y-5">
        {server.state !== 'active' ? <Alert variant="destructive">{t.disabledNotice}</Alert> : null}
        <Card className="p-6">
          <McpServerAssignments audience="users" {...shared} users={users} />
        </Card>
        <Card className="p-6">
          <McpServerAssignments
            audience="agents"
            {...shared}
            agents={agents}
            wagProviders={wagProviders}
          />
        </Card>
      </div>
    </AdminShell>
  )
}
