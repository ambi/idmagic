import { type ComponentProps, useState } from 'react'
import type { Connector, ConnectorStatus, TokenEndpointAuthMethod } from '../../api'
import { Field, Form, FormSection, ScopesInput } from '../../components/form'
import { type Crumb, Muted, NotFound, Page } from '../../components/page'
import { Input } from '../../components/ui/input'
import { Select } from '../../components/ui/select'
import { useConsole } from '../../console'
import { words } from '../../lib/utils'
import { oauthClientsCrumb } from './screens'
import type { ConnectorTemplate } from './templates'

export function OAuthClientEdit({ id }: { id: string }) {
  const { t, connectors } = useConsole()
  const current = connectors.find((connector) => connector.id === id)
  if (!current) return <NotFound section={oauthClientsCrumb(t)} />
  return <OAuthClientEditor current={current} initial={current} />
}

/** useOpenCreated は、登録した OAuth クライアントを開き、次に行う登録を知らせる。 */
export function useOpenCreated() {
  const { t, navigate, notify } = useConsole()
  return async (created: Connector) => {
    await navigate(`oauth-clients/${created.id}`)
    notify(
      t(
        'Added the OAuth client. Register the redirect URI at the service.',
        'OAuth クライアントを登録しました。外部サービスにリダイレクト URI を登録してください。',
      ),
    )
  }
}

export const ReadOnlyField = ({ label, value }: { label: string; value: string | undefined }) => (
  <Field label={label}>{(control) => <Input {...control} readOnly value={value || '—'} />}</Field>
)

/** OAuthClientEditor は、initial の値から登録する。current を渡すと、それを更新する。 */
export function OAuthClientEditor({
  current,
  initial,
}: {
  current?: Connector
  initial: ConnectorTemplate & Partial<Pick<Connector, 'issuer' | 'registration_method'>>
}) {
  const { api, t, navigate, notify } = useConsole()
  const openCreated = useOpenCreated()
  const [draft, setDraft] = useState(() => ({
    ...initial,
    scopes: initial.allowed_scopes.join(' '),
    secret: '',
  }))
  const change = (next: Partial<typeof draft>) => setDraft((before) => ({ ...before, ...next }))
  // 検出した認可サーバーと、自動で登録したクライアントは変えられない (REQ-UPSTREAMOAUTH-021)。
  const bound = Boolean(initial.issuer)
  const registered = bound && initial.registration_method !== 'manual'

  const save = async () => {
    const definition = {
      name: draft.name.trim(),
      client_id: draft.client_id.trim(),
      authorization_endpoint: draft.authorization_endpoint.trim(),
      token_endpoint: draft.token_endpoint.trim(),
      revocation_endpoint: draft.revocation_endpoint.trim(),
      status: draft.status,
      token_endpoint_auth_method: draft.token_endpoint_auth_method,
      allowed_scopes: words(draft.scopes),
      ...(draft.secret && { client_secret: draft.secret }),
    }
    if (!current) return openCreated(await api.createConnector(definition))
    await api.updateConnector(current, definition)
    await navigate(`oauth-clients/${current.id}`)
    notify(t('Saved.', '保存しました。'))
  }
  /** text は、draft の一つの項目を編集する入力を作る。 */
  const text = (
    label: string,
    name:
      | 'name'
      | 'client_id'
      | 'authorization_endpoint'
      | 'token_endpoint'
      | 'revocation_endpoint',
    props: ComponentProps<typeof Input> = {},
    hint?: string,
  ) => (
    <Field label={label} hint={hint}>
      {(control) => (
        <Input
          {...control}
          required
          value={draft[name]}
          onChange={(event) => change({ [name]: event.target.value })}
          {...props}
        />
      )}
    </Field>
  )
  const trail: Crumb[] = [oauthClientsCrumb(t)]
  if (current) trail.push([current.name, `oauth-clients/${current.id}`])
  const methods: TokenEndpointAuthMethod[] = ['client_secret_basic', 'client_secret_post']
  if (initial.token_endpoint_auth_method === 'none') methods.push('none')
  return (
    <Page
      trail={trail}
      title={
        current
          ? t('Edit the OAuth client', 'OAuth クライアントの編集')
          : t('Add an OAuth client', 'OAuth クライアントの登録')
      }
    >
      <Form
        submit={save}
        submitLabel={current ? t('Save', '保存') : t('Add', '登録')}
        cancel={current ? `oauth-clients/${current.id}` : 'oauth-clients'}
      >
        <FormSection
          title={t('OAuth client', 'OAuth クライアント')}
          description={
            current
              ? undefined
              : t(
                  'Create an OAuth client at the external service, then enter its values. You get the redirect URI after you add it here.',
                  '外部サービスで OAuth クライアントを作り、その値を入力します。リダイレクト URI は、登録した後に示します。',
                )
          }
        >
          {text(t('Name', '名前'), 'name')}
          {current && (
            <Field label={t('Status', '状態')}>
              {(control) => (
                <Select
                  {...control}
                  value={draft.status}
                  onValueChange={(status) => change({ status: status as ConnectorStatus })}
                  options={[
                    { value: 'active', label: t('Active', '有効') },
                    { value: 'disabled', label: t('Disabled', '無効') },
                  ]}
                />
              )}
            </Field>
          )}
          {text(t('Client ID', 'クライアント ID'), 'client_id', { readOnly: registered })}
          {registered ? (
            <Muted>
              {t(
                'The gateway registered this client automatically.',
                'このクライアントは、Gateway が自動で登録しました。',
              )}
            </Muted>
          ) : (
            <Field
              label={t('Client secret', 'クライアントシークレット')}
              hint={
                current &&
                t(
                  'Leave empty to keep the saved secret. It cannot be shown.',
                  '空なら保存済みの値を保ちます。保存済みの値は表示できません。',
                )
              }
            >
              {(control) => (
                <Input
                  {...control}
                  type="password"
                  autoComplete="new-password"
                  required={!current}
                  value={draft.secret}
                  onChange={(event) => change({ secret: event.target.value })}
                />
              )}
            </Field>
          )}
          <Field
            label={t('Scopes', 'スコープ')}
            hint={t('Separate with spaces.', '空白で区切ります。')}
          >
            {(control) => (
              <ScopesInput
                {...control}
                value={draft.scopes}
                onChange={(event) => change({ scopes: event.target.value })}
              />
            )}
          </Field>
        </FormSection>
        <FormSection title={t('Authorization server', '認可サーバー')}>
          {bound && <ReadOnlyField label={t('Issuer', '発行者')} value={initial.issuer} />}
          {text(t('Authorization endpoint', '認可エンドポイント'), 'authorization_endpoint', {
            type: 'url',
            readOnly: bound,
          })}
          {text(t('Token endpoint', 'トークンエンドポイント'), 'token_endpoint', {
            type: 'url',
            readOnly: bound,
          })}
          {text(
            t('Revocation endpoint', '失効エンドポイント'),
            'revocation_endpoint',
            { type: 'url', required: false, readOnly: bound },
            t('Optional.', '省略できます。'),
          )}
          <Field label={t('Client authentication', 'クライアント認証')}>
            {(control) => (
              <Select
                {...control}
                disabled={registered}
                value={draft.token_endpoint_auth_method}
                onValueChange={(method) => change({ token_endpoint_auth_method: method })}
                options={methods.map((method) => ({ value: method, label: method }))}
              />
            )}
          </Field>
        </FormSection>
      </Form>
    </Page>
  )
}
