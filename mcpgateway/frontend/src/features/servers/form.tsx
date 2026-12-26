import { useState } from 'react'
import { Choices, Field, Form, FormSection, NameField, ScopesInput } from '../../components/form'
import { Link } from '../../components/link'
import { Muted, NotFound, Page } from '../../components/page'
import { Input } from '../../components/ui/input'
import { Select } from '../../components/ui/select'
import { useConsole } from '../../console'
import { fetchTools } from '../../lib/tools'
import { declaredScopes, placeServer, selectedTools, toDraft, toServer } from './draft'
import { keepSelected } from './openapi'
import { ToolPolicies } from './policies'
import { RestOperations } from './rest'
import { serversCrumb, targetLabel } from './screens'

/** ServerForm は MCP サーバーを登録する。path を渡すと、その MCP サーバーを編集する。 */
export function ServerForm({ path }: { path?: string }) {
  const console = useConsole()
  const { api, t, session, settings, connectors, version, navigate, notify } = console
  const { features } = session
  const current = settings.upstreams.find((server) => server.path === path)
  const [draft, setDraft] = useState(() => toDraft(current))
  if (path !== undefined && !current) return <NotFound section={serversCrumb(t)} />

  const change = (next: Partial<typeof draft>) => setDraft((before) => ({ ...before, ...next }))
  const isREST = draft.kind === 'rest'
  const save = async () => {
    const next = toServer(draft, features, t)
    await api.saveSettings({ version, settings: placeServer(settings, current, next) })
    await navigate(`servers/${next.path}`)
    notify(
      current
        ? t('Saved.', '保存しました。')
        : t('Added the MCP server.', 'MCP サーバーを登録しました。'),
    )
  }
  const loadTools = async () =>
    isREST
      ? { complete: true, tools: selectedTools(draft.operations) }
      : fetchTools(console, draft.upstream.trim(), draft.connectorID)

  return (
    <Page
      trail={[
        serversCrumb(t),
        ...(current ? [[current.path, `servers/${current.path}`] as [string, string]] : []),
      ]}
      title={
        current
          ? t('Edit the MCP server', 'MCP サーバーの編集')
          : t('Add an MCP server', 'MCP サーバーの登録')
      }
    >
      <Form
        submit={save}
        submitLabel={current ? t('Save', '保存') : t('Add', '登録')}
        cancel={current ? `servers/${current.path}` : 'servers'}
      >
        <FormSection title={t('Type', '種類')}>
          <Choices
            legend={t('Type', '種類')}
            value={draft.kind}
            onChange={(kind) => change({ kind })}
            options={[
              {
                value: 'mcp',
                label: t('MCP server', 'MCP サーバー'),
                hint: t(
                  'Protect a server that already speaks MCP.',
                  'すでに動いている MCP サーバーを、Gateway で保護します。',
                ),
              },
              {
                value: 'rest',
                label: 'REST API',
                hint: t(
                  'Expose operations of a REST API as MCP tools.',
                  'REST API の操作を、MCP のツールとして公開します。',
                ),
              },
            ]}
          />
        </FormSection>
        {isREST && (
          <FormSection
            title={t('Operations exposed as tools', 'ツールとして公開する操作')}
            description={t(
              'Choose the operations that agents can call.',
              'エージェントが呼び出せる操作を選びます。',
            )}
          >
            <RestOperations
              openapi={draft.openapi}
              operations={draft.operations}
              onOpenAPIChange={(openapi) => change({ openapi })}
              onOperationsChange={(operations) => change({ operations })}
              onRead={(found) =>
                // まだ入力していない名前とベース URL だけを、文書の値で埋める。
                setDraft((before) => ({
                  ...before,
                  path: before.path || found.name,
                  upstream: before.upstream || found.baseURL,
                  operations: keepSelected(found.operations, before.operations),
                }))
              }
            />
          </FormSection>
        )}
        <FormSection title={t('Basics', '基本')}>
          <NameField value={draft.path} onChange={(path) => change({ path })} />
          <Field label={targetLabel(isREST, t)}>
            {(control) => (
              <Input
                {...control}
                type="url"
                required
                placeholder={isREST ? 'https://api.example.com' : 'https://mcp.example.com/mcp'}
                value={draft.upstream}
                onChange={(event) => change({ upstream: event.target.value })}
              />
            )}
          </Field>
          {features.audience && (
            <Field
              label={t('Audience', 'オーディエンス')}
              hint={t(
                'The aud value your identity provider issues. When empty, it is the MCP server URL.',
                'IdP が発行するトークンの aud の値です。空ならMCP サーバーの URL です。',
              )}
            >
              {(control) => (
                <Input
                  {...control}
                  value={draft.audience}
                  onChange={(event) => change({ audience: event.target.value })}
                />
              )}
            </Field>
          )}
        </FormSection>
        <FormSection
          title={t('Scopes', 'スコープ')}
          description={t(
            'Optional. Define scopes only when some users or agents may use only some of the tools, for example docs.read and docs.write. When empty, a token for this MCP server can call every tool.',
            '省略できます。ユーザーやエージェントによって使えるツールを分けるときだけ、docs.read と docs.write のような名前を決めます。空なら、この MCP サーバー宛てのトークンで、すべてのツールを呼び出せます。',
          )}
        >
          <Field
            label={t('Scopes', 'スコープ')}
            hint={t(
              'Separate with spaces. Define the same scopes in your identity provider.',
              '空白で区切ります。IdP にも同じスコープを登録します。',
            )}
          >
            {(control) => (
              <ScopesInput
                {...control}
                placeholder="docs.read docs.write"
                value={draft.scopes}
                onChange={(event) => change({ scopes: event.target.value })}
              />
            )}
          </Field>
        </FormSection>
        <FormSection
          title={t('Tool policies', 'ツールのポリシー')}
          description={t(
            'Choose the scopes each tool requires. A tool without a policy requires every scope of this MCP server.',
            'ツールごとに、必要なスコープを選びます。ポリシーのないツールは、この MCP サーバーのすべてのスコープを求めます。',
          )}
        >
          <ToolPolicies
            policies={draft.policies}
            onChange={(policies) => change({ policies })}
            declared={declaredScopes(draft)}
            loadTools={loadTools}
          />
        </FormSection>
        <FormSection
          title={t('Authentication to the server', '接続先への認証')}
          description={t(
            'Required for a REST API. For an MCP server, set this only when the server itself asks for credentials.',
            'REST API では必須です。MCP サーバーでは、そのサーバーが認証を求めるときだけ設定します。',
          )}
        >
          {connectors.length > 0 || draft.connectorID ? (
            <Field
              label={t('OAuth client', 'OAuth クライアント')}
              hint={t(
                'Calls are sent with the account that each user connected.',
                'ユーザーがそれぞれ接続したアカウントで、呼び出しを送ります。',
              )}
            >
              {(control) => (
                <Select
                  {...control}
                  value={draft.connectorID}
                  onValueChange={(connectorID) => change({ connectorID })}
                  options={[
                    { value: '', label: t('Not used', '使わない') },
                    ...connectors.map(({ id, name }) => ({ value: id, label: name })),
                  ]}
                />
              )}
            </Field>
          ) : (
            <Muted>
              {t(
                'To use an external service such as GitHub on behalf of each user, first ',
                'GitHub などの外部サービスをユーザー本人として使うには、先に ',
              )}
              <Link to="oauth-clients/-new">
                {t('add an OAuth client', 'OAuth クライアントを登録')}
              </Link>
              {t('.', 'します。')}
            </Muted>
          )}
          {features.downstream && (
            <Field
              label={t('Audience after token exchange', 'トークン交換後のオーディエンス')}
              hint={t(
                'Exchange the token of the caller for one with this destination.',
                '呼び出し元のトークンを、この宛先のものに交換して送ります。',
              )}
            >
              {(control) => (
                <Input
                  {...control}
                  type="url"
                  value={draft.downstreamResource}
                  onChange={(event) => change({ downstreamResource: event.target.value })}
                />
              )}
            </Field>
          )}
        </FormSection>
      </Form>
    </Page>
  )
}
