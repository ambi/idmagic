import { type FormEvent, useEffect, useRef, useState } from 'react'
import type { DiscoveredServer, DiscoveryFailure } from '../../api'
import { ErrorArea } from '../../components/alert'
import { choiceGrid, Choices, Field, Form, FormSection, ScopesInput } from '../../components/form'
import { Card, Page } from '../../components/page'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { startOfScreen, useConsole, useOperation } from '../../console'
import type { Translate } from '../../lib/i18n'
import { words } from '../../lib/utils'
import { OAuthClientEditor, ReadOnlyField, useOpenCreated } from './form'
import { oauthClientsCrumb } from './screens'
import { type ConnectorTemplate, customTemplate, templates } from './templates'

type Step =
  | { name: 'start' }
  | { name: 'enter'; template: ConnectorTemplate }
  | { name: 'confirm'; upstream: string; server: DiscoveredServer }

/** OAuthClientCreate は、MCP サーバーから検出するか、値を入力するかで登録を始める。URL は段階を通して変わらない。 */
export function OAuthClientCreate() {
  const [step, setStep] = useState<Step>({ name: 'start' })
  const previous = useRef(step)
  useEffect(() => {
    if (previous.current === step) return
    previous.current = step
    startOfScreen()
  }, [step])
  switch (step.name) {
    case 'start':
      return <Start onNext={setStep} />
    case 'enter':
      return <OAuthClientEditor initial={step.template} />
    case 'confirm':
      return <DiscoveredForm upstream={step.upstream} server={step.server} />
  }
}

function Start({ onNext }: { onNext: (step: Step) => void }) {
  const { api, t } = useConsole()
  const { run } = useOperation()
  const [method, setMethod] = useState<'discover' | 'enter'>('discover')
  const [upstream, setUpstream] = useState('')
  const [failure, setFailure] = useState<string>()
  const [notNeeded, setNotNeeded] = useState(false)
  const discover = (event: FormEvent) => {
    event.preventDefault()
    setNotNeeded(false)
    void run(async () => {
      const target = upstream.trim()
      const found = await api.discover(target)
      if (found.authorization_server)
        onNext({ name: 'confirm', upstream: target, server: found.authorization_server })
      else if (found.authentication === 'tenant_token') setNotNeeded(true)
      else
        throw new Error(
          `${failureText(found.failure, t)} ${t('Choose “Enter the values” instead.', '「値を入力する」を選んでください。')}`,
        )
    }, setFailure)
  }
  return (
    <Page
      trail={[oauthClientsCrumb(t)]}
      title={t('Add an OAuth client', 'OAuth クライアントの登録')}
    >
      <Card>
        <Choices
          legend={t('How to set it up', '設定の方法')}
          value={method}
          onChange={setMethod}
          options={[
            {
              value: 'discover',
              label: t('Discover from an MCP server', 'MCP サーバーから検出する'),
              hint: t(
                'The gateway finds where users sign in and, when the service allows it, registers the OAuth client for you.',
                'ユーザーのログイン先を Gateway が調べます。サービスが対応していれば、OAuth クライアントの登録も自動で済みます。',
              ),
            },
            {
              value: 'enter',
              label: t('Enter the values', '値を入力する'),
              hint: t(
                'Create an OAuth client at the service and enter its values. Use this for a REST API.',
                '外部サービスで OAuth クライアントを作り、その値を入力します。REST API で使うときは、こちらです。',
              ),
            },
          ]}
        />
        {method === 'enter' ? (
          <div className={choiceGrid}>
            {templates.map((template) => (
              <Button key={template.name} onClick={() => onNext({ name: 'enter', template })}>
                {template.name}
              </Button>
            ))}
            <Button onClick={() => onNext({ name: 'enter', template: customTemplate })}>
              {t('Another service', 'ほかのサービス')}
            </Button>
          </div>
        ) : (
          <form onSubmit={discover} className="flex max-w-[1120px] flex-col gap-4">
            <Field
              label={t(
                'MCP server URL of the external service',
                '外部サービスの MCP サーバーの URL',
              )}
            >
              {(control) => (
                <Input
                  {...control}
                  type="url"
                  required
                  placeholder="https://mcp.example.com/mcp"
                  value={upstream}
                  onChange={(event) => setUpstream(event.target.value)}
                />
              )}
            </Field>
            <ErrorArea message={failure} />
            <div role="status" className="empty:hidden">
              {notNeeded && (
                <p className="rounded-lg border border-border bg-muted px-4 py-3">
                  {t(
                    'This server accepts tokens from your own identity provider, so it needs no OAuth client.',
                    'この MCP サーバーは、このテナントの IdP のトークンを受け付けます。OAuth クライアントは要りません。',
                  )}
                </p>
              )}
            </div>
            <div>
              <Button type="submit" variant="default">
                {t('Discover', '検出')}
              </Button>
            </div>
          </form>
        )}
      </Card>
    </Page>
  )
}

function DiscoveredForm({ upstream, server }: { upstream: string; server: DiscoveredServer }) {
  const { api, t } = useConsole()
  const openCreated = useOpenCreated()
  const automatic = server.registration_method !== 'manual'
  const [name, setName] = useState(() => new URL(upstream).hostname)
  const [clientID, setClientID] = useState('')
  const [secret, setSecret] = useState('')
  const [scopes, setScopes] = useState(() => server.scopes.join(' '))
  const save = async () => {
    const created = await api.createDiscoveredConnector({
      name: name.trim(),
      upstream,
      issuer: server.issuer,
      allowed_scopes: words(scopes),
      ...(clientID.trim() && { client_id: clientID.trim() }),
      ...(secret && { client_secret: secret }),
    })
    await openCreated(created)
  }
  return (
    <Page
      trail={[oauthClientsCrumb(t)]}
      title={t('Confirm the authorization server', '認可サーバーの確認')}
    >
      <Form submit={save} submitLabel={t('Add', '登録')} cancel="oauth-clients">
        <FormSection
          title={t('Discovered authorization server', '検出した認可サーバー')}
          description={t(
            'Users will be sent to this authorization server. Add it only if you trust it.',
            'ユーザーをこの認可サーバーへ案内します。信頼できる場合だけ登録してください。',
          )}
        >
          <ReadOnlyField label={t('Issuer', '発行者')} value={server.issuer} />
          <ReadOnlyField
            label={t('Authorization endpoint', '認可エンドポイント')}
            value={server.authorization_endpoint}
          />
          <ReadOnlyField
            label={t('Token endpoint', 'トークンエンドポイント')}
            value={server.token_endpoint}
          />
          <ReadOnlyField
            label={t('Revocation endpoint', '失効エンドポイント')}
            value={server.revocation_endpoint}
          />
        </FormSection>
        <FormSection title={t('OAuth client', 'OAuth クライアント')}>
          <Field label={t('Name', '名前')}>
            {(control) => (
              <Input
                {...control}
                required
                value={name}
                onChange={(event) => setName(event.target.value)}
              />
            )}
          </Field>
          <Field
            label={t('Client ID', 'クライアント ID')}
            hint={
              automatic
                ? t('Leave empty to register automatically.', '空なら自動で登録します。')
                : t(
                    'This authorization server does not register clients automatically.',
                    'この認可サーバーは、クライアントを自動で登録しません。',
                  )
            }
          >
            {(control) => (
              <Input
                {...control}
                required={!automatic}
                value={clientID}
                onChange={(event) => setClientID(event.target.value)}
              />
            )}
          </Field>
          <Field label={t('Client secret', 'クライアントシークレット')}>
            {(control) => (
              <Input
                {...control}
                type="password"
                autoComplete="new-password"
                required={!automatic}
                value={secret}
                onChange={(event) => setSecret(event.target.value)}
              />
            )}
          </Field>
          <Field
            label={t('Scopes', 'スコープ')}
            hint={t(
              'Separate with spaces. Remove the scopes your agents do not need.',
              '空白で区切ります。エージェントに要らないスコープは消してください。',
            )}
          >
            {(control) => (
              <ScopesInput
                {...control}
                value={scopes}
                onChange={(event) => setScopes(event.target.value)}
              />
            )}
          </Field>
        </FormSection>
      </Form>
    </Page>
  )
}

function failureText(failure: DiscoveryFailure | undefined, t: Translate): string {
  switch (failure) {
    case 'authentication_not_required':
      return t(
        'The server did not ask for credentials. It may not need an OAuth client.',
        'この MCP サーバーは認証を求めませんでした。OAuth クライアントが要らない可能性があります。',
      )
    case 'metadata_not_found':
      return t(
        'The server does not publish which authorization server it uses.',
        'この MCP サーバーは、使う認可サーバーを公開していません。',
      )
    case 'metadata_invalid':
      return t(
        "The server's metadata could not be read.",
        'この MCP サーバーのメタデータを読めませんでした。',
      )
    case 'resource_mismatch':
      return t(
        "The server's metadata describes a different resource.",
        'この MCP サーバーのメタデータが、別のリソースを示しています。',
      )
    case 'authorization_server_metadata_not_found':
      return t(
        'The authorization server does not publish its metadata.',
        '認可サーバーがメタデータを公開していません。',
      )
    case 'authorization_server_metadata_invalid':
      return t(
        "The authorization server's metadata cannot be used.",
        '認可サーバーのメタデータを使えません。',
      )
    case 'issuer_mismatch':
      return t(
        "The issuer in the authorization server's metadata does not match.",
        '認可サーバーのメタデータの発行者が一致しません。',
      )
    case 'pkce_not_supported':
      return t(
        'The authorization server does not declare support for PKCE (S256).',
        '認可サーバーが PKCE（S256）への対応を宣言していません。',
      )
    case 'unreachable':
    case undefined:
      return t(
        'The server could not be reached. Check the URL.',
        '接続できませんでした。URL を確かめてください。',
      )
  }
}
