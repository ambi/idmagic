import { mcpAssignmentsDictionary } from '../../src/features/mcp-assignments/mcpAssignments.i18n'
import {
  chooseSearchOption,
  setSelectValue,
  uiOrigin,
  waitForPage,
  waitForText,
  type Page,
} from './fixtures'

const labels = mcpAssignmentsDictionary.en

// connectionPath は、表示名で登録した接続先の画面のパスを管理 API から求める。
export async function connectionPath(view: Page, name: string): Promise<string> {
  const id = await view.evaluate<string>(`(async () => {
    const api = await import('/src/api.ts')
    const servers = await api.listMcpResourceServers()
    return servers.find(server => server.name === ${JSON.stringify(name)}).id
  })()`)
  return `/realms/default/admin/mcp-resource-servers/${encodeURIComponent(id)}`
}

// assignServer は、割当の画面で未割当の主体に割り当てる。scopes を省くと、登録のスコープをすべて選ぶ。
export async function assignServer(
  view: Page,
  path: string,
  kind: 'user' | 'group' | 'agent',
  name: string,
  scopes?: string[],
): Promise<void> {
  await view.navigate(`${uiOrigin}${path}/assignments`)
  await waitForPage(view, 'admin-mcp-resource-server-assignments')
  // 主体の区分ごとに節が分かれ、同じ名前の欄とボタンを持つので、節の id で選ぶ。
  const audience = kind === 'agent' ? 'agents' : 'users'
  const form = `form[aria-labelledby="${audience}-add"]`
  await setSelectValue(view, `#${audience}-kind`, kind)
  await chooseSearchOption(view, `#${audience}-subject`, name, name)
  const available = await view.evaluate<string[]>(
    `[...document.querySelectorAll(${JSON.stringify(`${form} fieldset label`)})].map((label) => label.textContent.trim())`,
  )
  for (const scope of scopes ?? available) {
    await view.evaluate(
      `[...document.querySelectorAll(${JSON.stringify(`${form} fieldset label`)})]
        .find((label) => label.textContent.trim() === ${JSON.stringify(scope)}).querySelector('input').click()`,
    )
  }
  await view.evaluate(
    `document.querySelector(${JSON.stringify(`${form} button[type="submit"]`)}).click()`,
  )
  await waitForText(view, labels.assigned.replace('{name}', name))
}
