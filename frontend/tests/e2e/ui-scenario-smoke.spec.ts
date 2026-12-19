import { accountHomeDictionary } from '../../src/features/account/AccountHomePage.i18n'
import { passwordRecoveryDictionary } from '../../src/features/auth-flow/PasswordRecoveryPages.i18n'
import { shellDictionary } from '../../src/components/shell.i18n'
import { systemTenantsDictionary } from '../../src/features/system-tenants/SystemTenantsPage.i18n'
// SCL に追加済みの UI シナリオを、まず画面到達性と主要導線の
// ブラウザ E2E として固定する。低レベル usecase の重複検査ではなく、
// SPA route loader、OIDC RP ログイン、サイドバー遷移、フォーム送信の接続を検証する。
import { test } from 'bun:test'
import {
  adminNavigationPages,
  clickAdminNavigation,
  waitForPageNamedAfter,
} from './admin-navigation'
import {
  openWebView,
  clickNavLinkByAnyText,
  demo,
  hasText,
  uiOrigin,
  waitForLocationPath,
  waitForPage,
  waitForAnyText,
  navigateAndLogin,
  navigateAndLoginAsSystemAdmin,
} from './fixtures'

test('login assistance pages render and forgot password has enumeration-safe success copy', async () => {
  const view = await openWebView({ width: 1280, height: 1600 })
  try {
    await view.navigate(`${uiOrigin}/forgot_password`)
    await waitForPage(view, 'forgot-password')
    await view.click('input[name="email"]')
    await view.type(demo.email)
    await view.click('button[type="submit"]')

    await waitForAnyText(view, [
      passwordRecoveryDictionary.ja.resetSent,
      passwordRecoveryDictionary.en.resetSent,
    ])

    await view.navigate(`${uiOrigin}/reset_password`)
    await waitForPage(view, 'reset-password')

    await waitForAnyText(view, [
      passwordRecoveryDictionary.ja.invalidResetLink,
      passwordRecoveryDictionary.en.invalidResetLink,
    ])
  } finally {
    view.close()
  }
}, 60_000)

test('account portal scenarios are reachable after account-audience login', async () => {
  const view = await openWebView({ width: 1280, height: 2000 })
  try {
    await navigateAndLogin(view, '/account', 'account-home')

    const pages = [
      [[shellDictionary.ja.apps, shellDictionary.en.apps], '/account/apps', 'account-apps'],
      [
        [shellDictionary.ja.profile, shellDictionary.en.profile],
        '/account/profile',
        'account-profile',
      ],
      [
        [accountHomeDictionary.ja.emailAddress, shellDictionary.en.emailAddresses],
        '/account/emails',
        'account-emails',
      ],
      [
        [shellDictionary.ja.security, shellDictionary.en.security],
        '/account/security',
        'account-security',
      ],
      [
        [shellDictionary.ja.activity, shellDictionary.en.activity],
        '/account/activity',
        'account-activity',
      ],
      [
        [shellDictionary.ja.connectedApps, shellDictionary.en.connectedApps],
        '/account/applications',
        'account-applications',
      ],
      [
        [shellDictionary.ja.dataAndPrivacy, shellDictionary.en.dataAndPrivacy],
        '/account/data',
        'account-data',
      ],
    ] as const

    for (const [label, path, marker] of pages) {
      await clickNavLinkByAnyText(
        view,
        [shellDictionary.ja.accountNavigation, shellDictionary.en.accountNavigation],
        [...label],
      )
      await waitForLocationPath(view, path)
      await waitForPage(view, marker)
    }
  } finally {
    view.close()
  }
}, 90_000)

//spec:covers REQ-FRONTEND-010: メニューの各項目から移った画面は、項目名を見出しとタブの題名に示す。
test('admin console scenarios are reachable after admin-audience login', async () => {
  const view = await openWebView({ width: 1280, height: 2200 })
  try {
    await navigateAndLogin(view, '/admin', 'admin-dashboard')

    for (const page of adminNavigationPages) {
      await clickAdminNavigation(view, page)
      await waitForLocationPath(view, page.path)
      await waitForPage(view, page.marker)
      await waitForPageNamedAfter(view, page)
    }
  } finally {
    view.close()
  }
}, 90_000)

// EX-SYSTEM-020-01、EX-SYSTEM-020-03: テナント横断の監査とジョブはシステムコンソールだけに
// あり、テナント管理コンソールには横断への入口が無い (REQ-SYSTEM-020)。経路も配線も本物を
// 通すので、画面の分離と API の分離がどちらも成立していないと通らない。
test('system console cross-tenant surfaces are reachable and the admin console has no cross-tenant toggle', async () => {
  const view = await openWebView({ width: 1280, height: 2200 })
  try {
    await navigateAndLoginAsSystemAdmin(view, '/system/tenants', 'system-tenants')

    const systemPages = [
      [
        [
          systemTenantsDictionary.ja.quotaAuditEventsRetained,
          systemTenantsDictionary.en.quotaAuditEventsRetained,
        ],
        '/system/audit-events',
        'system-audit-events',
      ],
      [[shellDictionary.ja.jobs, shellDictionary.en.jobs], '/system/jobs', 'system-jobs'],
    ] as const

    for (const [label, path, marker] of systemPages) {
      await clickNavLinkByAnyText(
        view,
        [shellDictionary.ja.systemNavigation, shellDictionary.en.systemNavigation],
        [...label],
      )
      await waitForLocationPath(view, path)
      await waitForPage(view, marker)
    }

    // 同じ操作者がテナント管理コンソールへ移ると、横断の切替はどこにも無い。
    for (const [path, marker] of [
      ['/admin/jobs', 'admin-jobs'],
      ['/admin/audit_events', 'admin-audit-events'],
    ] as const) {
      await view.navigate(`${uiOrigin}${path}`)
      await waitForPage(view, marker)
      for (const wording of ['全テナント横断', 'Across all tenants']) {
        if (await hasText(view, wording)) {
          throw new Error(`${path} still offers a cross-tenant toggle: ${wording}`)
        }
      }
    }
  } finally {
    view.close()
  }
}, 120_000)
