import type { Aggregation } from '../../api'
import { useDeletion } from '../../components/deletion'
import { ButtonLink, Link } from '../../components/link'
import { MasterDetail, PaneActions } from '../../components/master-detail'
import {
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

export const virtualServersCrumb = (t: Translate): Crumb => [
  t('Virtual MCP servers', '仮想 MCP サーバー'),
  'virtual-servers',
]

const memberPaths = (aggregation: Aggregation) =>
  aggregation.members.map((member) => member.upstream_path).join(', ')

function useVirtualServerDeletion() {
  const { api, t, version, settings } = useConsole()
  const { ask, dialog } = useDeletion()
  const askVirtualServer = (aggregation: Aggregation, done: () => Promise<void>) =>
    ask({
      target: aggregation.path,
      description: t(
        'Clients can no longer use its URL. The MCP servers in it stay.',
        'クライアントは、この URL を使えなくなります。まとめていた MCP サーバーは残ります。',
      ),
      action: async () => {
        const aggregations = settings.aggregations.filter((other) => other !== aggregation)
        await api.saveSettings({ version, settings: { ...settings, aggregations } })
      },
      done,
    })
  return { ask: askVirtualServer, dialog }
}

export function VirtualServerList() {
  const { t, settings, session, reload } = useConsole()
  const deletion = useVirtualServerDeletion()
  const ready = settings.upstreams.length > 0
  const urlLabel = t('MCP server URL', 'MCP サーバーの URL')
  const membersLabel = t('MCP servers', 'まとめる MCP サーバー')
  return (
    <Page
      title={virtualServersCrumb(t)[0]}
      description={t(
        'Optional. Combine the tools of several MCP servers at one URL, so that users add one server to their client instead of several.',
        '複数の MCP サーバーのツールを、一つの URL にまとめます。ユーザーは、クライアントに一つ登録するだけで済みます。まとめる必要がなければ、使わなくてかまいません。',
      )}
      actions={
        ready && (
          <ButtonLink to="virtual-servers/-new" variant="default">
            {t('Add a virtual MCP server', '仮想 MCP サーバーを登録')}
          </ButtonLink>
        )
      }
    >
      <MasterDetail
        columns={[t('Name', '名前'), urlLabel, membersLabel]}
        items={settings.aggregations}
        id={(aggregation) => aggregation.path}
        label={(aggregation) => aggregation.path}
        cells={(aggregation) => [
          [urlLabel, <Mono key="url">{session.mcp_base_url + aggregation.path}</Mono>],
          [membersLabel, memberPaths(aggregation)],
        ]}
        pane={(aggregation) => (
          <>
            <Heading>{aggregation.path}</Heading>
            <Definitions
              rows={[
                [urlLabel, <Copyable key="url" value={session.mcp_base_url + aggregation.path} />],
                [membersLabel, memberPaths(aggregation)],
              ]}
            />
            <PaneActions
              path={`virtual-servers/${aggregation.path}`}
              onDelete={() => deletion.ask(aggregation, reload)}
            />
          </>
        )}
        empty={[
          t('No virtual MCP servers yet.', '仮想 MCP サーバーはまだありません。'),
          ready
            ? t(
                'Choose “Add a virtual MCP server” to combine MCP servers.',
                '「仮想 MCP サーバーを登録」から、MCP サーバーをまとめられます。',
              )
            : t('Add an MCP server first.', '先に MCP サーバーを登録してください。'),
        ]}
      />
      {deletion.dialog}
    </Page>
  )
}

export function VirtualServerDetail({ path }: { path: string }) {
  const { t, settings, session, navigate } = useConsole()
  const deletion = useVirtualServerDeletion()
  const aggregation = settings.aggregations.find((other) => other.path === path)
  if (!aggregation) return <NotFound section={virtualServersCrumb(t)} />
  const publicURL = session.mcp_base_url + aggregation.path
  return (
    <Page
      trail={[virtualServersCrumb(t)]}
      title={aggregation.path}
      actions={
        <>
          <ButtonLink to={`virtual-servers/${aggregation.path}/edit`} variant="default">
            {t('Edit', '編集')}
          </ButtonLink>
          <Button
            variant="destructive"
            onClick={() => deletion.ask(aggregation, () => navigate('virtual-servers'))}
          >
            {t('Delete', '削除')}
          </Button>
        </>
      }
    >
      <Card>
        <Heading>{t('Settings', '設定')}</Heading>
        <Definitions
          wide
          rows={[
            [t('MCP server URL', 'MCP サーバーの URL'), <Copyable key="url" value={publicURL} />],
            session.features.audience && [
              t('Audience', 'オーディエンス'),
              <Mono key="audience">{aggregation.audience ?? publicURL}</Mono>,
            ],
          ]}
        />
      </Card>
      <Card>
        <Heading>{t('MCP servers', 'まとめる MCP サーバー')}</Heading>
        <Muted>
          {t(
            'Tools appear as “<MCP server name>_<tool name>”.',
            'ツールは「<MCP サーバーの名前>_<ツール名>」の名前で現れます。',
          )}
        </Muted>
        <Table columns={[t('MCP server', 'MCP サーバー'), t('Tools', 'ツール')]}>
          {aggregation.members.map((member) => (
            <tr key={member.upstream_path}>
              <Cell>
                <Link to={`servers/${member.upstream_path}`}>{member.upstream_path}</Link>
              </Cell>
              <Cell>
                {member.tools ? (
                  <Mono>{member.tools.join(', ')}</Mono>
                ) : (
                  t('All tools', 'すべてのツール')
                )}
              </Cell>
            </tr>
          ))}
        </Table>
      </Card>
      {deletion.dialog}
    </Page>
  )
}
