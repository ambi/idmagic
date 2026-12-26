import type { Connector } from '../../api'
import { useDeletion } from '../../components/deletion'
import { ButtonLink } from '../../components/link'
import { MasterDetail, PaneActions } from '../../components/master-detail'
import {
  Badge,
  Card,
  Copyable,
  type Crumb,
  Definitions,
  Heading,
  Mono,
  Muted,
  NotFound,
  Page,
} from '../../components/page'
import { Button } from '../../components/ui/button'
import { useConsole } from '../../console'
import type { Translate } from '../../lib/i18n'

export const oauthClientsCrumb = (t: Translate): Crumb => [
  t('OAuth clients', 'OAuth クライアント'),
  'oauth-clients',
]

function StatusBadge({ connector }: { connector: Connector }) {
  const { t } = useConsole()
  return connector.status === 'active' ? (
    <Badge tone="good">{t('Active', '有効')}</Badge>
  ) : (
    <Badge>{t('Disabled', '無効')}</Badge>
  )
}

function useOAuthClientDeletion() {
  const { api, t } = useConsole()
  const { ask, dialog } = useDeletion()
  const askOAuthClient = (connector: Connector, done: () => Promise<void>) =>
    ask({
      target: connector.name,
      description: t(
        'Every user’s connection to this service is also deleted. This cannot be undone.',
        'このサービスに接続した、全ユーザーのアカウントの接続も削除します。元に戻せません。',
      ),
      action: () => api.deleteConnector(connector),
      done,
    })
  return { ask: askOAuthClient, dialog }
}

export function OAuthClientList() {
  const { t, connectors, reload } = useConsole()
  const deletion = useOAuthClientDeletion()
  const tokenEndpoint = t('Token endpoint', 'トークンエンドポイント')
  const status = t('Status', '状態')
  return (
    <Page
      title={oauthClientsCrumb(t)[0]}
      description={t(
        'OAuth clients that you created at external services such as GitHub. Users connect their own accounts, and the gateway calls the service as that user.',
        'GitHub などの外部サービスで作った OAuth クライアントです。ユーザーが自分のアカウントを接続すると、Gateway はそのユーザーとして外部サービスを呼び出します。',
      )}
      actions={
        <ButtonLink to="oauth-clients/-new" variant="default">
          {t('Add an OAuth client', 'OAuth クライアントを登録')}
        </ButtonLink>
      }
    >
      <MasterDetail
        columns={[t('Name', '名前'), tokenEndpoint, status]}
        items={connectors}
        id={(connector) => connector.id}
        label={(connector) => connector.name}
        cells={(connector) => [
          [tokenEndpoint, <Mono key="token">{connector.token_endpoint}</Mono>],
          [status, <StatusBadge key="status" connector={connector} />],
        ]}
        pane={(connector) => (
          <>
            <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
              <Heading>{connector.name}</Heading>
              <StatusBadge connector={connector} />
            </div>
            <Definitions
              rows={[
                [t('Client ID', 'クライアント ID'), <Mono key="id">{connector.client_id}</Mono>],
                [
                  t('Scopes', 'スコープ'),
                  <Mono key="scopes">{connector.allowed_scopes.join(' ')}</Mono>,
                ],
              ]}
            />
            <PaneActions
              path={`oauth-clients/${connector.id}`}
              onDelete={() => deletion.ask(connector, reload)}
            />
          </>
        )}
        empty={[
          t('No OAuth clients yet.', 'OAuth クライアントはまだありません。'),
          t(
            'You need one only when an MCP server or a REST API asks each user for credentials.',
            'MCP サーバーか REST API が、ユーザーごとの認証を求めるときだけ必要です。',
          ),
        ]}
      />
      {deletion.dialog}
    </Page>
  )
}

export function OAuthClientDetail({ id }: { id: string }) {
  const { t, connectors, session, navigate } = useConsole()
  const deletion = useOAuthClientDeletion()
  const connector = connectors.find((other) => other.id === id)
  if (!connector) return <NotFound section={oauthClientsCrumb(t)} />
  return (
    <Page
      trail={[oauthClientsCrumb(t)]}
      title={connector.name}
      actions={
        <>
          <ButtonLink to={`oauth-clients/${connector.id}/edit`} variant="default">
            {t('Edit', '編集')}
          </ButtonLink>
          <Button
            variant="destructive"
            onClick={() => deletion.ask(connector, () => navigate('oauth-clients'))}
          >
            {t('Delete', '削除')}
          </Button>
        </>
      }
    >
      <Card>
        <Heading>{t('Redirect URI', 'リダイレクト URI')}</Heading>
        <Muted>
          {t(
            'Register this URL with the OAuth client at the external service.',
            '外部サービスの OAuth クライアントに、この URL を登録します。',
          )}
        </Muted>
        <Copyable value={`${session.connections_url}/${connector.id}/callback`} />
      </Card>
      <Card>
        <Heading>{t('Settings', '設定')}</Heading>
        <Definitions
          wide
          rows={[
            [t('Status', '状態'), <StatusBadge key="status" connector={connector} />],
            connector.issuer !== undefined && [
              t('Issuer', '発行者'),
              <Mono key="issuer">{connector.issuer}</Mono>,
            ],
            [
              t('Authorization endpoint', '認可エンドポイント'),
              <Mono key="authorize">{connector.authorization_endpoint}</Mono>,
            ],
            [
              t('Token endpoint', 'トークンエンドポイント'),
              <Mono key="token">{connector.token_endpoint}</Mono>,
            ],
            [
              t('Revocation endpoint', '失効エンドポイント'),
              connector.revocation_endpoint && <Mono>{connector.revocation_endpoint}</Mono>,
            ],
            [t('Client ID', 'クライアント ID'), <Mono key="id">{connector.client_id}</Mono>],
            [
              t('Client authentication', 'クライアント認証'),
              <Mono key="method">{connector.token_endpoint_auth_method}</Mono>,
            ],
            [
              t('Scopes', 'スコープ'),
              <Mono key="scopes">{connector.allowed_scopes.join(' ')}</Mono>,
            ],
          ]}
        />
      </Card>
      {deletion.dialog}
    </Page>
  )
}
