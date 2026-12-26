// 画面の部品である。設定の値は文字としてだけ描き、HTML を組み立てる API（innerHTML など）を使わない。
export const base = document.body.dataset.base
export const view = document.getElementById('view')
const toast = document.getElementById('toast')

const localeKey = 'mcp-gateway-locale'
export let japanese = (localStorage.getItem(localeKey) ?? navigator.language)
  .toLowerCase()
  .startsWith('ja')
export const t = (en, ja) => (japanese ? ja : en)
export function switchLocale() {
  japanese = !japanese
  localStorage.setItem(localeKey, japanese ? 'ja' : 'en')
}

// state は、画面を移るたびに読み直すサーバーの状態である。
export const state = {
  session: undefined,
  version: 0,
  settings: { upstreams: [], aggregations: [] },
  connectors: [],
}

export function el(tag, props = {}, ...children) {
  const node = document.createElement(tag)
  for (const [name, value] of Object.entries(props)) {
    if (value === undefined || value === false) continue
    if (name.startsWith('on')) node.addEventListener(name.slice(2), value)
    else if (name === 'value') node.value = value
    else if (name === 'checked') node.checked = value
    else node.setAttribute(name, value === true ? '' : value)
  }
  node.append(
    ...children
      .flat(Infinity)
      .filter((child) => child !== null && child !== undefined && child !== false),
  )
  return node
}
export const button = (text, onclick, kind = '') =>
  el('button', { type: 'button', class: kind, onclick }, text)
export const href = (path) => (path ? `${base}/${path}` : base)
export const link = (text, path, kind) =>
  el('a', { href: href(path), class: kind && `button ${kind}` }, text)

let toastTimer
export function notify(message) {
  clearTimeout(toastTimer)
  toast.textContent = message
  toast.hidden = false
  toastTimer = setTimeout(() => {
    toast.hidden = true
  }, 6000)
}

export async function api(method, path, body) {
  const headers = { 'X-CSRF-Token': state.session?.csrf ?? '' }
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  const response = await fetch(`${base}/api/${path}`, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
  })
  if (response.status === 401) {
    location.assign(`${base}/login?return_to=${encodeURIComponent(location.pathname)}`)
    throw new Error(
      t(
        'Your session has ended. Log in again.',
        'セッションが終わりました。もう一度ログインしてください。',
      ),
    )
  }
  if (response.status === 204) return undefined
  const result = await response.json().catch(() => ({}))
  if (!response.ok) throw new Error(explain(result.error ?? {}))
  return result
}

function explain(error) {
  switch (error.code) {
    case 'conflict':
      return t(
        'Another change was saved first, or the name is already used. Reload the screen and try again.',
        'ほかの変更が先に保存されたか、名前が使われています。画面を再読み込みしてやり直してください。',
      )
    case 'connector_in_use':
      return (
        t(
          'These MCP servers use the OAuth client: ',
          '次の MCP サーバーが、この OAuth クライアントを使っています：',
        ) + (error.paths ?? []).join(', ')
      )
    case 'authorization_server_changed':
      return t(
        'The authorization server is no longer the one you confirmed. Discover it again.',
        '認可サーバーが、確かめたものと違います。もう一度検出してください。',
      )
    case 'client_registration_failed':
      return t(
        'The authorization server did not register the client. Register one at the service, then enter its client ID and secret.',
        '認可サーバーがクライアントを登録しませんでした。外部サービスで登録し、クライアント ID とシークレットを入力してください。',
      )
    case 'too_many_requests':
      return t(
        'Too many requests. Wait a minute, then try again.',
        '要求が多すぎます。1 分待ってからやり直してください。',
      )
    case 'unavailable':
      return t(
        'The operation could not be completed. Try again later.',
        '操作を完了できませんでした。時間をおいてやり直してください。',
      )
    case 'invalid_settings':
    case 'invalid_connector':
    case 'invalid_request':
      return t('The input was not saved: ', '保存できませんでした：') + error.message
    default:
      return error.message ?? t('The request failed.', '要求が失敗しました。')
  }
}

export async function load() {
  const [saved, listed] = await Promise.all([api('GET', 'settings'), api('GET', 'connectors')])
  state.version = saved.version
  state.settings = saved.settings
  state.connectors = listed.connectors
}

export async function saveSettings(next) {
  const saved = await api('PUT', 'settings', { version: state.version, settings: next })
  state.version = saved.version
  state.settings = saved.settings
}

// 操作の間はボタンを止め、二重の送信を防ぐ。失敗は alert の位置に示す。
export async function run(target, alert, action) {
  const buttons = [...document.querySelectorAll('button')].filter((item) => !item.disabled)
  for (const item of buttons) item.disabled = true
  alert?.replaceChildren()
  try {
    await action()
  } catch (error) {
    if (!alert) return notify(error.message)
    alert.replaceChildren(el('p', { class: 'alert bad' }, error.message))
    alert.scrollIntoView({ block: 'nearest' })
  } finally {
    for (const item of buttons) item.disabled = false
    if (target?.isConnected) target.focus({ preventScroll: true })
  }
}

export const words = (text) => text.split(/[\s,]+/).filter(Boolean)

// --- 画面の枠 ---

/**
 * @param {{ trail?: string[][], title: string, description?: string, actions?: unknown[] }} options
 * @param {...unknown} children
 */
export function page({ trail = [], title, description, actions = [] }, ...children) {
  view.replaceChildren(
    el(
      'div',
      { class: 'page' },
      el(
        'div',
        { class: 'title' },
        el(
          'div',
          {},
          trail.length
            ? el(
                'nav',
                { class: 'breadcrumb', 'aria-label': t('Breadcrumb', 'パンくず') },
                trail.flatMap(([text, path]) => [
                  link(text, path),
                  el('span', { 'aria-hidden': 'true' }, '/'),
                ]),
                el('span', { 'aria-current': 'page' }, title),
              )
            : null,
          el('h1', {}, title),
          description ? el('p', {}, description) : null,
        ),
        el('div', { class: 'actions' }, actions),
      ),
      children,
    ),
  )
  document.title = `${title} — MCP Gateway`
}

export const alertArea = () => el('div', { role: 'alert' })
export const card = (...children) => el('section', { class: 'card pad stack' }, children)
export const badge = (text, kind = '') => el('span', { class: `badge ${kind}` }, text)
export const mono = (text) => el('span', { class: 'mono' }, text)
export const definitions = (rows, wide) =>
  el(
    'dl',
    { class: wide && 'wide' },
    rows
      .filter(Boolean)
      .map(([term, value]) => el('div', {}, el('dt', {}, term), el('dd', {}, value || '—'))),
  )

export function copyable(value) {
  const copy = button(
    t('Copy', 'コピー'),
    async () => {
      await navigator.clipboard.writeText(value)
      notify(t('Copied.', 'コピーしました。'))
    },
    'small',
  )
  return el('div', { class: 'between' }, mono(value), copy)
}

export function table(columns, rows) {
  return el(
    'div',
    { class: 'scroll' },
    el(
      'table',
      {},
      el(
        'thead',
        {},
        el(
          'tr',
          {},
          columns.map((column) => el('th', { scope: 'col' }, column)),
        ),
      ),
      el(
        'tbody',
        {},
        rows.map((cells) =>
          el(
            'tr',
            {},
            cells.map((cell) => el('td', {}, cell)),
          ),
        ),
      ),
    ),
  )
}

// list は、左の表で選んだ項目の要約と操作を右に示す。IdMagic の管理コンソールの一覧と同じ操作である。
export function list({ columns, items, cells, label, pane, empty }) {
  if (items.length === 0)
    return el(
      'div',
      { class: 'card empty' },
      empty.map((text) => el('p', {}, text)),
    )
  const detail = el('section', { class: 'card pad' })
  const rows = items.map((item) => {
    const choose = el(
      'button',
      { type: 'button', class: 'row', onclick: () => select(item) },
      label(item),
    )
    const row = el(
      'tr',
      { class: 'selectable', onclick: () => select(item) },
      el('td', {}, choose),
      cells(item).map((cell) => el('td', {}, cell)),
    )
    return { item, row, choose }
  })
  function select(selected) {
    for (const { item, row, choose } of rows) {
      row.classList.toggle('selected', item === selected)
      choose.setAttribute('aria-pressed', String(item === selected))
    }
    detail.replaceChildren(...pane(selected))
  }
  select(items[0])
  return el(
    'div',
    { class: 'split' },
    el(
      'div',
      { class: 'card scroll' },
      el(
        'table',
        {},
        el(
          'thead',
          {},
          el(
            'tr',
            {},
            columns.map((column) => el('th', { scope: 'col' }, column)),
          ),
        ),
        el(
          'tbody',
          {},
          rows.map(({ row }) => row),
        ),
      ),
    ),
    detail,
  )
}

export const paneActions = (path, remove) =>
  el(
    'div',
    { class: 'pane-actions' },
    link(t('Details', '詳細'), path, 'primary'),
    link(t('Edit', '編集'), `${path}/edit`, 'outline'),
    button(t('Delete', '削除'), remove, 'danger'),
  )

export function confirmDeletion({ target, description, action, done }) {
  const alert = alertArea()
  const confirm = button(
    t('Delete', '削除'),
    () =>
      run(confirm, alert, async () => {
        await action()
        dialog.close()
        await done()
        notify(t(`Deleted ${target}.`, `${target} を削除しました。`))
      }),
    'danger',
  )
  const dialog = el(
    'dialog',
    { 'aria-labelledby': 'dialog-title', onclose: () => dialog.remove() },
    el(
      'div',
      { class: 'stack' },
      el('h2', { id: 'dialog-title' }, t('Delete', '削除')),
      el('p', { class: 'mono' }, target),
      el('p', { class: 'muted' }, description),
      alert,
      el(
        'div',
        { class: 'actions' },
        button(t('Cancel', 'キャンセル'), () => dialog.close()),
        confirm,
      ),
    ),
  )
  document.body.append(dialog)
  dialog.showModal()
}

// --- フォーム ---

export function field(label, input, hint) {
  return el(
    'label',
    { class: 'field' },
    el('span', {}, label),
    input,
    hint ? el('small', {}, hint) : null,
  )
}
export function check(label, checked, onchange) {
  const input = el('input', { type: 'checkbox', checked, onchange })
  return { input, node: el('label', { class: 'check' }, input, el('span', {}, label)) }
}
export function choice(options, selected) {
  return el(
    'select',
    {},
    options.map(([value, label]) => el('option', { value, selected: value === selected }, label)),
  )
}
let radioGroups = 0
// radios は、説明を持つ選択肢を枠で並べる。options は [値, 名前, 説明] である。
export function radios(legend, options, selected, onchange) {
  radioGroups += 1
  const name = `choice-${radioGroups}`
  let value = selected
  return {
    node: el(
      'fieldset',
      {},
      el('legend', {}, legend),
      el(
        'div',
        { class: 'choices' },
        options.map(([id, label, hint]) =>
          el(
            'label',
            { class: 'choice' },
            el('input', {
              type: 'radio',
              name,
              value: id,
              checked: id === selected,
              onchange: () => {
                value = id
                onchange?.(id)
              },
            }),
            el('span', {}, el('strong', {}, label), hint ? el('small', {}, hint) : null),
          ),
        ),
      ),
    ),
    read: () => value,
  }
}
export function section(title, description, ...children) {
  return el(
    'section',
    { class: 'section' },
    el(
      'div',
      { class: 'section-head' },
      el('h2', {}, title),
      description ? el('p', { class: 'muted' }, description) : null,
    ),
    children,
  )
}
export function form({ sections, submit, submitLabel, cancel }) {
  const alert = alertArea()
  return el(
    'div',
    { class: 'stack' },
    alert,
    el(
      'form',
      {
        class: 'card',
        onsubmit: (event) => {
          event.preventDefault()
          run(event.submitter, alert, submit)
        },
      },
      sections,
      el(
        'div',
        { class: 'footer' },
        link(t('Cancel', 'キャンセル'), cancel, 'outline'),
        el('button', { type: 'submit', class: 'primary' }, submitLabel),
      ),
    ),
  )
}

// repeated は、行を足したり消したりできる一覧である。make は初期値から { node, read } を作る。
export function repeated(items, addLabel, make) {
  const rows = []
  const holder = el('div', { class: 'stack' })
  const add = (item) => {
    const row = make(item)
    const box = el(
      'div',
      { class: 'item' },
      row.node,
      el(
        'div',
        { class: 'actions' },
        button(
          t('Remove', '取り除く'),
          () => {
            rows.splice(rows.indexOf(row), 1)
            box.remove()
          },
          'danger small',
        ),
      ),
    )
    rows.push(row)
    holder.append(box)
    return box
  }
  for (const item of items) add(item)
  return {
    node: el(
      'div',
      { class: 'stack' },
      holder,
      el(
        'div',
        {},
        button(addLabel, () => add(undefined).querySelector('input, select')?.focus(), 'small'),
      ),
    ),
    read: () => rows.map((row) => row.read()),
  }
}

export const pathPattern = '[a-z0-9]([a-z0-9\\-]{0,61}[a-z0-9])?'

// publicPath は名前（公開パス）の入力で、できあがるMCP サーバーの URL を入力に合わせて示す。
export function publicPath(value) {
  const preview = mono('')
  const show = () => {
    preview.textContent = state.session.mcp_base_url + (input.value.trim() || '…')
  }
  const input = el('input', {
    required: true,
    pattern: pathPattern,
    value,
    placeholder: 'docs',
    oninput: show,
    title: t('Lowercase letters, digits and hyphens', '英小文字、数字、ハイフン'),
  })
  show()
  return {
    input,
    set: (name) => {
      input.value = name
      show()
    },
    node: el(
      'label',
      { class: 'field' },
      el('span', {}, t('Name', '名前')),
      input,
      el(
        'small',
        {},
        t(
          'Becomes the end of the URL that clients connect to. Lowercase letters, digits and hyphens.',
          'クライアントが接続する URL の末尾になります。英小文字、数字、ハイフンを使います。',
        ),
      ),
      el('small', {}, t('MCP server URL: ', 'MCP サーバーの URL：'), preview),
    ),
  }
}

export function notFound(section, path) {
  page(
    { trail: [[section, path]], title: t('Not found', '見つかりません') },
    el(
      'div',
      { class: 'card empty' },
      el(
        'p',
        {},
        t('It may have been deleted or renamed.', '削除されたか、名前が変わった可能性があります。'),
      ),
      link(t('Back to the list', '一覧に戻る'), path),
    ),
  )
}
