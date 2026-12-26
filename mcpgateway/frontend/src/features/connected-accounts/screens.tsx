import type { Connection } from '../../api'
import { useDeletion } from '../../components/deletion'
import { Card, Cell, Copyable, Empty, Heading, Page, Table } from '../../components/page'
import { Button } from '../../components/ui/button'
import { useConsole } from '../../console'

export function ConnectedAccounts() {
  const { api, t, session, connections, reload } = useConsole()
  const { ask, dialog } = useDeletion()
  const owner = (connection: Connection) => connection.subject || connection.user_id
  const askConnections = (connection: Connection) =>
    ask({
      target: owner(connection),
      description: t(
        'Disconnects every account of this user. The user must connect again.',
        'このユーザーの接続済みアカウントをすべて削除します。使うには、本人がもう一度接続する必要があります。',
      ),
      action: () => api.deleteConnections(connection.user_id),
      done: reload,
    })
  return (
    <Page
      title={t('Connected accounts', '接続済みアカウント')}
      description={t(
        'Accounts at external services that users connected to the gateway. Delete them when a user leaves.',
        'ユーザーが Gateway に接続した、外部サービスのアカウントです。ユーザーが組織を離れたときに削除します。',
      )}
    >
      <Card>
        <Heading>
          {t('Page where users connect accounts', 'ユーザーがアカウントを接続する画面')}
        </Heading>
        <Copyable value={session.connections_url} />
      </Card>
      {connections.length > 0 ? (
        <div className="overflow-hidden rounded-lg border border-border bg-card">
          <Table
            columns={[
              t('User', 'ユーザー'),
              t('OAuth clients', 'OAuth クライアント'),
              t('Last used', '最後の利用'),
              '',
            ]}
          >
            {connections.map((connection) => (
              <tr key={connection.user_id}>
                <Cell>{owner(connection)}</Cell>
                <Cell>{connection.connectors.join(', ')}</Cell>
                <Cell>
                  {connection.last_used_at
                    ? new Date(connection.last_used_at).toLocaleString()
                    : '—'}
                </Cell>
                <Cell>
                  <Button
                    variant="destructive"
                    size="sm"
                    onClick={() => askConnections(connection)}
                  >
                    {t('Delete all', 'すべて削除')}
                  </Button>
                </Cell>
              </tr>
            ))}
          </Table>
        </div>
      ) : (
        <Empty>
          <p>{t('No connected accounts yet.', '接続済みアカウントはまだありません。')}</p>
        </Empty>
      )}
      {dialog}
    </Page>
  )
}
