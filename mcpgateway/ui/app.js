// 画面の枠と、URL から画面を選ぶ処理である。
import * as aggregations from './aggregations.js'
import * as connectors from './connectors.js'
import {
  api,
  base,
  button,
  el,
  href,
  japanese,
  load,
  page,
  state,
  switchLocale,
  t,
  view,
} from './lib.js'
import * as upstreams from './upstreams.js'

/** @type {[string, () => string][]} */
const sections = [
  ['servers', () => t('MCP servers', 'MCP サーバー')],
  ['virtual-servers', () => t('Virtual MCP servers', '仮想 MCP サーバー')],
  ['oauth-clients', () => t('OAuth clients', 'OAuth クライアント')],
  ['connected-accounts', () => t('Connected accounts', '接続済みアカウント')],
]
const screens = {
  servers: {
    list: upstreams.upstreamList,
    detail: upstreams.upstreamDetail,
    create: () => upstreams.upstreamForm(),
    edit: upstreams.upstreamForm,
  },
  'virtual-servers': {
    list: aggregations.aggregationList,
    detail: aggregations.aggregationDetail,
    create: () => aggregations.aggregationForm(),
    edit: aggregations.aggregationForm,
  },
  'oauth-clients': {
    list: connectors.connectorList,
    detail: connectors.connectorDetail,
    create: connectors.connectorNew,
    edit: connectors.connectorForm,
  },
  'connected-accounts': { list: connectors.connectionList },
}

function frame(active) {
  document.documentElement.lang = japanese ? 'ja' : 'en'
  document.getElementById('header').replaceChildren(
    el('a', { class: 'brand', href: href('') }, 'MCP Gateway'),
    el(
      'span',
      { class: 'tenant' },
      t(`Tenant: ${state.session.tenant}`, `テナント：${state.session.tenant}`),
    ),
    el(
      'div',
      { class: 'end' },
      button(japanese ? 'English' : '日本語', () => {
        switchLocale()
        render()
      }),
      button(t('Sign out', 'ログアウト'), signOut),
    ),
  )
  const navigation = document.getElementById('navigation')
  navigation.setAttribute('aria-label', t('Administration', '管理メニュー'))
  navigation.replaceChildren(
    ...sections.map(([name, label]) =>
      el('a', { href: href(name), 'aria-current': name === active ? 'page' : undefined }, label()),
    ),
  )
}

async function signOut() {
  await api('POST', 'logout')
  document.getElementById('header').replaceChildren(el('span', { class: 'brand' }, 'MCP Gateway'))
  document.getElementById('navigation').replaceChildren()
  page(
    { title: t('You have signed out', 'ログアウトしました') },
    el(
      'div',
      {},
      el('a', { class: 'button primary', href: `${base}/login` }, t('Sign in', 'ログイン')),
    ),
  )
}

let rendering = 0
async function render() {
  const [name = '', id, action] = location.pathname
    .slice(base.length + 1)
    .split('/')
    .filter(Boolean)
    .map(decodeURIComponent)
  const active = screens[name] ? name : 'servers'
  const screen = screens[active]
  rendering += 1
  const current = rendering
  frame(active)
  try {
    // 画面を移るたびに読み直し、ほかの管理者の変更を示す。
    await load()
    if (current !== rendering) return
    if (id === undefined || !screen.detail) await screen.list()
    // 名前と識別子はハイフンで始められないので、登録の画面と重ならない。
    else if (id === '-new') screen.create()
    else if (action === 'edit') screen.edit(id)
    else screen.detail(id)
  } catch (error) {
    page(
      { title: t('The screen could not be shown', '画面を表示できませんでした') },
      el('p', { class: 'alert bad', role: 'alert' }, error.message),
      el('div', {}, button(t('Try again', '再試行'), render)),
    )
  }
}

async function go(path) {
  // 前の画面の通知を、次の画面の操作に重ねない。
  document.getElementById('toast').hidden = true
  history.pushState(null, '', href(path))
  await render()
  scrollTo(0, 0)
  view.focus({ preventScroll: true })
}
for (const module of [upstreams, aggregations, connectors]) module.useNavigation(go)

document.addEventListener('click', (event) => {
  if (!(event.target instanceof Element)) return
  const anchor = event.target.closest('a')
  if (
    !anchor ||
    anchor.target ||
    event.button !== 0 ||
    event.metaKey ||
    event.ctrlKey ||
    event.shiftKey ||
    event.altKey
  )
    return
  const { origin, pathname } = new URL(anchor.href)
  if (
    origin !== location.origin ||
    (pathname !== base && !sections.some(([name]) => pathname.startsWith(`${base}/${name}`)))
  )
    return
  event.preventDefault()
  void go(pathname.slice(base.length + 1))
})
addEventListener('popstate', render)

try {
  state.session = await api('GET', 'session')
  await render()
} catch (error) {
  page({ title: 'MCP Gateway' }, el('p', { class: 'alert bad', role: 'alert' }, error.message))
}
