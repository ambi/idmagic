import { posix } from 'node:path'
import { UI_PAGE_DIRECTORY as root } from '../../workspace/src/document-layout.ts'
import { moduleFlow } from './ui-flow.ts'
import { defaultData, type UiCatalog } from './ui-pages.ts'

type UiPage = UiCatalog['pages'][number]
const userInterface = 'docs/design/application/user-interface.md'

function cell(value: string): string {
  return value
    .replaceAll('&', '&amp;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('|', '&#124;')
    .replaceAll('\n', ' ')
}

function pagePath(page: UiPage): string {
  return `docs/modules/${page.module}/pages/${page.id}.md`
}

function link(from: string, target: string, label: string): string {
  return `[${cell(label)}](${posix.relative(posix.dirname(from), target)})`
}

function introduction(title: string, purpose: string): string[] {
  return [
    `# ${title}`,
    '',
    `この文書は、${purpose}を示す。`,
    '',
    'TypeSpec の UI 宣言から `mise run generate-ui-pages` で生成する。手で編集しない。',
    '',
  ]
}

function summary(pages: readonly UiPage[], path: string): string[] {
  return [
    '| ページ | URL | 目的 |',
    '| --- | --- | --- |',
    ...pages.map(
      (page) =>
        `| ${link(path, pagePath(page), page.name)} | \`${page.path}\` | ${cell(page.purpose)} |`,
    ),
    '',
  ]
}

type UiAction = UiPage['actions'][number]
type ActionColumn = {
  name: string
  value: (action: UiAction) => string
  /** 省いた値を表す。すべての操作が当てはまる列は表に出さない。 */
  isDefault?: (action: UiAction) => boolean
}

function actionTable(page: UiPage, destination: (id: string) => string): string[] {
  const candidates: ActionColumn[] = [
    { name: '操作', value: (action) => action.id },
    {
      name: '起点',
      value: (action) => action.from,
      isDefault: (action) => action.from === 'ready',
    },
    { name: '契機', value: (action) => cell(action.event) },
    {
      name: '条件',
      value: (action) => cell(action.condition),
      isDefault: (action) => action.condition === '常時',
    },
    {
      name: 'API',
      value: (action) =>
        cell(
          action.operations
            .map((name) => name.replace(/^IdMagic\.(\w+)\.Operations\./, '$1.'))
            .join('、') || 'なし',
        ),
      isDefault: (action) => action.operations.length === 0,
    },
    { name: '結果', value: (action) => cell(action.result) },
    {
      name: '到達先',
      value: (action) => {
        const target =
          action.destination === page.id ? 'このページ' : destination(action.destination)
        return action.toState === 'ready' ? target : `${target}（${action.toState}）`
      },
    },
    {
      name: 'データ',
      value: (action) => cell(action.data),
      isDefault: (action) => action.data === defaultData(action.mode),
    },
  ]
  const columns = candidates.filter(({ isDefault }) => !isDefault || !page.actions.every(isDefault))
  const row = (cells: string[]) => `| ${cells.join(' | ')} |`
  return [
    row(columns.map((column) => column.name)),
    row(columns.map(() => '---')),
    ...page.actions.map((action) => row(columns.map((column) => column.value(action)))),
  ]
}

function detail(page: UiPage, catalog: UiCatalog): string {
  const path = pagePath(page)
  const areaName = catalog.areas.find((one) => one.id === page.area)?.name ?? page.area
  const destinationLink = (id: string) => {
    const target = catalog.pages.find((one) => one.id === id)
    return target
      ? link(path, pagePath(target), target.name)
      : (catalog.destinations.find((one) => one.id === id)?.name ?? id)
  }
  const lines = [
    `# ${page.name}`,
    '',
    `${page.purpose.replace(/。$/, '')}。`,
    '',
    `- URL：\`${page.path}\`（ID：\`${page.id}\`）`,
    `- 分類：${link(path, `${root}/${page.area}/README.md`, areaName)} / ${link(path, `${root}/${page.area}/${page.category}/README.md`, page.categoryName)}`,
    `- 入口：${cell(page.entry)}`,
    `- 生成元：${link(path, page.source, 'pages.tsp')}（\`mise run generate-ui-pages\` で生成する。手で編集しない）`,
    '',
    '## 表示内容',
    '',
    ...page.content.map((one) => `- ${cell(one)}`),
    '',
    '## 操作',
    '',
    ...actionTable(page, destinationLink),
    '',
  ]
  const states = Object.entries(page.states).filter(([state]) => !page.commonStates.includes(state))
  if (states.length)
    lines.push(
      '## 固有の表示状態',
      '',
      '| 状態 | 表示 |',
      '| --- | --- |',
      ...states.map(([state, description]) => `| ${state} | ${cell(description)} |`),
      '',
    )
  return lines.join('\n')
}

/** UI の作業カテゴリで一覧を分け、詳細は一つのページを一つの文書にする。 */
export function renderUiDocuments(catalog: UiCatalog): Map<string, string> {
  const documents = new Map<string, string>()
  for (const page of catalog.pages) {
    if (
      ![page.id, page.module, page.area, page.category].every((value) =>
        /^[a-z][a-z0-9-]*$/.test(value),
      )
    )
      throw new Error(`UI の文書パスに使えない識別子: ${page.id}`)
  }
  const indexPath = `${root}/README.md`
  const index = introduction('UI ページ', '利用者の作業で分類したページ設計の入口')
  index.push(
    '## 個別ページの読み方',
    '',
    '個別ページには、そのページに固有の内容だけを示す。共通の内容は次の場所で読む。',
    '',
    '- 利用者と利用条件は、[領域](#領域)の索引が示す。',
    `- 状態の名前と表示の仕方は、[共通の UI 設計](${posix.relative(root, userInterface)}#表示状態)が定める。`,
    `- 入力項目は実装の画面が持つ。受理範囲は API 契約と[検証の分担](${posix.relative(root, userInterface)}#検証の分担)が定める。`,
    '- 操作の表に列がなければ、どの操作もデフォルトの値を取る。',
    '',
    '| 列 | デフォルトの値 |',
    '| --- | --- |',
    '| 起点 | `ready` の状態 |',
    '| 条件 | 常時 |',
    '| API | なし。UI の中で完結する |',
    `| データ | ページ内を更新する操作は${defaultData('data')}、ほかのページへ移る操作は${defaultData('navigation')} |`,
    '',
    '到達先に状態がなければ、`ready` へ移る。',
    '',
  )
  index.push('## 主担当のモジュール', '', '| モジュール | ページ数 |', '| --- | --- |')
  for (const module of new Set(catalog.pages.map((page) => page.module))) {
    const pages = catalog.pages.filter((page) => page.module === module)
    const moduleName = catalog.moduleNames[module] ?? module
    index.push(
      `| ${link(indexPath, `docs/modules/${module}/pages/README.md`, moduleName)} | ${pages.length} |`,
    )
  }
  index.push('')
  index.push('## 領域', '', '| 領域 | カテゴリ | ページ数 |', '| --- | --- | --- |')
  for (const { id: area, name, actor, context } of catalog.areas) {
    const pages = catalog.pages.filter((page) => page.area === area)
    if (!pages.length) continue
    const areaPath = `${root}/${area}/README.md`
    const categories = new Map(pages.map((page) => [page.category, page.categoryName]))
    index.push(
      `| ${link(indexPath, areaPath, name)} | ${[...categories.values()].map(cell).join('、')} | ${pages.length} |`,
    )
    const areaLines = introduction(name, `${name}の作業カテゴリ`)
    areaLines.push(
      `${link(areaPath, indexPath, 'UI ページへ戻る')}`,
      '',
      '## 利用者と利用条件',
      '',
      `${actor}が使う。${context}`,
      '',
      '## 作業カテゴリ',
      '',
      '| カテゴリ | ページ数 |',
      '| --- | --- |',
    )
    for (const [category, categoryName] of categories) {
      const categoryPath = `${root}/${area}/${category}/README.md`
      const categoryPages = pages.filter((page) => page.category === category)
      areaLines.push(`| ${link(areaPath, categoryPath, categoryName)} | ${categoryPages.length} |`)
      const categoryLines = introduction(categoryName, `${categoryName}のページ一覧`)
      categoryLines.push(
        `${link(categoryPath, indexPath, 'UI ページ')} / ${link(categoryPath, areaPath, name)}`,
        '',
        '## ページ一覧',
        '',
        ...summary(categoryPages, categoryPath),
      )
      documents.set(categoryPath, categoryLines.join('\n'))
      for (const page of categoryPages) documents.set(pagePath(page), detail(page, catalog))
    }
    documents.set(areaPath, `${areaLines.join('\n')}\n`)
  }
  index.push(
    '',
    '## 共通の設計',
    '',
    `- ${link(indexPath, userInterface, 'UI の共通規則')}`,
    `- ${link(indexPath, 'docs/design/application/frontend.md', 'フロントエンド設計')}`,
    `- ${link(indexPath, 'docs/modules/frontend/pages/shared.md', '共通表示と外部の到達先')}`,
    '',
  )
  documents.set(indexPath, index.join('\n'))
  const shared = introduction(
    '共通表示と外部の到達先',
    'ページを数える際に区別する共有要素と外部システム',
  )
  shared.push(
    '[Frontend のページへ戻る](README.md)',
    '',
    '## 共通表示と外部の到達先',
    '',
    '| 名前 | 識別子 | 区分 | 役割 |',
    '| --- | --- | --- | --- |',
  )
  for (const one of catalog.destinations)
    shared.push(
      `| ${cell(one.name)} | ${one.id} | ${one.kind === 'shared' ? '共通表示' : '外部'} | ${cell(one.description)} |`,
    )
  shared.push(
    '',
    '## ページを描画しない経路',
    '',
    '| 経路 ID | 区分 | 理由 |',
    '| --- | --- | --- |',
  )
  for (const note of catalog.routeNotes)
    shared.push(`| \`${note.route}\` | ${note.kind} | ${cell(note.reason)} |`)
  documents.set('docs/modules/frontend/pages/shared.md', `${shared.join('\n')}\n`)
  for (const module of new Set([...catalog.pages.map((page) => page.module), 'frontend'])) {
    const path = `docs/modules/${module}/pages/README.md`
    const name = catalog.moduleNames[module] ?? module
    const pages = catalog.pages.filter((page) => page.module === module)
    const lines = introduction(`${name} のページ`, `${name} が主担当となるページの設計`)
    lines.push(
      `${link(path, `docs/modules/${module}/README.md`, `${name} のモジュール設計`)} / ${link(path, indexPath, 'UI 全体の索引')}`,
      '',
    )
    const flows = catalog.flows.filter((flow) => flow.module === module)
    if (flows.length)
      lines.push(
        '## 主な利用手順',
        '',
        '枠は利用者に見えるページや表示、矢印は次へ進む操作を示す。破線は戻り道、枠の破線はシステム外の表示である。',
        '',
      )
    for (const flow of flows) {
      lines.push(
        `### ${flow.name}`,
        '',
        flow.goal,
        '',
        '```mermaid',
        moduleFlow(flow, catalog),
        '```',
        '',
      )
      for (const note of flow.notes) lines.push(`- ${note}`)
      lines.push('')
      const pagesInFlow = new Set(flow.views.map((view) => view.page))
      lines.push(
        `ページの詳細：${pages
          .filter((page) => pagesInFlow.has(page.id))
          .map((page) => link(path, pagePath(page), page.name))
          .join('、')}`,
        '',
      )
    }
    for (const [category, categoryName] of new Map(
      pages.map((page) => [page.category, page.categoryName]),
    )) {
      lines.push(
        `## ${categoryName}`,
        '',
        ...summary(
          pages.filter((page) => page.category === category),
          path,
        ),
      )
    }
    if (module === 'frontend')
      lines.push('## 共通表示', '', '[共通表示と外部の到達先](shared.md)', '')
    documents.set(path, lines.join('\n'))
  }
  return documents
}
