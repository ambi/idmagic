// 集約の一覧、詳細、登録、編集である。
import {
  alertArea,
  button,
  card,
  check,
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
  run,
  saveSettings,
  section,
  state,
  t,
  table,
} from './lib.js'
import { fetchTools, knownTools } from './tools.js'

const heading = () => t('Virtual MCP servers', '仮想 MCP サーバー')
const publicURL = (item) => state.session.mcp_base_url + item.path

let go
export const useNavigation = (navigate) => {
  go = navigate
}

function removeAggregation(item, done) {
  confirmDeletion({
    target: item.path,
    description: t(
      'Clients can no longer use its URL. The MCP servers in it stay.',
      'クライアントは、この URL を使えなくなります。まとめていた MCP サーバーは残ります。',
    ),
    action: () =>
      saveSettings({
        ...state.settings,
        aggregations: state.settings.aggregations.filter((other) => other !== item),
      }),
    done,
  })
}

const members = (item) => item.members.map((member) => member.upstream_path).join(', ')

export function aggregationList() {
  const ready = state.settings.upstreams.length > 0
  page(
    {
      title: heading(),
      description: t(
        'Optional. Combine the tools of several MCP servers at one URL, so that users add one server to their client instead of several.',
        '複数の MCP サーバーのツールを、一つの URL にまとめます。ユーザーは、クライアントに一つ登録するだけで済みます。まとめる必要がなければ、使わなくてかまいません。',
      ),
      actions: ready
        ? [
            link(
              t('Add a virtual MCP server', '仮想 MCP サーバーを登録'),
              'virtual-servers/-new',
              'primary',
            ),
          ]
        : [],
    },
    list({
      columns: [
        t('Name', '名前'),
        t('MCP server URL', 'MCP サーバーの URL'),
        t('MCP servers', 'まとめる MCP サーバー'),
      ],
      items: state.settings.aggregations,
      label: (item) => item.path,
      cells: (item) => [mono(publicURL(item)), members(item)],
      pane: (item) => [
        el('h2', {}, item.path),
        el('br'),
        definitions([
          [t('MCP server URL', 'MCP サーバーの URL'), copyable(publicURL(item))],
          [t('MCP servers', 'まとめる MCP サーバー'), members(item)],
        ]),
        paneActions(`virtual-servers/${item.path}`, () => removeAggregation(item, aggregationList)),
      ],
      empty: [
        t('No virtual MCP servers yet.', '仮想 MCP サーバーはまだありません。'),
        ready
          ? t(
              'Choose “Add a virtual MCP server” to combine MCP servers.',
              '「仮想 MCP サーバーを登録」から、MCP サーバーをまとめられます。',
            )
          : t('Add an MCP server first.', '先に MCP サーバーを登録してください。'),
      ],
    }),
  )
}

export function aggregationDetail(path) {
  const item = state.settings.aggregations.find((other) => other.path === path)
  if (!item) return notFound(heading(), 'virtual-servers')
  page(
    {
      trail: [[heading(), 'virtual-servers']],
      title: item.path,
      actions: [
        link(t('Edit', '編集'), `virtual-servers/${item.path}/edit`, 'primary'),
        button(
          t('Delete', '削除'),
          () => removeAggregation(item, () => go('virtual-servers')),
          'danger',
        ),
      ],
    },
    card(
      el('h2', {}, t('Settings', '設定')),
      definitions(
        [
          [t('MCP server URL', 'MCP サーバーの URL'), copyable(publicURL(item))],
          state.session.features.audience && [
            t('Audience', 'オーディエンス'),
            mono(item.audience ?? publicURL(item)),
          ],
        ],
        true,
      ),
    ),
    card(
      el('h2', {}, t('MCP servers', 'まとめる MCP サーバー')),
      el(
        'p',
        { class: 'muted' },
        t(
          'Tools appear as “<MCP server name>_<tool name>”.',
          'ツールは「<MCP サーバーの名前>_<ツール名>」の名前で現れます。',
        ),
      ),
      table(
        [t('MCP server', 'MCP サーバー'), t('Tools', 'ツール')],
        item.members.map((member) => [
          link(member.upstream_path, `servers/${member.upstream_path}`),
          member.tools ? mono(member.tools.join(', ')) : t('All tools', 'すべてのツール'),
        ]),
      ),
    ),
  )
}

// memberRow は一つの上流を載せるかと、載せるツールを選ばせる。
function memberRow(upstream, member) {
  const chosen = new Set(member?.tools ?? [])
  const known = new Set([...knownTools(upstream), ...chosen])
  const blocked =
    upstream.downstream_resource ||
    Object.values(upstream.tools ?? {}).some(
      (rule) => rule.require_approval || rule.require_approval_when,
    )
  const alert = alertArea()
  const tools = el('div', { class: 'checks' })
  const draw = () =>
    tools.replaceChildren(
      ...[...known].map(
        (name) =>
          check(mono(name), chosen.has(name), (event) =>
            event.target.checked ? chosen.add(name) : chosen.delete(name),
          ).node,
      ),
    )
  draw()
  const fetchButton = button(
    t('Get the tools', 'ツールを取得'),
    () =>
      run(fetchButton, alert, async () => {
        for (const tool of (await fetchTools(upstream.upstream, upstream.connector_id)).tools)
          known.add(tool.name)
        draw()
      }),
    'small',
  )
  const picker = el(
    'div',
    { class: 'stack', hidden: !member?.tools },
    upstream.rest ? null : el('div', {}, fetchButton),
    alert,
    tools,
  )
  const range = radios(
    t('Tools', 'ツール'),
    [
      ['all', t('All tools', 'すべてのツール')],
      ['some', t('Selected tools', '選んだツールだけ')],
    ],
    member?.tools ? 'some' : 'all',
    (value) => {
      picker.hidden = value === 'all'
    },
  )
  const body = el('div', { class: 'stack', hidden: !member }, range.node, picker)
  const include = check(
    el(
      'span',
      {},
      el('strong', {}, upstream.path),
      el('small', { class: 'mono' }, upstream.upstream),
    ),
    Boolean(member),
    (event) => {
      body.hidden = !event.target.checked
    },
  )
  include.input.disabled = Boolean(blocked) && !member
  return {
    node: el(
      'div',
      { class: 'item' },
      include.node,
      blocked
        ? el(
            'small',
            {},
            t(
              'An MCP server that asks for approval or exchanges tokens cannot be included.',
              '承認を求める MCP サーバーと、トークンを交換する MCP サーバーは、まとめられません。',
            ),
          )
        : null,
      body,
    ),
    read: () => {
      if (!include.input.checked) return []
      if (range.read() === 'all') return [{ upstream_path: upstream.path }]
      if (!chosen.size)
        throw new Error(
          t(
            `Choose the tools of “${upstream.path}”.`,
            `「${upstream.path}」のツールを選んでください。`,
          ),
        )
      return [{ upstream_path: upstream.path, tools: [...chosen] }]
    },
  }
}

export function aggregationForm(path) {
  const { settings, session } = state
  const current =
    path === undefined ? undefined : settings.aggregations.find((item) => item.path === path)
  if (path !== undefined && !current) return notFound(heading(), 'virtual-servers')
  const publicName = publicPath(current?.path ?? '')
  const audience = el('input', { value: current?.audience ?? '' })
  const rows = settings.upstreams.map((upstream) =>
    memberRow(
      upstream,
      current?.members.find((member) => member.upstream_path === upstream.path),
    ),
  )
  page(
    {
      trail: [
        [heading(), 'virtual-servers'],
        ...(current ? [[current.path, `virtual-servers/${current.path}`]] : []),
      ],
      title: current
        ? t('Edit the virtual MCP server', '仮想 MCP サーバーの編集')
        : t('Add a virtual MCP server', '仮想 MCP サーバーの登録'),
    },
    form({
      cancel: current ? `virtual-servers/${current.path}` : 'virtual-servers',
      submitLabel: current ? t('Save', '保存') : t('Add', '登録'),
      sections: [
        section(
          t('Basics', '基本'),
          null,
          publicName.node,
          session.features.audience
            ? field(
                t('Audience', 'オーディエンス'),
                audience,
                t('When empty, it is the MCP server URL.', '空ならMCP サーバーの URL です。'),
              )
            : null,
        ),
        section(
          t('MCP servers', 'まとめる MCP サーバー'),
          t(
            'The tool policies of each MCP server also apply here.',
            'MCP サーバーごとに決めたツールのポリシーが、ここでも適用されます。',
          ),
          rows.map((row) => row.node),
        ),
      ],
      submit: async () => {
        const next = {
          path: publicName.input.value.trim(),
          members: rows.flatMap((row) => row.read()),
        }
        if (!next.members.length)
          throw new Error(
            t('Choose at least one MCP server.', 'MCP サーバーを一つ以上選んでください。'),
          )
        if (audience.value.trim()) next.audience = audience.value.trim()
        await saveSettings({
          ...settings,
          aggregations: current
            ? settings.aggregations.map((item) => (item === current ? next : item))
            : [...settings.aggregations, next],
        })
        await go(`virtual-servers/${next.path}`)
        notify(
          current
            ? t('Saved.', '保存しました。')
            : t('Added the virtual MCP server.', '仮想 MCP サーバーを登録しました。'),
        )
      },
    }),
  )
}
