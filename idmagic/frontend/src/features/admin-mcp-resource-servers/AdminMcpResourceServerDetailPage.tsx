import type { McpAssignment, McpResourceServerResponse } from '../../types'
import { IconArrowLeft, IconPencil, IconUsersGroup } from '@tabler/icons-react'
import { AdminShell } from '../../components/AdminShell'
import { CopyableValue } from '../../components/CopyableValue'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { useDictionary } from '../../lib/i18n'
import { MCP_CLIENTS } from '../../lib/mcpClients'
import { McpClientCommands } from '../mcp-assignments/McpClientCommands'
import { adminMcpResourceServerDetailDictionary } from './AdminMcpResourceServerDetailPage.i18n'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import {
  assignmentsURL,
  editURL,
  listURL,
  McpResourceServerStatus,
} from './AdminMcpResourceServersShared'
import { McpServerAssignmentList } from './McpServerAssignmentList'
import type { McpServerSubjects } from './mcpServerSubjects'

// AdminMcpResourceServerDetailPage は、MCP サーバーの登録、使えるユーザーとエージェント、接続の手順を
// 参照だけで示す (REQ-OAUTH2-119)。変更は、編集と割当の画面へ進んで行う。
export function AdminMcpResourceServerDetailPage({
  actorUsername,
  server,
  ...assignments
}: McpServerSubjects & {
  actorUsername?: string
  server: McpResourceServerResponse
  tuples: McpAssignment[]
  truncated: boolean
}) {
  const t = useDictionary(adminMcpResourceServerDetailDictionary)
  const fields = useDictionary(adminMcpResourceServersDictionary)

  return (
    <AdminShell
      active="mcp-resource-servers"
      actorUsername={actorUsername}
      title={server.name}
      description={t.pageDescription}
      actions={
        <div className="flex flex-wrap gap-2">
          <Button variant="outline" nativeButton={false} render={<a href={listURL()} />}>
            <IconArrowLeft size={16} aria-hidden="true" />
            {t.backToList}
          </Button>
          <Button
            variant="outline"
            nativeButton={false}
            render={<a href={assignmentsURL(server.id)} />}
          >
            <IconUsersGroup size={16} aria-hidden="true" />
            {t.changeAssignments}
          </Button>
          <Button nativeButton={false} render={<a href={editURL(server.id)} />}>
            <IconPencil size={16} aria-hidden="true" />
            {t.edit}
          </Button>
        </div>
      }
    >
      <div className="space-y-5">
        {server.state !== 'active' ? <Alert variant="destructive">{t.disabledNotice}</Alert> : null}
        <Card className="p-6">
          <h2 className="text-lg font-semibold">{t.registrationHeading}</h2>
          <dl className="mt-3 grid gap-4 text-sm sm:grid-cols-2">
            <div className="sm:col-span-2">
              <dt className="font-medium">{fields.resourceLabel}</dt>
              <dd className="mt-1 flex">
                <CopyableValue
                  id="connection-url"
                  value={server.resource}
                  copyLabel={t.copyConnectionURL}
                />
              </dd>
            </div>
            <div>
              <dt className="font-medium">{fields.stateLabel}</dt>
              <dd className="mt-1">
                <McpResourceServerStatus state={server.state} />
              </dd>
            </div>
            <div>
              <dt className="font-medium">{fields.scopesLabel}</dt>
              <dd className="mt-1">
                {server.scopes.length === 0 ? t.scopesNone : null}
                <ul className="space-y-1">
                  {server.scopes.map((scope) => (
                    <li key={scope}>
                      <code>{scope}</code>
                      {[
                        server.scope_descriptions?.[scope]?.ja,
                        server.scope_descriptions?.[scope]?.en,
                      ]
                        .filter(Boolean)
                        .map((text) => (
                          <span key={text} className="block text-xs text-slate-600">
                            {text}
                          </span>
                        ))}
                    </li>
                  ))}
                </ul>
              </dd>
            </div>
            {server.client_id ? (
              <div>
                <dt className="font-medium">{fields.exchangeClientLabel}</dt>
                <dd className="mt-1 break-all font-mono text-xs">{server.client_id}</dd>
              </div>
            ) : null}
            {server.downstream ? (
              <div>
                <dt className="font-medium">{fields.downstreamResourceLabel}</dt>
                <dd className="mt-1 break-all font-mono text-xs">
                  {server.downstream.resource}
                  <br />
                  {server.downstream.scopes.join(' ')}
                </dd>
              </div>
            ) : null}
          </dl>
        </Card>
        <Card className="p-6">
          <McpServerAssignmentList audience="users" server={server} {...assignments} />
        </Card>
        <Card className="p-6">
          <McpServerAssignmentList audience="agents" server={server} {...assignments} />
        </Card>
        <Card className="space-y-4 p-6">
          <div>
            <h2 className="text-lg font-semibold">{t.connectHeading}</h2>
            <p className="mt-1 text-sm text-slate-600">{t.connectHelp}</p>
          </div>
          {MCP_CLIENTS.map((client) => (
            <section key={client.name} className="space-y-2">
              <h3 className="text-sm font-semibold">{client.name}</h3>
              <McpClientCommands client={client} server={server} />
            </section>
          ))}
        </Card>
      </div>
    </AdminShell>
  )
}
