// 設定の値は文字としてだけ描く。HTML を組み立てる API（innerHTML など）を使わない。
const base = location.pathname.replace(/\/$/, '')
const japanese = navigator.language.toLowerCase().startsWith('ja')
const t = (en, ja) => (japanese ? ja : en)
document.documentElement.lang = japanese ? 'ja' : 'en'

const view = document.getElementById('view')
const notice = document.getElementById('notice')
let session
let version = 0
let settings = { upstreams: [], aggregations: [] }
let connectors = []

function el(tag, props = {}, ...children) {
  const node = document.createElement(tag)
  for (const [name, value] of Object.entries(props)) {
    if (value === undefined || value === false) continue
    if (name.startsWith('on')) node.addEventListener(name.slice(2), value)
    else if (name === 'value') node.value = value
    else if (name === 'checked') node.checked = value
    else node.setAttribute(name, value === true ? '' : value)
  }
  node.append(...children.flat().filter((child) => child !== null && child !== undefined))
  return node
}
const button = (text, onclick, kind = '') => el('button', { type: 'button', class: kind, onclick }, text)

function show(message, bad = false) {
  notice.textContent = message
  notice.classList.toggle('bad', bad)
  notice.hidden = message === ''
}

async function api(method, path, body) {
  const headers = { 'X-CSRF-Token': session?.csrf ?? '' }
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  const response = await fetch(`${base}/api/${path}`, { method, headers, body: body === undefined ? undefined : JSON.stringify(body) })
  if (response.status === 401) {
    location.assign(`${base}/login`)
    throw new Error(t('Your session has ended. Log in again.', 'セッションが終わりました。もう一度ログインしてください。'))
  }
  if (response.status === 204) return undefined
  const result = await response.json().catch(() => ({}))
  if (!response.ok) throw new Error(explain(result.error ?? {}))
  return result
}

function explain(error) {
  switch (error.code) {
    case 'conflict':
      return t('Another change was saved first, or the name is already used. Reload the screen and try again.', 'ほかの変更が先に保存されたか、名前が使われています。画面を再読み込みしてやり直してください。')
    case 'connector_in_use':
      return t('These upstreams use the connector: ', '次の上流がコネクタを使っています：') + (error.paths ?? []).join(', ')
    case 'authorization_server_changed':
      return t('The authorization server is no longer the one you confirmed. Discover it again.', '認可サーバーが、確かめたものと違います。もう一度検出してください。')
    case 'client_registration_failed':
      return t('The authorization server did not register the client. Register one at the service, then enter its client ID and secret.', '認可サーバーがクライアントを登録しませんでした。外部サービスで登録し、クライアント ID とシークレットを入力してください。')
    case 'too_many_requests':
      return t('Too many requests. Wait a minute, then try again.', '要求が多すぎます。1 分待ってからやり直してください。')
    case 'unavailable':
      return t('The operation could not be completed. Try again later.', '操作を完了できませんでした。時間をおいてやり直してください。')
    case 'invalid_settings':
    case 'invalid_connector':
    case 'invalid_request':
      return t('The input was not saved: ', '保存できませんでした：') + error.message
    default:
      return error.message ?? t('The request failed.', '要求が失敗しました。')
  }
}

// 操作の間はボタンを止め、二重の送信を防ぐ。
async function run(target, action) {
  const buttons = [...document.querySelectorAll('button')].filter((item) => !item.disabled)
  for (const item of buttons) item.disabled = true
  try {
    await action()
  } catch (error) {
    show(error.message, true)
  } finally {
    for (const item of buttons) item.disabled = false
    if (target?.isConnected) target.focus({ preventScroll: true })
  }
}

async function load() {
  const [saved, listed] = await Promise.all([api('GET', 'settings'), api('GET', 'connectors')])
  version = saved.version
  settings = saved.settings
  connectors = listed.connectors
}

async function saveSettings(next) {
  const saved = await api('PUT', 'settings', { version, settings: next })
  version = saved.version
  settings = saved.settings
}

const words = (text) => text.split(/[\s,]+/).filter(Boolean)
const lines = (text) => text.split('\n').map((line) => line.trim()).filter(Boolean)

function field(label, input, hint) {
  return el('label', {}, label, hint ? el('small', {}, hint) : null, input)
}
function check(label, checked) {
  const input = el('input', { type: 'checkbox', checked })
  return { input, node: el('label', { class: 'check' }, input, label) }
}
function choice(options, selected) {
  return el('select', {}, options.map(([value, label]) => el('option', { value, selected: value === selected }, label)))
}

// 行を足したり消したりできる一覧。make は初期値から { node, read } を作る。
function repeated(items, addLabel, make) {
  const rows = []
  const list = el('div')
  const add = (item) => {
    const row = make(item)
    const holder = el('div', { class: 'item' }, row.node, el('div', { class: 'actions' }, button(t('Remove', '取り除く'), () => {
      rows.splice(rows.indexOf(row), 1)
      holder.remove()
    }, 'danger')))
    rows.push(row)
    list.append(holder)
    return holder
  }
  for (const item of items) add(item)
  return {
    node: el('div', {}, list, el('div', { class: 'actions' }, button(addLabel, () => add(undefined).querySelector('input, select, textarea')?.focus()))),
    add,
    read: () => rows.map((row) => row.read()),
  }
}

function heading(title, ...actions) {
  return el('div', { class: 'bar' }, el('h2', {}, title), el('div', {}, actions))
}
function table(columns, rows, empty) {
  if (rows.length === 0) return el('p', { class: 'muted' }, empty)
  return el('div', { class: 'scroll' }, el('table', {},
    el('thead', {}, el('tr', {}, columns.map((column) => el('th', { scope: 'col' }, column)))),
    el('tbody', {}, rows.map((cells) => el('tr', {}, cells.map((cell, index) => el('td', { class: index === cells.length - 1 ? 'end' : undefined }, cell)))))))
}
function form(title, body, submit, done) {
  const node = el('form', {
    onsubmit: (event) => {
      event.preventDefault()
      run(event.submitter, async () => {
        await submit()
        done()
        show(t('Saved.', '保存しました。'))
      })
    },
  }, heading(title), body, el('div', { class: 'actions' }, el('button', { type: 'submit', class: 'primary' }, t('Save', '保存する')), button(t('Cancel', 'キャンセル'), () => { show(''); done() })))
  view.replaceChildren(node)
  show('')
  view.focus()
}
function remove(question, action, done) {
  if (!confirm(question)) return
  run(null, async () => {
    await action()
    done()
    show(t('Deleted.', '削除しました。'))
  })
}

function upstreams() {
  view.replaceChildren(heading(t('Upstreams', '上流'), button(t('Add an upstream', '上流を追加する'), () => editUpstream(-1), 'primary')),
    table([t('Public URL', '公開 URL'), t('Upstream', '接続先'), t('Tools with rules', '規則のあるツール'), ''],
      settings.upstreams.map((item, index) => [
        session.mcp_base_url + item.path, item.upstream, Object.keys(item.tools ?? {}).join(', ') || '—',
        el('span', {}, button(t('Edit', '編集'), () => editUpstream(index)), ' ', button(t('Delete', '削除'), () => remove(
          t(`Delete the upstream "${item.path}"? Clients can no longer use its URL.`, `上流「${item.path}」を削除しますか。クライアントはこの URL を使えなくなります。`),
          () => saveSettings({ ...settings, upstreams: settings.upstreams.toSpliced(index, 1) }), upstreams), 'danger')),
      ]), t('No upstream is registered yet. Add an MCP server or a REST API to protect.', '上流はまだありません。保護する MCP サーバーか REST API を追加してください。')))
}

function limitRow(limit = { max_requests: 10, window_seconds: 60 }) {
  const user = check(t('Count each user separately', '利用者ごとに数える'), limit.by?.includes('user') ?? false)
  const agent = check(t('Count each agent separately', 'Agent ごとに数える'), limit.by?.includes('agent') ?? false)
  const max = el('input', { type: 'number', min: 1, required: true, value: limit.max_requests })
  const seconds = el('input', { type: 'number', min: 1, required: true, value: limit.window_seconds })
  return {
    node: el('div', { class: 'columns' }, field(t('Calls', '回数'), max), field(t('Window (seconds)', '時間の窓（秒）'), seconds), user.node, session.features.agent ? agent.node : null),
    read: () => {
      const by = [user.input.checked && 'user', session.features.agent && agent.input.checked && 'agent'].filter(Boolean)
      return { ...(by.length ? { by } : {}), max_requests: max.valueAsNumber, window_seconds: seconds.valueAsNumber }
    },
  }
}

function ruleRow([name, rule] = ['', {}]) {
  const tool = el('input', { required: true, value: name })
  const scopes = el('input', { value: (rule.scopes ?? []).join(' ') })
  const deny = el('input', { value: rule.deny_when ?? '' })
  const approve = check(t('Always require human approval', '常に人の承認を求める'), rule.require_approval ?? false)
  const approveWhen = el('input', { value: rule.require_approval_when ?? '' })
  const limits = repeated(rule.limits ?? [], t('Add a limit', '上限を追加する'), limitRow)
  return {
    node: el('div', {},
      field(t('Tool name', 'ツール名'), tool),
      field(t('Required scopes', '必要なスコープ'), scopes, t('Separate with spaces. When empty, every scope of the upstream is required, as for a tool without a rule.', '空白で区切ります。空なら、規則のないツールと同じく、上流のすべてのスコープを求めます。')),
      field(t('Deny when (CEL)', '拒否する条件（CEL）'), deny),
      session.features.approval ? [approve.node, field(t('Require approval when (CEL)', '承認を求める条件（CEL）'), approveWhen)] : null,
      el('p', { class: 'field' }, t('Limits', '上限')), limits.node),
    read: () => {
      const result = {}
      if (words(scopes.value).length) result.scopes = words(scopes.value)
      if (deny.value.trim()) result.deny_when = deny.value.trim()
      if (session.features.approval && approve.input.checked) result.require_approval = true
      if (session.features.approval && approveWhen.value.trim()) result.require_approval_when = approveWhen.value.trim()
      const counted = limits.read()
      if (counted.length) result.limits = counted
      if (!Object.keys(result).length) {
        throw new Error(t(`The rule for "${tool.value.trim()}" sets nothing. Enter scopes, a condition or a limit, or remove the rule.`, `「${tool.value.trim()}」の規則に何も設定されていません。スコープ、条件、上限のどれかを入力するか、規則を取り除いてください。`))
      }
      return [tool.value.trim(), result]
    },
  }
}

const toolFailures = {
  connection_required: () => t(`Connect your own account to the external service first: ${session.connections_url}`, `先に、あなた自身のアカウントで外部サービスに接続してください：${session.connections_url}`),
  unauthorized: () => t('The upstream requires credentials. Enter the tool names yourself.', '上流が認証を求めました。ツール名を手で入力してください。'),
  forbidden: () => t('The upstream or the connector refused the request. Enter the tool names yourself.', '上流かコネクタが要求を拒否しました。ツール名を手で入力してください。'),
  unreachable: () => t('The upstream could not be reached. Check the URL.', '上流に接続できませんでした。URL を確かめてください。'),
  invalid_response: () => t('The upstream did not return a usable tool list. Enter the tool names yourself.', '上流から使えるツールの一覧が返りませんでした。ツール名を手で入力してください。'),
}

// 上流から取得した名前を候補として並べ、選んだものを規則の行に加える。
function toolCandidates(request, rules) {
  const list = el('div', { 'aria-live': 'polite' })
  const fetchNames = button(t('Fetch tool names from the upstream', '上流からツール名を取得する'), () => run(fetchNames, async () => {
    show('')
    const { upstream, connector_id } = request()
    if (!upstream) throw new Error(t('Enter the upstream URL first.', '先に接続先の URL を入力してください。'))
    const listed = await api('POST', 'tool-listings', { upstream, ...(connector_id ? { connector_id } : {}) })
    if (listed.status !== 'fetched') throw new Error(toolFailures[listed.status]())
    const named = new Set(rules.read().map(([name]) => name))
    const candidates = (listed.tools ?? []).filter((tool) => !named.has(tool.name))
    list.replaceChildren(
      el('p', { class: 'muted' }, candidates.length
        ? t('Choose a tool to add its rule. Hints come from the upstream; decide the scopes yourself.', 'ツールを選ぶと規則の行を加えます。注釈は上流の自己申告なので、スコープは自分で決めてください。')
        : t('Every tool the upstream returned already has a rule.', '上流が返したツールには、すべて規則があります。')),
      listed.complete ? '' : el('p', { class: 'muted' }, t('The list is incomplete. Other tools may exist.', '一覧は途中までです。ほかにもツールがある可能性があります。')),
      el('div', { class: 'actions' }, candidates.map((tool) => {
        const hint = tool.destructive_hint ? t(' (destructive)', '（破壊的）') : tool.read_only_hint ? t(' (read-only)', '（読み取り専用）') : ''
        const add = button(tool.name + hint, () => {
          rules.add([tool.name, {}])
          add.remove()
        })
        if (tool.title) add.title = tool.title
        return add
      })))
  }))
  return el('div', {}, el('div', { class: 'actions' }, fetchNames), list)
}

function operationRow(selection = { operation_id: '', name: '', description: '' }) {
  const id = el('input', { required: true, value: selection.operation_id })
  const name = el('input', { required: true, value: selection.name })
  const description = el('input', { required: true, value: selection.description })
  return {
    node: el('div', { class: 'columns' }, field('operationId', id), field(t('Tool name', 'ツール名'), name), field(t('Description', '説明'), description)),
    read: () => ({ operation_id: id.value.trim(), name: name.value.trim(), description: description.value.trim() }),
  }
}

function editUpstream(index) {
  const current = settings.upstreams[index] ?? { path: '', upstream: '', scopes: [] }
  const path = el('input', { required: true, pattern: '[a-z0-9]([a-z0-9\\-]{0,61}[a-z0-9])?', value: current.path })
  const target = el('input', { type: 'url', required: true, value: current.upstream })
  const audience = el('input', { value: current.audience ?? '' })
  const scopes = el('input', { value: (current.scopes ?? []).join(' ') })
  const connector = choice([['', t('None', '使わない')], ...connectors.map((item) => [item.id, item.name])], current.connector_id ?? '')
  const downstream = el('input', { type: 'url', value: current.downstream_resource ?? '' })
  const rules = repeated(Object.entries(current.tools ?? {}), t('Add a rule', '規則を追加する'), ruleRow)
  const rest = check(t('Publish REST operations as tools', 'REST の操作をツールとして公開する'), current.rest !== undefined)
  const openapi = el('textarea', { value: current.rest?.openapi ?? '' })
  const operations = repeated(current.rest?.tools ?? [], t('Add an operation', '操作を追加する'), operationRow)
  const candidates = toolCandidates(() => ({ upstream: target.value.trim(), connector_id: connector.value }), rules)
  candidates.hidden = rest.input.checked
  const restFields = el('div', { hidden: !rest.input.checked }, field('OpenAPI (JSON)', openapi), operations.node)
  rest.input.addEventListener('change', () => {
    restFields.hidden = !rest.input.checked
    candidates.hidden = rest.input.checked
  })
  form(index < 0 ? t('Add an upstream', '上流を追加する') : t('Edit the upstream', '上流を編集する'), el('div', {},
    field(t('Public path', '公開パス'), path, t(`Clients connect to ${session.mcp_base_url}<path>. Use lowercase letters, digits and hyphens.`, `クライアントは ${session.mcp_base_url}<公開パス> へ接続します。英小文字、数字、ハイフンを使います。`)),
    field(t('Upstream URL', '接続先の URL'), target, t('The MCP endpoint, or the base URL of the REST API.', 'MCP の入口か、REST API の基底 URL です。')),
    session.features.audience ? field(t('Token audience', 'トークンの宛先'), audience, t('The aud value your identity provider issues. When empty, it is the public URL.', 'IdP が発行するトークンの aud の値です。空なら公開 URL です。')) : null,
    field(t('Scopes', 'スコープ'), scopes, t('Every scope this upstream uses, separated with spaces.', 'この上流で使うすべてのスコープを、空白で区切ります。')),
    field(t('Connector', 'コネクタ'), connector, t("Send each user's own connection to the external service.", '外部サービスへ、利用者本人の接続で送ります。')),
    session.features.downstream ? field(t('Downstream resource', '下流のリソース'), downstream, t('Exchange the token for one with this audience.', 'トークンを、この宛先のものに差し替えます。')) : null,
    el('fieldset', {}, el('legend', {}, t('Rules for tools', 'ツールの規則')), candidates, rules.node),
    el('fieldset', {}, el('legend', {}, 'REST API'), rest.node, restFields)),
  async () => {
    const next = { path: path.value.trim(), upstream: target.value.trim(), scopes: words(scopes.value) }
    if (audience.value.trim()) next.audience = audience.value.trim()
    if (connector.value) next.connector_id = connector.value
    if (downstream.value.trim()) next.downstream_resource = downstream.value.trim()
    const entries = rules.read()
    if (new Set(entries.map(([name]) => name)).size !== entries.length) {
      throw new Error(t('Two rules name the same tool.', '同じツール名の規則が二つあります。'))
    }
    if (entries.length) next.tools = Object.fromEntries(entries)
    if (rest.input.checked) next.rest = { openapi: openapi.value, tools: operations.read() }
    // 公開パスを変えたら、集約の参照も同じ保存で変える。
    const aggregations = settings.aggregations.map((item) => ({
      ...item, members: item.members.map((member) => (index >= 0 && member.upstream_path === current.path ? { ...member, upstream_path: next.path } : member)),
    }))
    await saveSettings({ upstreams: index < 0 ? [...settings.upstreams, next] : settings.upstreams.with(index, next), aggregations })
  }, upstreams)
}

function aggregations() {
  view.replaceChildren(heading(t('Aggregations', '集約'), settings.upstreams.length ? button(t('Add an aggregation', '集約を追加する'), () => editAggregation(-1), 'primary') : null),
    table([t('Public URL', '公開 URL'), t('Upstreams', '上流'), ''],
      settings.aggregations.map((item, index) => [
        session.mcp_base_url + item.path, item.members.map((member) => member.upstream_path).join(', '),
        el('span', {}, button(t('Edit', '編集'), () => editAggregation(index)), ' ', button(t('Delete', '削除'), () => remove(
          t(`Delete the aggregation "${item.path}"? Clients can no longer use its URL.`, `集約「${item.path}」を削除しますか。クライアントはこの URL を使えなくなります。`),
          () => saveSettings({ ...settings, aggregations: settings.aggregations.toSpliced(index, 1) }), aggregations), 'danger')),
      ]), settings.upstreams.length
        ? t('No aggregation is registered yet. An aggregation offers the tools of several upstreams at one URL.', '集約はまだありません。集約は、複数の上流のツールを一つの URL で提供します。')
        : t('Add an upstream first.', '先に上流を追加してください。')))
}

function memberRow(member = { upstream_path: settings.upstreams[0]?.path ?? '' }) {
  const upstream = choice(settings.upstreams.map((item) => [item.path, item.path]), member.upstream_path)
  const tools = el('textarea', { value: (member.tools ?? []).join('\n') })
  return {
    node: el('div', {}, field(t('Upstream', '上流'), upstream), field(t('Tools', 'ツール'), tools, t('One name per line. When empty, every tool is included.', '一行に一つの名前を書きます。空なら、すべてのツールを載せます。'))),
    read: () => ({ upstream_path: upstream.value, ...(lines(tools.value).length ? { tools: lines(tools.value) } : {}) }),
  }
}

function editAggregation(index) {
  const current = settings.aggregations[index] ?? { path: '', members: [{ upstream_path: settings.upstreams[0].path }] }
  const path = el('input', { required: true, pattern: '[a-z0-9]([a-z0-9\\-]{0,61}[a-z0-9])?', value: current.path })
  const audience = el('input', { value: current.audience ?? '' })
  const members = repeated(current.members, t('Add an upstream', '上流を追加する'), memberRow)
  form(index < 0 ? t('Add an aggregation', '集約を追加する') : t('Edit the aggregation', '集約を編集する'), el('div', {},
    field(t('Public path', '公開パス'), path, t('Tools appear as "<upstream path>_<tool name>".', 'ツールは「<上流の公開パス>_<ツール名>」の名前で現れます。')),
    session.features.audience ? field(t('Token audience', 'トークンの宛先'), audience, t('When empty, it is the public URL.', '空なら公開 URL です。')) : null,
    el('fieldset', {}, el('legend', {}, t('Upstreams', '上流')), members.node)),
  async () => {
    const next = { path: path.value.trim(), members: members.read() }
    if (audience.value.trim()) next.audience = audience.value.trim()
    await saveSettings({ ...settings, aggregations: index < 0 ? [...settings.aggregations, next] : settings.aggregations.with(index, next) })
  }, aggregations)
}

function connectorList() {
  view.replaceChildren(heading(t('Connectors', 'コネクタ'), button(t('Add a connector', 'コネクタを追加する'), addConnector, 'primary')),
    table([t('Name', '名前'), t('Status', '状態'), t('Token endpoint', 'トークンエンドポイント'), ''],
      connectors.map((item) => [
        item.name, item.status === 'active' ? t('Active', '有効') : t('Disabled', '無効'), item.token_endpoint,
        el('span', {}, button(t('Edit', '編集'), () => editConnector(item)), ' ', button(t('Delete', '削除'), () => remove(
          t(`Delete the connector "${item.name}" and every user's connection to it? This cannot be undone.`, `コネクタ「${item.name}」と、利用者全員の接続を削除しますか。元に戻せません。`),
          async () => { await api('DELETE', `connectors/${item.id}`); await load() }, connectorList), 'danger')),
      ]), t("No connector is registered yet. A connector holds the OAuth client for an external service.", 'コネクタはまだありません。コネクタは、外部サービスの OAuth クライアントを持ちます。')))
}

// 外部サービスの登録の初期値。スコープは、読み取りの一つの用途だけを許す最小の値にする (REQ-UPSTREAMOAUTH-019)。
const template = (name, authorization_endpoint, token_endpoint, revocation_endpoint, ...allowed_scopes) => ({
  name, status: 'active', authorization_endpoint, token_endpoint, revocation_endpoint, client_id: '', token_endpoint_auth_method: 'client_secret_post', allowed_scopes,
})
const templates = [
  // access_type=offline がなければ更新トークンを返さず、prompt=consent がなければ再連携で返さない。
  template('Google Workspace', 'https://accounts.google.com/o/oauth2/v2/auth?access_type=offline&prompt=consent', 'https://oauth2.googleapis.com/token', 'https://oauth2.googleapis.com/revoke', 'https://www.googleapis.com/auth/calendar.readonly'),
  // offline_access は更新トークンを得るために要り、応答の scope には現れない。
  template('Microsoft 365', 'https://login.microsoftonline.com/organizations/oauth2/v2.0/authorize', 'https://login.microsoftonline.com/organizations/oauth2/v2.0/token', '', 'offline_access', 'User.Read'),
  // 利用者のトークンを最上位の access_token で返す、利用者専用の流れを使う。
  template('Slack', 'https://slack.com/oauth/v2_user/authorize', 'https://slack.com/api/oauth.v2.user.access', '', 'search:read.public'),
  template('GitHub', 'https://github.com/login/oauth/authorize', 'https://github.com/login/oauth/access_token', '', 'read:user'),
  template('Box', 'https://account.box.com/api/oauth2/authorize', 'https://api.box.com/oauth2/token', 'https://api.box.com/oauth2/revoke', 'root_readonly'),
]

const discoveryFailures = {
  authentication_not_required: () => t('The server did not ask for credentials. It may not need a connector.', '接続先は認証を求めませんでした。コネクタが要らない可能性があります。'),
  metadata_not_found: () => t('The server does not publish which authorization server it uses.', '接続先が、使う認可サーバーを公開していません。'),
  metadata_invalid: () => t("The server's metadata could not be read.", '接続先のメタデータを読めませんでした。'),
  resource_mismatch: () => t("The server's metadata describes a different resource.", '接続先のメタデータが、別のリソースを示しています。'),
  authorization_server_metadata_not_found: () => t('The authorization server does not publish its metadata.', '認可サーバーがメタデータを公開していません。'),
  authorization_server_metadata_invalid: () => t("The authorization server's metadata cannot be used.", '認可サーバーのメタデータを使えません。'),
  issuer_mismatch: () => t("The issuer in the authorization server's metadata does not match.", '認可サーバーのメタデータの発行者が一致しません。'),
  pkce_not_supported: () => t('The authorization server does not declare support for PKCE (S256).', '認可サーバーが PKCE（S256）への対応を宣言していません。'),
  unreachable: () => t('The server could not be reached. Check the URL.', '接続できませんでした。URL を確かめてください。'),
}

function addConnector() {
  const target = el('input', { type: 'url', required: true })
  const discover = el('button', { type: 'submit', class: 'primary' }, t('Discover', '検出する'))
  view.replaceChildren(heading(t('Add a connector', 'コネクタを追加する'), button(t('Cancel', 'キャンセル'), () => { show(''); connectorList() })),
    el('form', {
      onsubmit: (event) => {
        event.preventDefault()
        run(discover, async () => {
          show('')
          const upstream = target.value.trim()
          const found = await api('POST', 'discoveries', { url: upstream })
          if (found.authorization_server) return confirmDiscovered(upstream, found.authorization_server)
          if (found.authentication === 'tenant_token') {
            return show(t('This server accepts tokens from your own identity provider, so it needs no connector.', 'この接続先は、このテナントの IdP のトークンを受け付けます。コネクタは要りません。'))
          }
          throw new Error(`${discoveryFailures[found.failure]()} ${t('Choose a service or enter the values yourself.', 'サービスを選ぶか、値を手で入力してください。')}`)
        })
      },
    }, el('fieldset', {}, el('legend', {}, t('Discover from the MCP server', 'MCP サーバーから検出する')),
      field(t('Upstream URL', '接続先の URL'), target, t('The gateway finds the authorization server that the MCP server declares.', 'MCP サーバーが宣言する認可サーバーを探します。')),
      el('div', { class: 'actions' }, discover))),
    el('fieldset', {}, el('legend', {}, t('Choose a service', 'サービスを選ぶ')),
      el('div', { class: 'actions' }, templates.map((item) => button(item.name, () => editConnector(undefined, item))), button(t('Custom', 'カスタム'), () => editConnector()))))
  show('')
  view.focus()
}

const readOnly = (label, value) => field(label, el('input', { readonly: true, value: value || '—' }))

function confirmDiscovered(upstream, server) {
  const automatic = server.registration_method !== 'manual'
  const name = el('input', { required: true, value: new URL(upstream).hostname })
  const id = el('input', { required: !automatic })
  const secret = el('input', { type: 'password', autocomplete: 'new-password', required: !automatic })
  const scopes = el('input', { value: server.scopes.join(' ') })
  form(t('Confirm the authorization server', '認可サーバーを確かめる'), el('div', {},
    el('p', {}, t('Users will be sent to this authorization server. Save only if you trust it.', '利用者をこの認可サーバーへ案内します。信頼できる場合だけ保存してください。')),
    readOnly(t('Upstream URL', '接続先の URL'), upstream), readOnly(t('Issuer', '発行者'), server.issuer),
    readOnly(t('Authorization endpoint', '認可エンドポイント'), server.authorization_endpoint),
    readOnly(t('Token endpoint', 'トークンエンドポイント'), server.token_endpoint),
    readOnly(t('Revocation endpoint', '失効エンドポイント'), server.revocation_endpoint),
    field(t('Name', '名前'), name),
    field(t('Client ID', 'クライアント ID'), id, automatic ? t('Leave empty to register automatically.', '空なら自動で登録します。') : t('This authorization server does not register clients automatically.', 'この認可サーバーは、クライアントを自動で登録しません。')),
    field(t('Client secret', 'クライアントシークレット'), secret),
    field(t('Scopes', 'スコープ'), scopes, t('Separate with spaces. Remove the scopes your agents do not need.', '空白で区切ります。Agent に要らないスコープは消してください。'))),
  async () => {
    const created = await api('POST', 'connectors/discovered', {
      name: name.value.trim(), upstream, issuer: server.issuer, allowed_scopes: words(scopes.value),
      ...(id.value.trim() ? { client_id: id.value.trim() } : {}), ...(secret.value ? { client_secret: secret.value } : {}),
    })
    await load()
    saved = connectors.find((other) => other.id === created.id)
  }, showSaved)
}

// 作った直後は、登録に要るリダイレクト URI を見せる。
function showSaved() {
  const created = saved
  saved = undefined
  if (created) editConnector(created)
  else connectorList()
}

function editConnector(current, initial) {
  const item = current ?? initial ?? { name: '', status: 'active', authorization_endpoint: '', token_endpoint: '', revocation_endpoint: '', client_id: '', token_endpoint_auth_method: 'client_secret_basic', allowed_scopes: [] }
  // 検出した認可サーバーと、自動で登録したクライアントは変えられない (REQ-UPSTREAMOAUTH-021)。
  const bound = Boolean(item.issuer)
  const registered = bound && item.registration_method !== 'manual'
  const text = (name, props = {}) => el('input', { required: true, value: item[name], ...props })
  const inputs = {
    name: text('name'), client_id: text('client_id', { readonly: registered }),
    authorization_endpoint: text('authorization_endpoint', { type: 'url', readonly: bound }), token_endpoint: text('token_endpoint', { type: 'url', readonly: bound }),
    revocation_endpoint: text('revocation_endpoint', { type: 'url', required: false, readonly: bound }),
  }
  const status = choice([['active', t('Active', '有効')], ['disabled', t('Disabled', '無効')]], item.status)
  const secret = el('input', { type: 'password', autocomplete: 'new-password', required: !current })
  const method = choice([['client_secret_basic', 'client_secret_basic'], ['client_secret_post', 'client_secret_post'], ...(item.token_endpoint_auth_method === 'none' ? [['none', 'none']] : [])], item.token_endpoint_auth_method)
  method.disabled = registered
  const scopes = el('input', { value: item.allowed_scopes.join(' ') })
  form(current ? t('Edit the connector', 'コネクタを編集する') : t('Add a connector', 'コネクタを追加する'), el('div', {},
    field(t('Name', '名前'), inputs.name),
    current ? field(t('Status', '状態'), status) : null,
    bound ? readOnly(t('Issuer', '発行者'), item.issuer) : null,
    field(t('Authorization endpoint', '認可エンドポイント'), inputs.authorization_endpoint),
    field(t('Token endpoint', 'トークンエンドポイント'), inputs.token_endpoint),
    field(t('Revocation endpoint', '失効エンドポイント'), inputs.revocation_endpoint, t('Optional.', '省略できます。')),
    field(t('Client ID', 'クライアント ID'), inputs.client_id),
    registered ? el('p', { class: 'muted' }, t('The gateway registered this client automatically.', 'このクライアントは、ゲートウェイが自動で登録しました。')) : field(t('Client secret', 'クライアントシークレット'), secret, current ? t('Leave empty to keep the saved secret. It cannot be shown.', '空なら保存済みの値を保ちます。保存済みの値は表示できません。') : undefined),
    field(t('Client authentication', 'クライアント認証'), method),
    field(t('Scopes', 'スコープ'), scopes, t('Separate with spaces.', '空白で区切ります。')),
    current ? el('p', { class: 'field' }, t('Redirect URI', 'リダイレクト URI'), el('small', {}, `${session.connections_url}/${current.id}/callback`)) : el('p', { class: 'muted' }, t('The redirect URI to register at the service appears after you save.', '外部サービスへ登録するリダイレクト URI は、保存した後に表示します。'))),
  async () => {
    const body = { ...Object.fromEntries(Object.entries(inputs).map(([name, input]) => [name, input.value.trim()])), status: current ? status.value : 'active', token_endpoint_auth_method: method.value, allowed_scopes: words(scopes.value) }
    if (secret.value) body.client_secret = secret.value
    if (current) await api('PUT', `connectors/${current.id}`, { version: current.version, ...body })
    else {
      const created = await api('POST', 'connectors', body)
      await load()
      saved = connectors.find((other) => other.id === created.id)
      return
    }
    await load()
  }, showSaved)
}
let saved

async function connections() {
  const listed = (await api('GET', 'connections')).connections
  view.replaceChildren(heading(t('User connections', '利用者の接続')),
    el('p', { class: 'muted' }, t('Users connect at ', '利用者は次の画面で接続します：'), session.connections_url),
    table([t('User', '利用者'), t('Connectors', 'コネクタ'), t('Last used', '最後の利用'), ''],
      listed.map((item) => [
        item.subject || item.user_id, item.connectors.join(', '), item.last_used_at ? new Date(item.last_used_at).toLocaleString() : '—',
        button(t('Delete all', 'すべて削除'), () => remove(
          t(`Delete every connection of "${item.subject || item.user_id}"? The user must connect again.`, `「${item.subject || item.user_id}」のすべての接続を削除しますか。使うには、本人がもう一度接続する必要があります。`),
          async () => { await api('DELETE', `connections/${item.user_id}`); await connections() }, () => {}), 'danger'),
      ]), t('No user has connected yet.', '接続した利用者はまだいません。')))
}

const tabs = [
  ['upstreams', t('Upstreams', '上流'), upstreams],
  ['aggregations', t('Aggregations', '集約'), aggregations],
  ['connectors', t('Connectors', 'コネクタ'), connectorList],
  ['connections', t('User connections', '利用者の接続'), connections],
]

function navigate() {
  const [id, , render] = tabs.find(([name]) => `#${name}` === location.hash) ?? tabs[0]
  document.getElementById('tabs').replaceChildren(...tabs.map(([name, label]) => el('a', { href: `#${name}`, 'aria-current': name === id ? 'page' : undefined }, label)))
  show('')
  run(null, async () => {
    // 画面を移るたびに読み直し、ほかの管理者の変更を示す。
    await load()
    await render()
  })
}

try {
  session = await api('GET', 'session')
  document.getElementById('tenant').textContent = session.tenant
  const logout = document.getElementById('logout')
  logout.textContent = t('Log out', 'ログアウト')
  logout.hidden = false
  logout.addEventListener('click', () => run(logout, async () => {
    await api('POST', 'logout')
    view.replaceChildren(el('p', {}, t('You have logged out.', 'ログアウトしました。'), ' ', el('a', { href: `${base}/login` }, t('Log in', 'ログインする'))))
    document.getElementById('tabs').replaceChildren()
    logout.hidden = true
  }))
  addEventListener('hashchange', navigate)
  navigate()
} catch (error) {
  show(error.message, true)
}
