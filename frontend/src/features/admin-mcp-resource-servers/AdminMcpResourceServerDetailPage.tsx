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
import type {
  AdminAgent,
  AdminGroup,
  AdminUser,
  McpResourceServer,
  RelationTuple,
} from '../../types'
import { adminMcpResourceServerDetailDictionary } from './AdminMcpResourceServerDetailPage.i18n'
import { McpServerAssignments } from './McpServerAssignments'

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
          <McpServerAssignments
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
          <McpServerAssignments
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
