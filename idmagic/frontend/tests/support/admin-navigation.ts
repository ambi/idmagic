import { shellDictionary } from '../../src/components/shell.i18n'
import type { Page } from './page'
import { POLL_INTERVAL_MS } from './polling'

// 製品のメニュー定義から生成せず、E2E がたどる表示名と遷移先を固定する。
export const adminNavigationPages = [
  {
    key: 'applications',
    label: [shellDictionary.ja.applications, shellDictionary.en.applications],
    group: [shellDictionary.ja.navApplications, shellDictionary.en.navApplications],
    path: '/admin/applications',
    marker: 'admin-applications',
  },
  {
    key: 'groups',
    label: [shellDictionary.ja.groups, shellDictionary.en.groups],
    group: [shellDictionary.ja.navDirectory, shellDictionary.en.navDirectory],
    path: '/admin/groups',
    marker: 'admin-groups',
  },
  {
    key: 'agents',
    label: [shellDictionary.ja.agentList, shellDictionary.en.agentList],
    group: [shellDictionary.ja.navDirectory, shellDictionary.en.navDirectory],
    path: '/admin/agents',
    marker: 'admin-agents',
  },
  {
    key: 'risky-sign-ins',
    label: [shellDictionary.ja.riskySignIns, shellDictionary.en.riskySignIns],
    group: [shellDictionary.ja.navSecurity, shellDictionary.en.navSecurity],
    path: '/admin/risky-sign-ins',
    marker: 'admin-risky-sign-ins',
  },
  {
    key: 'audit-events',
    label: [shellDictionary.ja.auditEvents, shellDictionary.en.auditEvents],
    group: [shellDictionary.ja.navOperations, shellDictionary.en.navOperations],
    path: '/admin/audit_events',
    marker: 'admin-audit-events',
  },
  {
    key: 'mcp-resource-servers',
    label: [shellDictionary.ja.mcpServers, shellDictionary.en.mcpServers],
    group: [shellDictionary.ja.navApplications, shellDictionary.en.navApplications],
    path: '/admin/mcp-resource-servers',
    marker: 'admin-mcp-resource-servers',
  },
  {
    key: 'cross-app-access',
    label: [shellDictionary.ja.crossAppAccess, shellDictionary.en.crossAppAccess],
    group: [shellDictionary.ja.navApplications, shellDictionary.en.navApplications],
    path: '/admin/cross-app-access',
    marker: 'admin-cross-app-access',
  },
  {
    key: 'keys',
    label: [shellDictionary.ja.signingKeys, shellDictionary.en.signingKeys],
    group: [shellDictionary.ja.navOperations, shellDictionary.en.navOperations],
    path: '/admin/keys',
    marker: 'admin-keys',
  },
  {
    key: 'tenant-attributes',
    label: [shellDictionary.ja.userAttributes, shellDictionary.en.userAttributes],
    group: [shellDictionary.ja.navDirectory, shellDictionary.en.navDirectory],
    path: '/admin/tenant/attributes',
    marker: 'admin-tenant-attributes',
  },
  {
    key: 'settings',
    label: [shellDictionary.ja.settings, shellDictionary.en.settings],
    group: [shellDictionary.ja.navOperations, shellDictionary.en.navOperations],
    path: '/admin/settings',
    marker: 'admin-settings',
  },
] as const

type AdminNavigationPage = (typeof adminNavigationPages)[number]

export async function clickAdminNavigation(
  view: Pick<Page, 'evaluate'>,
  page: AdminNavigationPage,
): Promise<void> {
  const state = await view.evaluate(`(() => {
    const nav = [...document.querySelectorAll('nav')]
      .find((node) => [${JSON.stringify(shellDictionary.ja.adminNavigation)}, ${JSON.stringify(shellDictionary.en.adminNavigation)}].includes(node.getAttribute('aria-label')))
    const link = [...(nav?.querySelectorAll('a') ?? [])]
      .find((node) => ${JSON.stringify(page.label)}.includes(node.textContent.trim()))
    if (link) { link.click(); return 'clicked' }
    const section = [...(nav?.querySelectorAll('section') ?? [])]
      .find((node) => ${JSON.stringify(page.group)}.includes(node.getAttribute('aria-label')))
    const trigger = section?.querySelector('button[aria-haspopup="menu"]')
    if (!trigger) return 'missing'
    trigger.click()
    return 'opened'
  })()`)
  if (state === 'clicked') return
  if (state === 'opened') {
    const deadline = Date.now() + 10_000
    while (Date.now() < deadline) {
      const clicked = await view.evaluate(`(() => {
        const link = [...document.querySelectorAll('[role="menuitem"]')]
          .find((node) => ${JSON.stringify(page.label)}.includes(node.textContent.trim()))
        if (!link) return false
        link.click()
        return true
      })()`)
      if (clicked === true) return
      await Bun.sleep(POLL_INTERVAL_MS)
    }
  }
  throw new Error(`admin navigation link not found: ${page.path}`)
}

// 項目名を、移った先の画面の見出しとタブの題名の先頭に見つけるまで待つ (REQ-FRONTEND-010)。
// 表示言語は実行環境で決まるので、項目の日英どちらかの名前と一致すればよい。
export async function waitForPageNamedAfter(
  view: Page,
  page: AdminNavigationPage,
  timeoutMs = 10_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  let seen = ''
  while (Date.now() < deadline) {
    seen = String(
      await view
        .evaluate(
          `JSON.stringify([document.querySelector('main h1')?.textContent?.trim() ?? '', document.title.split(' | ')[0]])`,
        )
        .catch(() => '[]'),
    )
    const [heading, title] = JSON.parse(seen) as [string?, string?]
    if (heading && heading === title && page.label.some((label) => label === heading)) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(
    `page ${page.key} is not named ${page.label.join(' / ')}: [heading, title]=${seen}`,
  )
}
