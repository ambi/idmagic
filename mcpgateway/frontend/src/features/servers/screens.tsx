import type { ReactNode } from 'react'
import type { Connector, Limit, ToolRule, Upstream } from '../../api'
import { useDeletion } from '../../components/deletion'
import { ButtonLink, Link } from '../../components/link'
import { MasterDetail, PaneActions } from '../../components/master-detail'
import {
  Badge,
  Card,
  Cell,
  Copyable,
  type Crumb,
  Definitions,
  Heading,
  Mono,
  Muted,
  NotFound,
  Page,
  Table,
} from '../../components/page'
import { Button } from '../../components/ui/button'
import { useConsole } from '../../console'
import type { Translate } from '../../lib/i18n'

export const serversCrumb = (t: Translate): Crumb => [t('MCP servers', 'MCP サーバー'), 'servers']

const kindLabel = (server: Upstream, t: Translate) =>
  server.rest ? 'REST API' : t('MCP server', 'MCP サーバー')

/** targetLabel は、種類に合わせた接続先の URL の名前である。 */
export const targetLabel = (rest: boolean, t: Translate) =>
  rest ? t('REST API base URL', 'REST API のベース URL') : t('Destination URL', '接続先の URL')

function useServerDeletion() {
  const { api, t, version, settings } = useConsole()
  const { ask, dialog } = useDeletion()
  const askServer = (server: Upstream, done: () => Promise<void>) =>
    ask({
      target: server.path,
      description: t(
        'Clients can no longer use its URL. This cannot be undone.',
        'クライアントは、この MCP サーバーの URL を使えなくなります。元に戻せません。',
      ),
      action: async () => {
        const upstreams = settings.upstreams.filter((other) => other !== server)
        await api.saveSettings({ version, settings: { ...settings, upstreams } })
      },
      done,
    })
  return { ask: askServer, dialog }
}

export function ServerList() {
  const { t, settings, session, reload } = useConsole()
  const deletion = useServerDeletion()
  const urlLabel = t('MCP server URL', 'MCP サーバーの URL')
  const kindColumn = t('Type', '種類')
  return (
    <Page
      title={serversCrumb(t)[0]}
      description={t(
        'MCP servers that clients reach through this gateway. Put an MCP server or a REST API behind the gateway, and decide who can call each tool.',
        'クライアントが Gateway を通して使う MCP サーバーです。MCP サーバーか REST API を Gateway で保護し、ツールごとに呼び出しの条件を決めます。',
      )}
      actions={
        <ButtonLink to="servers/-new" variant="default">
          {t('Add an MCP server', 'MCP サーバーを登録')}
        </ButtonLink>
      }
    >
      <MasterDetail
        columns={[t('Name', '名前'), urlLabel, kindColumn]}
        items={settings.upstreams}
        id={(server) => server.path}
        label={(server) => server.path}
        cells={(server) => [
          [urlLabel, <Mono key="url">{session.mcp_base_url + server.path}</Mono>],
          [kindColumn, kindLabel(server, t)],
        ]}
        pane={(server) => (
          <>
            <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
              <Heading>{server.path}</Heading>
              <Badge>{kindLabel(server, t)}</Badge>
            </div>
            <Definitions
              rows={[
                [urlLabel, <Copyable key="url" value={session.mcp_base_url + server.path} />],
                [targetLabel(Boolean(server.rest), t), <Mono key="to">{server.upstream}</Mono>],
                [t('Scopes', 'スコープ'), <Scopes key="scopes" scopes={server.scopes} />],
              ]}
            />
            <PaneActions
              path={`servers/${server.path}`}
              onDelete={() => deletion.ask(server, reload)}
            />
          </>
        )}
        empty={[
          t('No MCP servers yet.', 'MCP サーバーはまだありません。'),
          t(
            'Choose “Add an MCP server” to protect an MCP server or a REST API.',
            '「MCP サーバーを登録」から、MCP サーバーか REST API を Gateway で保護できます。',
          ),
        ]}
      />
      {deletion.dialog}
    </Page>
  )
}

export const Scopes = ({ scopes }: { scopes: string[] | null }) => (
  <Mono>{(scopes ?? []).join(' ')}</Mono>
)

export function ServerDetail({ path }: { path: string }) {
  const { t, settings, session, connectors, navigate } = useConsole()
  const deletion = useServerDeletion()
  const server = settings.upstreams.find((other) => other.path === path)
  if (!server) return <NotFound section={serversCrumb(t)} />
  const publicURL = session.mcp_base_url + server.path
  const policies = Object.entries(server.tools ?? {})
  return (
    <Page
      trail={[serversCrumb(t)]}
      title={server.path}
      actions={
        <>
          <ButtonLink to={`servers/${server.path}/edit`} variant="default">
            {t('Edit', '編集')}
          </ButtonLink>
          <Button
            variant="destructive"
            onClick={() => deletion.ask(server, () => navigate('servers'))}
          >
            {t('Delete', '削除')}
          </Button>
        </>
      }
    >
      <Card>
        <Heading>{t('MCP server URL', 'MCP サーバーの URL')}</Heading>
        <Muted>
          {t(
            'Clients connect to this URL. When your identity provider asks for the audience or the resource of the API, enter this URL too.',
            'クライアントは、この URL に接続します。IdP に API のオーディエンス（リソース）を登録するときも、この URL を使います。',
          )}
        </Muted>
        <Copyable value={publicURL} />
      </Card>
      <Card>
        <Heading>{t('Settings', '設定')}</Heading>
        <Definitions
          wide
          rows={[
            [t('Type', '種類'), kindLabel(server, t)],
            [targetLabel(Boolean(server.rest), t), <Mono key="to">{server.upstream}</Mono>],
            [t('Scopes', 'スコープ'), <Scopes key="scopes" scopes={server.scopes} />],
            session.features.audience && [
              t('Audience', 'オーディエンス'),
              <Mono key="audience">{server.audience ?? publicURL}</Mono>,
            ],
            [
              t('OAuth client', 'OAuth クライアント'),
              server.connector_id ? (
                <Link key="client" to={`oauth-clients/${server.connector_id}`}>
                  {connectorName(connectors, server.connector_id)}
                </Link>
              ) : (
                t('Not used', '使わない')
              ),
            ],
            server.downstream_resource !== undefined && [
              t('Audience after token exchange', 'トークン交換後のオーディエンス'),
              <Mono key="downstream">{server.downstream_resource}</Mono>,
            ],
          ]}
        />
      </Card>
      {server.rest && (
        <Card>
          <Heading>{t('Operations exposed as tools', 'ツールとして公開する操作')}</Heading>
          <Table columns={[t('Tool', 'ツール'), 'operationId', t('Description', '説明')]}>
            {server.rest.tools.map((tool) => (
              <tr key={tool.name}>
                <Cell>
                  <Mono>{tool.name}</Mono>
                </Cell>
                <Cell>
                  <Mono>{tool.operation_id}</Mono>
                </Cell>
                <Cell>{tool.description}</Cell>
              </tr>
            ))}
          </Table>
        </Card>
      )}
      <Card>
        <Heading>{t('Tool policies', 'ツールのポリシー')}</Heading>
        <Muted>
          {t(
            'A tool without a policy requires every scope of this MCP server.',
            'ポリシーのないツールは、この MCP サーバーのすべてのスコープを求めます。',
          )}
        </Muted>
        {policies.length > 0 ? (
          <Table
            columns={[
              t('Tool', 'ツール'),
              t('Required scopes', '必要なスコープ'),
              t('Conditions and limits', '条件と上限'),
            ]}
          >
            {policies.map(([name, rule]) => (
              <tr key={name}>
                <Cell>
                  <Mono>{name}</Mono>
                </Cell>
                <Cell>
                  {rule.scopes ? (
                    <Mono>{rule.scopes.join(' ')}</Mono>
                  ) : (
                    t('Every scope', 'すべてのスコープ')
                  )}
                </Cell>
                <Cell>
                  <Conditions rule={rule} t={t} />
                </Cell>
              </tr>
            ))}
          </Table>
        ) : (
          <p>{t('No policies yet.', 'ポリシーはまだありません。')}</p>
        )}
      </Card>
      {deletion.dialog}
    </Page>
  )
}

const connectorName = (connectors: Connector[], id: string) =>
  connectors.find((connector) => connector.id === id)?.name ?? id

function Conditions({ rule, t }: { rule: ToolRule; t: Translate }) {
  const conditions: [string, ReactNode][] = []
  if (rule.deny_when)
    conditions.push([t('Deny when: ', '拒否：'), <Mono key="0">{rule.deny_when}</Mono>])
  if (rule.require_approval)
    conditions.push([t('Always requires approval', '常に承認が必要'), null])
  if (rule.require_approval_when)
    conditions.push([
      t('Approval when: ', '承認：'),
      <Mono key="0">{rule.require_approval_when}</Mono>,
    ])
  for (const limit of rule.limits ?? [])
    conditions.push([t('Limit: ', '上限：'), limitText(limit, t)])
  if (conditions.length === 0) return '—'
  return (
    <ul className="flex flex-col gap-1">
      {conditions.map(([label, value], index) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: 表示だけの並びで、同じ上限が二つあり得る
        <li key={index}>
          {label}
          {value}
        </li>
      ))}
    </ul>
  )
}

export function limitText(limit: Limit, t: Translate): string {
  const by = [
    limit.by?.includes('user') && t('user', 'ユーザー'),
    limit.by?.includes('agent') && t('agent', 'エージェント'),
  ].filter(Boolean)
  const each = by.length > 0 ? t(` per ${by.join(' and ')}`, `（${by.join('と')}ごと）`) : ''
  return (
    t(
      `${limit.max_requests} calls in ${limit.window_seconds} seconds`,
      `${limit.window_seconds} 秒に ${limit.max_requests} 回`,
    ) + each
  )
}
