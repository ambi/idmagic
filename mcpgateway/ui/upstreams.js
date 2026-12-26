// 上流の一覧、詳細、登録、編集である。
import {
  alertArea,
  badge,
  button,
  card,
  check,
  choice,
  confirmDeletion,
  copyable,
  definitions,
  el,
  field,
  form,
  link,
  list,
  mono,
  notFound,
  notify,
  page,
  paneActions,
  publicPath,
  radios,
  repeated,
  run,
  saveSettings,
  section,
  state,
  t,
  table,
  words,
} from './lib.js'
import { fetchTools, toolHint } from './tools.js'

const heading = () => t('MCP servers', 'MCP サーバー')
const publicURL = (item) => state.session.mcp_base_url + item.path
const kind = (item) => (item.rest ? 'REST API' : t('MCP server', 'MCP サーバー'))
// targetLabel は、種類に合わせた URL の名前である。
const targetLabel = (rest) =>
  rest ? t('REST API base URL', 'REST API のベース URL') : t('Destination URL', '接続先の URL')
const connectorName = (id) => state.connectors.find((item) => item.id === id)?.name ?? id

function removeUpstream(item, done) {
  confirmDeletion({
    target: item.path,
    description: t(
      'Clients can no longer use its URL. This cannot be undone.',
      'クライアントは、この MCP サーバーの URL を使えなくなります。元に戻せません。',
    ),
    action: () =>
      saveSettings({
        ...state.settings,
        upstreams: state.settings.upstreams.filter((other) => other !== item),
      }),
    done,
  })
}

export function upstreamList() {
  page(
    {
      title: heading(),
      description: t(
        'MCP servers that clients reach through this gateway. Put an MCP server or a REST API behind the gateway, and decide who can call each tool.',
        'クライアントが Gateway を通して使う MCP サーバーです。MCP サーバーか REST API を Gateway で保護し、ツールごとに呼び出しの条件を決めます。',
      ),
      actions: [link(t('Add an MCP server', 'MCP サーバーを登録'), 'servers/-new', 'primary')],
    },
    list({
      columns: [t('Name', '名前'), t('MCP server URL', 'MCP サーバーの URL'), t('Type', '種類')],
      items: state.settings.upstreams,
      label: (item) => item.path,
      cells: (item) => [mono(publicURL(item)), kind(item)],
      pane: (item) => [
        el('div', { class: 'between' }, el('h2', {}, item.path), badge(kind(item))),
        el('br'),
        definitions([
          [t('MCP server URL', 'MCP サーバーの URL'), copyable(publicURL(item))],
          [targetLabel(item.rest), mono(item.upstream)],
          [t('Scopes', 'スコープ'), mono((item.scopes ?? []).join(' '))],
        ]),
        paneActions(`servers/${item.path}`, () => removeUpstream(item, upstreamList)),
      ],
      empty: [
        t('No MCP servers yet.', 'MCP サーバーはまだありません。'),
        t(
          'Choose “Add an MCP server” to protect an MCP server or a REST API.',
          '「MCP サーバーを登録」から、MCP サーバーか REST API を Gateway で保護できます。',
        ),
      ],
    }),
  )
}

const limitText = (limit) => {
  const by = [
    limit.by?.includes('user') && t('user', 'ユーザー'),
    limit.by?.includes('agent') && t('agent', 'エージェント'),
  ].filter(Boolean)
  const each = by.length ? t(` per ${by.join(' and ')}`, `（${by.join('と')}ごと）`) : ''
  return (
    t(
      `${limit.max_requests} calls in ${limit.window_seconds} seconds`,
      `${limit.window_seconds} 秒に ${limit.max_requests} 回`,
    ) + each
  )
}

function ruleSummary(rule) {
  return [
    rule.scopes ? mono(rule.scopes.join(' ')) : t('Every scope', 'すべてのスコープ'),
    el(
      'div',
      { class: 'stack' },
      [
        rule.deny_when && el('div', {}, t('Deny when: ', '拒否：'), mono(rule.deny_when)),
        rule.require_approval && el('div', {}, t('Always requires approval', '常に承認が必要')),
        rule.require_approval_when &&
          el('div', {}, t('Approval when: ', '承認：'), mono(rule.require_approval_when)),
        ...(rule.limits ?? []).map((limit) =>
          el('div', {}, t('Limit: ', '上限：'), limitText(limit)),
        ),
      ]
        .filter(Boolean)
        .concat(
          rule.deny_when ||
            rule.require_approval ||
            rule.require_approval_when ||
            rule.limits?.length
            ? []
            : ['—'],
        ),
    ),
  ]
}

export function upstreamDetail(path) {
  const item = state.settings.upstreams.find((other) => other.path === path)
  if (!item) return notFound(heading(), 'servers')
  const rules = Object.entries(item.tools ?? {})
  const { session } = state
  page(
    {
      trail: [[heading(), 'servers']],
      title: item.path,
      actions: [
        link(t('Edit', '編集'), `servers/${item.path}/edit`, 'primary'),
        button(t('Delete', '削除'), () => removeUpstream(item, () => go('servers')), 'danger'),
      ],
    },
    card(
      el('h2', {}, t('MCP server URL', 'MCP サーバーの URL')),
      el(
        'p',
        { class: 'muted' },
        t(
          'Clients connect to this URL. When your identity provider asks for the audience or the resource of the API, enter this URL too.',
          'クライアントは、この URL に接続します。IdP に API のオーディエンス（リソース）を登録するときも、この URL を使います。',
        ),
      ),
      copyable(publicURL(item)),
    ),
    card(
      el('h2', {}, t('Settings', '設定')),
      definitions(
        [
          [t('Type', '種類'), kind(item)],
          [targetLabel(item.rest), mono(item.upstream)],
          [t('Scopes', 'スコープ'), mono((item.scopes ?? []).join(' '))],
          session.features.audience && [
            t('Audience', 'オーディエンス'),
            mono(item.audience ?? publicURL(item)),
          ],
          [
            t('OAuth client', 'OAuth クライアント'),
            item.connector_id
              ? link(connectorName(item.connector_id), `oauth-clients/${item.connector_id}`)
              : t('Not used', '使わない'),
          ],
          item.downstream_resource && [
            t('Audience after token exchange', 'トークン交換後のオーディエンス'),
            mono(item.downstream_resource),
          ],
        ],
        true,
      ),
    ),
    item.rest
      ? card(
          el('h2', {}, t('Operations exposed as tools', 'ツールとして公開する操作')),
          table(
            [t('Tool', 'ツール'), 'operationId', t('Description', '説明')],
            item.rest.tools.map((tool) => [
              mono(tool.name),
              mono(tool.operation_id),
              tool.description,
            ]),
          ),
        )
      : null,
    card(
      el('h2', {}, t('Tool policies', 'ツールのポリシー')),
      el(
        'p',
        { class: 'muted' },
        t(
          'A tool without a policy requires every scope of this MCP server.',
          'ポリシーのないツールは、この MCP サーバーのすべてのスコープを求めます。',
        ),
      ),
      rules.length
        ? table(
            [
              t('Tool', 'ツール'),
              t('Required scopes', '必要なスコープ'),
              t('Conditions and limits', '条件と上限'),
            ],
            rules.map(([name, rule]) => [mono(name), ...ruleSummary(rule)]),
          )
        : el('p', {}, t('No policies yet.', 'ポリシーはまだありません。')),
    ),
  )
}

let go
export const useNavigation = (navigate) => {
  go = navigate
}

function limitRow(limit = { max_requests: 10, window_seconds: 60 }) {
  const { features } = state.session
  const user = check(
    t('Count each user separately', 'ユーザーごとに数える'),
    limit.by?.includes('user') ?? false,
  )
  const agent = check(
    t('Count each agent separately', 'エージェントごとに数える'),
    limit.by?.includes('agent') ?? false,
  )
  const max = el('input', { type: 'number', min: 1, required: true, value: limit.max_requests })
  const seconds = el('input', {
    type: 'number',
    min: 1,
    required: true,
    value: limit.window_seconds,
  })
  return {
    node: el(
      'div',
      { class: 'stack' },
      el(
        'div',
        { class: 'columns' },
        field(t('Calls', '回数'), max),
        field(t('Within (seconds)', '期間（秒）'), seconds),
      ),
      el('div', { class: 'checks' }, user.node, features.agent ? agent.node : null),
    ),
    read: () => {
      const by = [
        user.input.checked && 'user',
        features.agent && agent.input.checked && 'agent',
      ].filter(Boolean)
      return {
        ...(by.length ? { by } : {}),
        max_requests: max.valueAsNumber,
        window_seconds: seconds.valueAsNumber,
      }
    },
  }
}

// toolRow は一つのツールの規則である。何も設定しなければ保存せず、規則のないツールとして扱う。
function toolRow(tool, rule, declaredScopes, remove) {
  const { features } = state.session
  const chosen = new Set(rule.scopes ?? [])
  const scopes = el('div', { class: 'checks' })
  const summary = el('small')
  const describe = () => {
    summary.textContent = chosen.size
      ? ''
      : t(
          'None selected: every scope of this MCP server is required.',
          '選ばなければ、この MCP サーバーのすべてのスコープを求めます。',
        )
  }
  const refresh = () => {
    const declared = declaredScopes()
    scopes.replaceChildren(
      ...declared.map(
        (scope) =>
          check(mono(scope), chosen.has(scope), (event) => {
            if (event.target.checked) chosen.add(scope)
            else chosen.delete(scope)
            describe()
          }).node,
      ),
    )
    if (!declared.length)
      scopes.append(
        el(
          'small',
          {},
          t(
            'Enter the scopes above to choose from them.',
            '上の「スコープ」に入力すると、ここから選べます。',
          ),
        ),
      )
    describe()
  }
  const deny = el('input', {
    value: rule.deny_when ?? '',
    placeholder: 'arguments.document_id == "handbook"',
  })
  const approve = check(
    t('Always require approval by a person', '常に人の承認を求める'),
    rule.require_approval ?? false,
  )
  const approveWhen = el('input', {
    value: rule.require_approval_when ?? '',
    placeholder: 'arguments.amount > 10000',
  })
  const limits = repeated(rule.limits ?? [], t('Add a limit', '上限を追加'), limitRow)
  const configured = Boolean(
    rule.deny_when || rule.require_approval || rule.require_approval_when || rule.limits?.length,
  )
  refresh()
  return {
    name: tool.name,
    refresh,
    node: el(
      'div',
      { class: 'item' },
      el(
        'div',
        { class: 'between' },
        el(
          'div',
          {},
          el('h3', { class: 'mono' }, tool.name),
          tool.title ? el('small', {}, tool.title) : null,
        ),
        el(
          'div',
          { class: 'actions' },
          toolHint(tool) ? badge(toolHint(tool), tool.destructive_hint ? 'bad' : '') : null,
          button(t('Remove', '取り除く'), remove, 'danger small'),
        ),
      ),
      el('fieldset', {}, el('legend', {}, t('Required scopes', '必要なスコープ')), scopes, summary),
      el(
        'details',
        { open: configured },
        el(
          'summary',
          {},
          features.approval
            ? t('Conditions, approval and limits', '条件、承認、回数の上限')
            : t('Conditions and limits', '条件と回数の上限'),
        ),
        el(
          'div',
          {},
          field(
            t('Deny when', '拒否する条件'),
            deny,
            t(
              'A CEL expression. Calls for which it is true are refused.',
              'CEL の式です。真になる呼び出しを拒否します。',
            ),
          ),
          features.approval
            ? [
                approve.node,
                field(
                  t('Require approval when', '承認を求める条件'),
                  approveWhen,
                  t(
                    'A CEL expression. Calls for which it is true need approval by a person.',
                    'CEL の式です。真になる呼び出しに、人の承認を求めます。',
                  ),
                ),
              ]
            : null,
          el('div', { class: 'field' }, t('Limits on calls', '回数の上限'), limits.node),
        ),
      ),
    ),
    read: () => {
      const declared = declaredScopes()
      const required = [...chosen].filter((scope) => declared.includes(scope))
      const counted = limits.read()
      return {
        ...(required.length ? { scopes: required } : {}),
        ...(deny.value.trim() ? { deny_when: deny.value.trim() } : {}),
        ...(features.approval && approve.input.checked ? { require_approval: true } : {}),
        ...(features.approval && approveWhen.value.trim()
          ? { require_approval_when: approveWhen.value.trim() }
          : {}),
        ...(counted.length ? { limits: counted } : {}),
      }
    },
  }
}

function toolRules(initial, declaredScopes, loadTools) {
  const rows = []
  const holder = el('div', { class: 'stack' })
  const result = el('div', { role: 'status' })
  const name = el('input', {
    maxlength: 128,
    'aria-label': t('Tool name', 'ツール名'),
    placeholder: t('Tool name', 'ツール名'),
  })
  const add = (tool, rule = {}) => {
    if (!tool.name || rows.some((row) => row.name === tool.name)) return
    const row = toolRow(tool, rule, declaredScopes, () => {
      rows.splice(rows.indexOf(row), 1)
      row.node.remove()
    })
    rows.push(row)
    holder.append(row.node)
  }
  for (const [tool, rule] of initial) add({ name: tool }, rule)
  const addNamed = () => {
    add({ name: name.value.trim() })
    name.value = ''
    name.focus()
  }
  name.addEventListener('keydown', (event) => {
    if (event.key !== 'Enter') return
    event.preventDefault()
    addNamed()
  })
  const fetchButton = button(t('Get the tools', 'ツールを取得'), () =>
    run(fetchButton, result, async () => {
      const listed = await loadTools()
      const before = rows.length
      for (const tool of listed.tools) add(tool)
      result.replaceChildren(
        el(
          'p',
          { class: 'muted' },
          rows.length === before
            ? t('Every tool is already listed.', 'すべてのツールが、すでに並んでいます。')
            : t(
                `Added ${rows.length - before} tools.`,
                `${rows.length - before} 件のツールを加えました。`,
              ),
          listed.complete
            ? ''
            : t(
                ' The list is incomplete; other tools may exist.',
                '一覧は途中までで、ほかにもツールがある可能性があります。',
              ),
        ),
      )
    }),
  )
  return {
    node: el(
      'div',
      { class: 'stack' },
      el('div', {}, fetchButton),
      result,
      holder,
      el(
        'details',
        {},
        el('summary', {}, t('Enter a tool name yourself', 'ツール名を手で入力する')),
        el('div', {}, name, el('div', {}, button(t('Add', '追加'), addNamed, 'small'))),
      ),
    ),
    refresh: () => {
      for (const row of rows) row.refresh()
    },
    read: () =>
      Object.fromEntries(
        rows.map((row) => [row.name, row.read()]).filter(([, rule]) => Object.keys(rule).length),
      ),
  }
}

const methods = ['get', 'put', 'post', 'delete', 'patch']

// readOpenAPI は OpenAPI の文書から、operationId を持つ操作と、名前とベース URL の候補を取り出す。
function readOpenAPI(text) {
  let document
  try {
    document = JSON.parse(text)
  } catch {
    throw new Error(
      t('Choose an OpenAPI document in JSON.', 'JSON 形式の OpenAPI の文書を選んでください。'),
    )
  }
  const operations = Object.entries(document?.paths ?? {}).flatMap(([path, item]) =>
    methods
      .filter((method) => item?.[method]?.operationId)
      .map((method) => {
        const { operationId, summary, description } = item[method]
        return {
          operation_id: operationId,
          name: operationId.replace(/[^A-Za-z0-9_-]/g, '_'),
          description: summary || description || operationId,
          endpoint: `${method.toUpperCase()} ${path}`,
        }
      }),
  )
  if (!operations.length)
    throw new Error(
      t(
        'The document has no operation with an operationId.',
        'operationId を持つ操作が、文書にありません。',
      ),
    )
  const server = document.servers?.[0]?.url ?? ''
  return {
    operations,
    name: String(document.info?.title ?? '')
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, '-')
      .replace(/^-+|-+$/g, '')
      .slice(0, 63)
      .replace(/-+$/, ''),
    // 変数を含む URL と相対の URL は、管理者が決める。
    baseURL: /^https:\/\/[^{}]+$/.test(server) ? server : '',
  }
}

// restOperations は OpenAPI の文書を読み、ツールにする操作を選ばせる。onRead は、読んだ文書の候補を受け取る。
function restOperations(rest, onRead) {
  const openapi = el('textarea', {
    required: true,
    value: rest?.openapi ?? '',
    spellcheck: 'false',
  })
  const file = el('input', { type: 'file', accept: '.json,application/json' })
  const alert = alertArea()
  const holder = el('div', { class: 'stack' })
  let rows = []
  const make = (operation, selected) => {
    const name = el('input', { required: true, value: operation.name })
    const description = el('input', { required: true, value: operation.description })
    const inputs = el(
      'div',
      { class: 'columns' },
      field(t('Tool name', 'ツール名'), name),
      field(t('Description for agents', 'エージェントへの説明'), description),
    )
    const publish = check(
      el(
        'span',
        {},
        mono(operation.operation_id),
        operation.endpoint ? el('small', { class: 'mono' }, operation.endpoint) : null,
      ),
      selected,
      () => show(),
    )
    const show = () => {
      inputs.hidden = !publish.input.checked
      for (const input of [name, description]) input.disabled = !enabled || !publish.input.checked
    }
    show()
    return {
      id: operation.operation_id,
      show,
      node: el('div', { class: 'item' }, publish.node, inputs),
      selected: () => publish.input.checked,
      select: (on) => {
        publish.input.checked = on
        show()
      },
      read: () => ({
        operation_id: operation.operation_id,
        name: name.value.trim(),
        description: description.value.trim(),
      }),
    }
  }
  let enabled = Boolean(rest)
  const selection = el(
    'div',
    { class: 'actions', hidden: true },
    [
      [t('Select all', 'すべて選ぶ'), true],
      [t('Clear', 'すべて外す'), false],
    ].map(([label, on]) =>
      button(
        label,
        () => {
          for (const row of rows) row.select(on)
        },
        'small',
      ),
    ),
  )
  const draw = () => {
    holder.replaceChildren(...rows.map((row) => row.node))
    selection.hidden = rows.length < 2
  }
  const chosen = () => rows.filter((row) => row.selected()).map((row) => row.read())
  const parse = () => {
    alert.replaceChildren()
    if (!openapi.value.trim()) return
    try {
      const found = readOpenAPI(openapi.value)
      // 文書を差し替えても、選んだ操作の名前と説明を残す。
      const kept = new Map(chosen().map((tool) => [tool.operation_id, tool]))
      rows = found.operations.map((operation) =>
        make(
          { ...operation, ...kept.get(operation.operation_id) },
          kept.has(operation.operation_id),
        ),
      )
      draw()
      onRead(found)
    } catch (error) {
      alert.replaceChildren(el('p', { class: 'alert bad' }, error.message))
    }
  }
  openapi.addEventListener('change', parse)
  file.addEventListener('change', async () => {
    if (!file.files[0]) return
    openapi.value = await file.files[0].text()
    parse()
  })
  rows = (rest?.tools ?? []).map((tool) => make(tool, true))
  if (rest) parse()
  draw()
  return {
    node: el(
      'div',
      { class: 'stack' },
      field(t('OpenAPI file (JSON)', 'OpenAPI のファイル（JSON）'), file),
      el(
        'details',
        { open: Boolean(rest) },
        el('summary', {}, t('Paste or edit the document', '文書を貼り付けるか編集する')),
        el('div', {}, field(t('OpenAPI document (JSON)', 'OpenAPI の文書（JSON）'), openapi)),
      ),
      alert,
      selection,
      holder,
    ),
    enable: (on) => {
      enabled = on
      // 閉じた details の中の必須の欄は、ブラウザーが誤りを示せない。保存するときに確かめる。
      openapi.required = false
      for (const row of rows) row.show()
    },
    read: () => {
      if (!openapi.value.trim())
        throw new Error(t('Choose an OpenAPI file.', 'OpenAPI のファイルを選んでください。'))
      const tools = chosen()
      if (!tools.length)
        throw new Error(
          t('Choose at least one operation.', 'ツールとして公開する操作を一つ以上選んでください。'),
        )
      return { openapi: openapi.value, tools }
    },
    tools: chosen,
  }
}

export function upstreamForm(path) {
  const { session, settings, connectors } = state
  const current =
    path === undefined ? undefined : settings.upstreams.find((item) => item.path === path)
  if (path !== undefined && !current) return notFound(heading(), 'servers')
  const item = current ?? { path: '', upstream: '', scopes: [] }
  const publicName = publicPath(item.path)
  const target = el('input', {
    type: 'url',
    required: true,
    value: item.upstream,
    placeholder: 'https://mcp.example.com/mcp',
  })
  const scopes = el('input', {
    value: (item.scopes ?? []).join(' '),
    placeholder: 'docs.read docs.write',
    spellcheck: 'false',
    autocapitalize: 'none',
  })
  const connector = choice(
    [['', t('Not used', '使わない')], ...connectors.map((other) => [other.id, other.name])],
    item.connector_id ?? '',
  )
  const audience = el('input', { value: item.audience ?? '' })
  const downstream = el('input', { type: 'url', value: item.downstream_resource ?? '' })
  // OpenAPI の文書から、まだ入力していない名前とベース URL を埋める。
  const rest = restOperations(item.rest, (found) => {
    if (!publicName.input.value && found.name) publicName.set(found.name)
    if (!target.value && found.baseURL) target.value = found.baseURL
  })
  const targetField = field('', target)
  const type = radios(
    t('Type', '種類'),
    [
      [
        'mcp',
        t('MCP server', 'MCP サーバー'),
        t(
          'Protect a server that already speaks MCP.',
          'すでに動いている MCP サーバーを、Gateway で保護します。',
        ),
      ],
      [
        'rest',
        'REST API',
        t(
          'Expose operations of a REST API as MCP tools.',
          'REST API の操作を、MCP のツールとして公開します。',
        ),
      ],
    ],
    item.rest ? 'rest' : 'mcp',
    () => showType(),
  )
  const rules = toolRules(
    Object.entries(item.tools ?? {}),
    () => [...new Set(words(scopes.value))],
    async () =>
      type.read() === 'rest'
        ? { complete: true, tools: rest.tools() }
        : fetchTools(target.value.trim(), connector.value),
  )
  scopes.addEventListener('input', rules.refresh)
  const restSection = section(
    t('Operations exposed as tools', 'ツールとして公開する操作'),
    t('Choose the operations that agents can call.', 'エージェントが呼び出せる操作を選びます。'),
    rest.node,
  )
  restSection.dataset.rest = ''
  function showType() {
    const on = type.read() === 'rest'
    restSection.hidden = !on
    targetField.firstElementChild.textContent = targetLabel(on)
    target.placeholder = on ? 'https://api.example.com' : 'https://mcp.example.com/mcp'
    rest.enable(on)
  }
  const save = async () => {
    const next = {
      path: publicName.input.value.trim(),
      upstream: target.value.trim(),
      scopes: words(scopes.value),
    }
    if (audience.value.trim()) next.audience = audience.value.trim()
    if (connector.value) next.connector_id = connector.value
    if (downstream.value.trim()) next.downstream_resource = downstream.value.trim()
    const tools = rules.read()
    if (Object.keys(tools).length) next.tools = tools
    if (type.read() === 'rest') {
      next.rest = rest.read()
      if (Boolean(next.connector_id) === Boolean(next.downstream_resource)) {
        throw new Error(
          session.features.downstream
            ? t(
                'A REST API needs either an OAuth client or an audience after token exchange.',
                'REST API には、OAuth クライアントか、トークン交換後のオーディエンスの、どちらか一方が必要です。',
              )
            : t(
                'A REST API needs an OAuth client.',
                'REST API には OAuth クライアントが必要です。',
              ),
        )
      }
    }
    // 公開パスを変えたら、集約の参照も同じ保存で変える。
    const aggregations = settings.aggregations.map((other) => ({
      ...other,
      members: other.members.map((member) =>
        current && member.upstream_path === current.path
          ? { ...member, upstream_path: next.path }
          : member,
      ),
    }))
    await saveSettings({
      upstreams: current
        ? settings.upstreams.map((other) => (other === current ? next : other))
        : [...settings.upstreams, next],
      aggregations,
    })
    await go(`servers/${next.path}`)
    notify(
      current
        ? t('Saved.', '保存しました。')
        : t('Added the MCP server.', 'MCP サーバーを登録しました。'),
    )
  }
  page(
    {
      trail: [
        [heading(), 'servers'],
        ...(current ? [[current.path, `servers/${current.path}`]] : []),
      ],
      title: current
        ? t('Edit the MCP server', 'MCP サーバーの編集')
        : t('Add an MCP server', 'MCP サーバーの登録'),
    },
    form({
      cancel: current ? `servers/${current.path}` : 'servers',
      submit: save,
      submitLabel: current ? t('Save', '保存') : t('Add', '登録'),
      sections: [
        section(t('Type', '種類'), null, type.node),
        restSection,
        section(
          t('Basics', '基本'),
          null,
          publicName.node,
          targetField,
          session.features.audience
            ? field(
                t('Audience', 'オーディエンス'),
                audience,
                t(
                  'The aud value your identity provider issues. When empty, it is the MCP server URL.',
                  'IdP が発行するトークンの aud の値です。空ならMCP サーバーの URL です。',
                ),
              )
            : null,
        ),
        section(
          t('Scopes', 'スコープ'),
          t(
            'Optional. Define scopes only when some users or agents may use only some of the tools, for example docs.read and docs.write. When empty, a token for this MCP server can call every tool.',
            '省略できます。ユーザーやエージェントによって使えるツールを分けるときだけ、docs.read と docs.write のような名前を決めます。空なら、この MCP サーバー宛てのトークンで、すべてのツールを呼び出せます。',
          ),
          field(
            t('Scopes', 'スコープ'),
            scopes,
            t(
              'Separate with spaces. Define the same scopes in your identity provider.',
              '空白で区切ります。IdP にも同じスコープを登録します。',
            ),
          ),
        ),
        section(
          t('Tool policies', 'ツールのポリシー'),
          t(
            'Choose the scopes each tool requires. A tool without a policy requires every scope of this MCP server.',
            'ツールごとに、必要なスコープを選びます。ポリシーのないツールは、この MCP サーバーのすべてのスコープを求めます。',
          ),
          rules.node,
        ),
        section(
          t('Authentication to the server', '接続先への認証'),
          t(
            'Required for a REST API. For an MCP server, set this only when the server itself asks for credentials.',
            'REST API では必須です。MCP サーバーでは、そのサーバーが認証を求めるときだけ設定します。',
          ),
          connectors.length || item.connector_id
            ? field(
                t('OAuth client', 'OAuth クライアント'),
                connector,
                t(
                  'Calls are sent with the account that each user connected.',
                  'ユーザーがそれぞれ接続したアカウントで、呼び出しを送ります。',
                ),
              )
            : el(
                'p',
                { class: 'muted' },
                t(
                  'To use an external service such as GitHub on behalf of each user, first ',
                  'GitHub などの外部サービスをユーザー本人として使うには、先に ',
                ),
                link(t('add an OAuth client', 'OAuth クライアントを登録'), 'oauth-clients/-new'),
                t('.', 'します。'),
              ),
          session.features.downstream
            ? field(
                t('Audience after token exchange', 'トークン交換後のオーディエンス'),
                downstream,
                t(
                  'Exchange the token of the caller for one with this destination.',
                  '呼び出し元のトークンを、この宛先のものに交換して送ります。',
                ),
              )
            : null,
        ),
      ],
    }),
  )
  showType()
}
