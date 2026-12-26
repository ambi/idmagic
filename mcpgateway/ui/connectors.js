// コネクタの一覧、詳細、登録、編集と、利用者の接続である。
import {
  alertArea,
  api,
  badge,
  button,
  card,
  choice,
  confirmDeletion,
  copyable,
  definitions,
  el,
  field,
  form,
  link,
  list,
  load,
  mono,
  notFound,
  notify,
  page,
  paneActions,
  radios,
  run,
  section,
  state,
  t,
  table,
  view,
  words,
} from './lib.js'

const heading = () => t('OAuth clients', 'OAuth クライアント')
const statusBadge = (item) =>
  item.status === 'active' ? badge(t('Active', '有効'), 'good') : badge(t('Disabled', '無効'))
const redirectURI = (item) => `${state.session.connections_url}/${item.id}/callback`

let go
export const useNavigation = (navigate) => {
  go = navigate
}

function removeConnector(item, done) {
  confirmDeletion({
    target: item.name,
    description: t(
      'Every user’s connection to this service is also deleted. This cannot be undone.',
      'このサービスに接続した、全ユーザーのアカウントの接続も削除します。元に戻せません。',
    ),
    action: async () => {
      await api('DELETE', `connectors/${item.id}`)
      await load()
    },
    done,
  })
}

export function connectorList() {
  page(
    {
      title: heading(),
      description: t(
        'OAuth clients that you created at external services such as GitHub. Users connect their own accounts, and the gateway calls the service as that user.',
        'GitHub などの外部サービスで作った OAuth クライアントです。ユーザーが自分のアカウントを接続すると、Gateway はそのユーザーとして外部サービスを呼び出します。',
      ),
      actions: [
        link(t('Add an OAuth client', 'OAuth クライアントを登録'), 'oauth-clients/-new', 'primary'),
      ],
    },
    list({
      columns: [
        t('Name', '名前'),
        t('Token endpoint', 'トークンエンドポイント'),
        t('Status', '状態'),
      ],
      items: state.connectors,
      label: (item) => item.name,
      cells: (item) => [mono(item.token_endpoint), statusBadge(item)],
      pane: (item) => [
        el('div', { class: 'between' }, el('h2', {}, item.name), statusBadge(item)),
        el('br'),
        definitions([
          [t('Client ID', 'クライアント ID'), mono(item.client_id)],
          [t('Scopes', 'スコープ'), mono(item.allowed_scopes.join(' '))],
        ]),
        paneActions(`oauth-clients/${item.id}`, () => removeConnector(item, connectorList)),
      ],
      empty: [
        t('No OAuth clients yet.', 'OAuth クライアントはまだありません。'),
        t(
          'You need one only when an MCP server or a REST API asks each user for credentials.',
          'MCP サーバーか REST API が、ユーザーごとの認証を求めるときだけ必要です。',
        ),
      ],
    }),
  )
}

export function connectorDetail(id) {
  const item = state.connectors.find((other) => other.id === id)
  if (!item) return notFound(heading(), 'oauth-clients')
  page(
    {
      trail: [[heading(), 'oauth-clients']],
      title: item.name,
      actions: [
        link(t('Edit', '編集'), `oauth-clients/${item.id}/edit`, 'primary'),
        button(
          t('Delete', '削除'),
          () => removeConnector(item, () => go('oauth-clients')),
          'danger',
        ),
      ],
    },
    card(
      el('h2', {}, t('Redirect URI', 'リダイレクト URI')),
      el(
        'p',
        { class: 'muted' },
        t(
          'Register this URL with the OAuth client at the external service.',
          '外部サービスの OAuth クライアントに、この URL を登録します。',
        ),
      ),
      copyable(redirectURI(item)),
    ),
    card(
      el('h2', {}, t('Settings', '設定')),
      definitions(
        [
          [t('Status', '状態'), statusBadge(item)],
          item.issuer && [t('Issuer', '発行者'), mono(item.issuer)],
          [t('Authorization endpoint', '認可エンドポイント'), mono(item.authorization_endpoint)],
          [t('Token endpoint', 'トークンエンドポイント'), mono(item.token_endpoint)],
          [
            t('Revocation endpoint', '失効エンドポイント'),
            item.revocation_endpoint && mono(item.revocation_endpoint),
          ],
          [t('Client ID', 'クライアント ID'), mono(item.client_id)],
          [t('Client authentication', 'クライアント認証'), mono(item.token_endpoint_auth_method)],
          [t('Scopes', 'スコープ'), mono(item.allowed_scopes.join(' '))],
        ],
        true,
      ),
    ),
  )
}

// 外部サービスの登録の初期値。スコープは、読み取りの一つの用途だけを許す最小の値にする (REQ-UPSTREAMOAUTH-019)。
const template = (
  name,
  authorization_endpoint,
  token_endpoint,
  revocation_endpoint,
  ...allowed_scopes
) => ({
  name,
  status: 'active',
  authorization_endpoint,
  token_endpoint,
  revocation_endpoint,
  client_id: '',
  token_endpoint_auth_method: 'client_secret_post',
  allowed_scopes,
})
const templates = [
  // access_type=offline がなければ更新トークンを返さず、prompt=consent がなければ再連携で返さない。
  template(
    'Google Workspace',
    'https://accounts.google.com/o/oauth2/v2/auth?access_type=offline&prompt=consent',
    'https://oauth2.googleapis.com/token',
    'https://oauth2.googleapis.com/revoke',
    'https://www.googleapis.com/auth/calendar.readonly',
  ),
  // offline_access は更新トークンを得るために要り、応答の scope には現れない。
  template(
    'Microsoft 365',
    'https://login.microsoftonline.com/organizations/oauth2/v2.0/authorize',
    'https://login.microsoftonline.com/organizations/oauth2/v2.0/token',
    '',
    'offline_access',
    'User.Read',
  ),
  // 利用者のトークンを最上位の access_token で返す、利用者専用の流れを使う。
  template(
    'Slack',
    'https://slack.com/oauth/v2_user/authorize',
    'https://slack.com/api/oauth.v2.user.access',
    '',
    'search:read.public',
  ),
  template(
    'GitHub',
    'https://github.com/login/oauth/authorize',
    'https://github.com/login/oauth/access_token',
    '',
    'read:user',
  ),
  template(
    'Box',
    'https://account.box.com/api/oauth2/authorize',
    'https://api.box.com/oauth2/token',
    'https://api.box.com/oauth2/revoke',
    'root_readonly',
  ),
]
const custom = {
  name: '',
  status: 'active',
  authorization_endpoint: '',
  token_endpoint: '',
  revocation_endpoint: '',
  client_id: '',
  token_endpoint_auth_method: 'client_secret_basic',
  allowed_scopes: [],
}

const discoveryFailures = {
  authentication_not_required: () =>
    t(
      'The server did not ask for credentials. It may not need an OAuth client.',
      'この MCP サーバーは認証を求めませんでした。OAuth クライアントが要らない可能性があります。',
    ),
  metadata_not_found: () =>
    t(
      'The server does not publish which authorization server it uses.',
      'この MCP サーバーは、使う認可サーバーを公開していません。',
    ),
  metadata_invalid: () =>
    t(
      "The server's metadata could not be read.",
      'この MCP サーバーのメタデータを読めませんでした。',
    ),
  resource_mismatch: () =>
    t(
      "The server's metadata describes a different resource.",
      'この MCP サーバーのメタデータが、別のリソースを示しています。',
    ),
  authorization_server_metadata_not_found: () =>
    t(
      'The authorization server does not publish its metadata.',
      '認可サーバーがメタデータを公開していません。',
    ),
  authorization_server_metadata_invalid: () =>
    t(
      "The authorization server's metadata cannot be used.",
      '認可サーバーのメタデータを使えません。',
    ),
  issuer_mismatch: () =>
    t(
      "The issuer in the authorization server's metadata does not match.",
      '認可サーバーのメタデータの発行者が一致しません。',
    ),
  pkce_not_supported: () =>
    t(
      'The authorization server does not declare support for PKCE (S256).',
      '認可サーバーが PKCE（S256）への対応を宣言していません。',
    ),
  unreachable: () =>
    t(
      'The server could not be reached. Check the URL.',
      '接続できませんでした。URL を確かめてください。',
    ),
}

const trail = () => [[heading(), 'oauth-clients']]

// connectorNew は、MCP サーバーから検出するか、値を入力するかで始める。
export function connectorNew() {
  const target = el('input', {
    type: 'url',
    required: true,
    placeholder: 'https://mcp.example.com/mcp',
  })
  const alert = alertArea()
  const discover = el('button', { type: 'submit', class: 'primary' }, t('Discover', '検出'))
  const discovery = el(
    'form',
    {
      class: 'stack',
      onsubmit: (event) => {
        event.preventDefault()
        run(discover, alert, async () => {
          const upstream = target.value.trim()
          const found = await api('POST', 'discoveries', { url: upstream })
          if (found.authorization_server)
            return discoveredForm(upstream, found.authorization_server)
          if (found.authentication === 'tenant_token') {
            alert.replaceChildren(
              el(
                'p',
                { class: 'alert' },
                t(
                  'This server accepts tokens from your own identity provider, so it needs no OAuth client.',
                  'この MCP サーバーは、このテナントの IdP のトークンを受け付けます。OAuth クライアントは要りません。',
                ),
              ),
            )
            return
          }
          throw new Error(
            `${discoveryFailures[found.failure]()} ${t('Choose “Enter the values” instead.', '「値を入力する」を選んでください。')}`,
          )
        })
      },
    },
    field(t('MCP server URL of the external service', '外部サービスの MCP サーバーの URL'), target),
    alert,
    el('div', {}, discover),
  )
  const services = el(
    'div',
    { class: 'choices' },
    templates.map((item) => button(item.name, () => connectorEditor(undefined, item))),
    button(t('Another service', 'ほかのサービス'), () => connectorEditor(undefined, custom)),
  )
  const show = (value) => {
    services.hidden = value !== 'service'
    discovery.hidden = value !== 'discover'
  }
  const start = radios(
    t('How to set it up', '設定の方法'),
    [
      [
        'discover',
        t('Discover from an MCP server', 'MCP サーバーから検出する'),
        t(
          'The gateway finds where users sign in and, when the service allows it, registers the OAuth client for you.',
          'ユーザーのログイン先を Gateway が調べます。サービスが対応していれば、OAuth クライアントの登録も自動で済みます。',
        ),
      ],
      [
        'service',
        t('Enter the values', '値を入力する'),
        t(
          'Create an OAuth client at the service and enter its values. Use this for a REST API.',
          '外部サービスで OAuth クライアントを作り、その値を入力します。REST API で使うときは、こちらです。',
        ),
      ],
    ],
    'discover',
    show,
  )
  show('discover')
  page(
    { trail: trail(), title: t('Add an OAuth client', 'OAuth クライアントの登録') },
    card(start.node, services, discovery),
  )
}

const readOnly = (label, value) =>
  field(label, el('input', { readonly: true, value: value || '—' }))

async function openCreated(id) {
  await go(`oauth-clients/${id}`)
  notify(
    t(
      'Added the OAuth client. Register the redirect URI at the service.',
      'OAuth クライアントを登録しました。外部サービスにリダイレクト URI を登録してください。',
    ),
  )
}

function discoveredForm(upstream, server) {
  const automatic = server.registration_method !== 'manual'
  const name = el('input', { required: true, value: new URL(upstream).hostname })
  const id = el('input', { required: !automatic })
  const secret = el('input', {
    type: 'password',
    autocomplete: 'new-password',
    required: !automatic,
  })
  const scopes = el('input', { value: server.scopes.join(' ') })
  page(
    { trail: trail(), title: t('Confirm the authorization server', '認可サーバーの確認') },
    form({
      cancel: 'oauth-clients',
      submitLabel: t('Add', '登録'),
      sections: [
        section(
          t('Discovered authorization server', '検出した認可サーバー'),
          t(
            'Users will be sent to this authorization server. Add it only if you trust it.',
            'ユーザーをこの認可サーバーへ案内します。信頼できる場合だけ登録してください。',
          ),
          readOnly(t('Issuer', '発行者'), server.issuer),
          readOnly(
            t('Authorization endpoint', '認可エンドポイント'),
            server.authorization_endpoint,
          ),
          readOnly(t('Token endpoint', 'トークンエンドポイント'), server.token_endpoint),
          readOnly(t('Revocation endpoint', '失効エンドポイント'), server.revocation_endpoint),
        ),
        section(
          t('OAuth client', 'OAuth クライアント'),
          null,
          field(t('Name', '名前'), name),
          field(
            t('Client ID', 'クライアント ID'),
            id,
            automatic
              ? t('Leave empty to register automatically.', '空なら自動で登録します。')
              : t(
                  'This authorization server does not register clients automatically.',
                  'この認可サーバーは、クライアントを自動で登録しません。',
                ),
          ),
          field(t('Client secret', 'クライアントシークレット'), secret),
          field(
            t('Scopes', 'スコープ'),
            scopes,
            t(
              'Separate with spaces. Remove the scopes your agents do not need.',
              '空白で区切ります。エージェントに要らないスコープは消してください。',
            ),
          ),
        ),
      ],
      submit: async () =>
        openCreated(
          (
            await api('POST', 'connectors/discovered', {
              name: name.value.trim(),
              upstream,
              issuer: server.issuer,
              allowed_scopes: words(scopes.value),
              ...(id.value.trim() ? { client_id: id.value.trim() } : {}),
              ...(secret.value ? { client_secret: secret.value } : {}),
            })
          ).id,
        ),
    }),
  )
  view.focus()
}

export function connectorForm(id) {
  const current = state.connectors.find((other) => other.id === id)
  if (!current) return notFound(heading(), 'oauth-clients')
  connectorEditor(current, current)
}

function connectorEditor(current, item) {
  // 検出した認可サーバーと、自動で登録したクライアントは変えられない (REQ-UPSTREAMOAUTH-021)。
  const bound = Boolean(item.issuer)
  const registered = bound && item.registration_method !== 'manual'
  const text = (name, props = {}) => el('input', { required: true, value: item[name], ...props })
  const inputs = {
    name: text('name'),
    client_id: text('client_id', { readonly: registered }),
    authorization_endpoint: text('authorization_endpoint', { type: 'url', readonly: bound }),
    token_endpoint: text('token_endpoint', { type: 'url', readonly: bound }),
    revocation_endpoint: text('revocation_endpoint', {
      type: 'url',
      required: false,
      readonly: bound,
    }),
  }
  const status = choice(
    [
      ['active', t('Active', '有効')],
      ['disabled', t('Disabled', '無効')],
    ],
    item.status,
  )
  const secret = el('input', { type: 'password', autocomplete: 'new-password', required: !current })
  const method = choice(
    [
      ['client_secret_basic', 'client_secret_basic'],
      ['client_secret_post', 'client_secret_post'],
      ...(item.token_endpoint_auth_method === 'none' ? [['none', 'none']] : []),
    ],
    item.token_endpoint_auth_method,
  )
  method.disabled = registered
  const scopes = el('input', { value: item.allowed_scopes.join(' ') })
  page(
    {
      trail: [...trail(), ...(current ? [[current.name, `oauth-clients/${current.id}`]] : [])],
      title: current
        ? t('Edit the OAuth client', 'OAuth クライアントの編集')
        : t('Add an OAuth client', 'OAuth クライアントの登録'),
    },
    form({
      cancel: current ? `oauth-clients/${current.id}` : 'oauth-clients',
      submitLabel: current ? t('Save', '保存') : t('Add', '登録'),
      sections: [
        section(
          t('OAuth client', 'OAuth クライアント'),
          current
            ? null
            : t(
                'Create an OAuth client at the external service, then enter its values. You get the redirect URI after you add it here.',
                '外部サービスで OAuth クライアントを作り、その値を入力します。リダイレクト URI は、登録した後に示します。',
              ),
          field(t('Name', '名前'), inputs.name),
          current ? field(t('Status', '状態'), status) : null,
          field(t('Client ID', 'クライアント ID'), inputs.client_id),
          registered
            ? el(
                'p',
                { class: 'muted' },
                t(
                  'The gateway registered this client automatically.',
                  'このクライアントは、Gateway が自動で登録しました。',
                ),
              )
            : field(
                t('Client secret', 'クライアントシークレット'),
                secret,
                current
                  ? t(
                      'Leave empty to keep the saved secret. It cannot be shown.',
                      '空なら保存済みの値を保ちます。保存済みの値は表示できません。',
                    )
                  : undefined,
              ),
          field(t('Scopes', 'スコープ'), scopes, t('Separate with spaces.', '空白で区切ります。')),
        ),
        section(
          t('Authorization server', '認可サーバー'),
          null,
          bound ? readOnly(t('Issuer', '発行者'), item.issuer) : null,
          field(t('Authorization endpoint', '認可エンドポイント'), inputs.authorization_endpoint),
          field(t('Token endpoint', 'トークンエンドポイント'), inputs.token_endpoint),
          field(
            t('Revocation endpoint', '失効エンドポイント'),
            inputs.revocation_endpoint,
            t('Optional.', '省略できます。'),
          ),
          field(t('Client authentication', 'クライアント認証'), method),
        ),
      ],
      submit: async () => {
        const body = {
          ...Object.fromEntries(
            Object.entries(inputs).map(([name, input]) => [name, input.value.trim()]),
          ),
          status: current ? status.value : 'active',
          token_endpoint_auth_method: method.value,
          allowed_scopes: words(scopes.value),
          ...(secret.value && { client_secret: secret.value }),
        }
        if (!current) return openCreated((await api('POST', 'connectors', body)).id)
        await api('PUT', `connectors/${current.id}`, { version: current.version, ...body })
        await go(`oauth-clients/${current.id}`)
        notify(t('Saved.', '保存しました。'))
      },
    }),
  )
  view.focus()
}

export async function connectionList() {
  const { connections } = await api('GET', 'connections')
  page(
    {
      title: t('Connected accounts', '接続済みアカウント'),
      description: t(
        'Accounts at external services that users connected to the gateway. Delete them when a user leaves.',
        'ユーザーが Gateway に接続した、外部サービスのアカウントです。ユーザーが組織を離れたときに削除します。',
      ),
    },
    card(
      el('h2', {}, t('Page where users connect accounts', 'ユーザーがアカウントを接続する画面')),
      copyable(state.session.connections_url),
    ),
    connections.length
      ? el(
          'div',
          { class: 'card' },
          table(
            [
              t('User', 'ユーザー'),
              t('OAuth clients', 'OAuth クライアント'),
              t('Last used', '最後の利用'),
              '',
            ],
            connections.map((item) => [
              item.subject || item.user_id,
              item.connectors.join(', '),
              item.last_used_at ? new Date(item.last_used_at).toLocaleString() : '—',
              button(
                t('Delete all', 'すべて削除'),
                () =>
                  confirmDeletion({
                    target: item.subject || item.user_id,
                    description: t(
                      'Disconnects every account of this user. The user must connect again.',
                      'このユーザーの接続済みアカウントをすべて削除します。使うには、本人がもう一度接続する必要があります。',
                    ),
                    action: () => api('DELETE', `connections/${item.user_id}`),
                    done: connectionList,
                  }),
                'danger small',
              ),
            ]),
          ),
        )
      : el(
          'div',
          { class: 'card empty' },
          el('p', {}, t('No connected accounts yet.', '接続済みアカウントはまだありません。')),
        ),
  )
}
