import { accountActivityDictionary } from '../../src/features/account/AccountActivityPage.i18n'
import { accountApplicationsDictionary } from '../../src/features/account/AccountApplicationsPage.i18n'
import { accountDataDictionary } from '../../src/features/account/AccountDataPage.i18n'
import { accountEmailsDictionary } from '../../src/features/account/AccountEmailsPage.i18n'
import { accountProfileDictionary } from '../../src/features/account/AccountProfilePage.i18n'
import { accountSecurityDictionary } from '../../src/features/account/AccountSecurityPage.i18n'
import { adminAgentsDictionary } from '../../src/features/admin-agents/AdminAgentsPage.i18n'
import { adminApplicationsDictionary } from '../../src/features/admin-applications/AdminApplicationsPage.i18n'
import { adminAuditEventsDictionary } from '../../src/features/admin-audit-events/AdminAuditEventsPage.i18n'
import { adminKeysDictionary } from '../../src/features/admin-keys/AdminKeysPage.i18n'
import { adminMcpResourceServersDictionary } from '../../src/features/admin-mcp-resource-servers/AdminMcpResourceServersPage.i18n'
import { adminSettingsDictionary } from '../../src/features/admin-settings/AdminSettingsPage.i18n'
import { adminTenantAttributesDictionary } from '../../src/features/admin-tenants/AdminTenantAttributesPage.i18n'
import { adminUsersDictionary } from '../../src/features/admin-users/AdminUsersPage.i18n'
import { brandingTabDictionary } from '../../src/features/admin-settings/BrandingTab.i18n'
import { commonDictionary } from '../../src/lib/i18n/common.i18n'
import { consentPageDictionary } from '../../src/features/auth-flow/ConsentPage.i18n'
import { credentialFlowDictionary } from '../../src/features/admin-agents/credentialFlow.i18n'
import { emailVerifyPageDictionary } from '../../src/features/auth-flow/EmailVerifyPage.i18n'
import { passwordRecoveryDictionary } from '../../src/features/auth-flow/PasswordRecoveryPages.i18n'
// 到達性スモークから一段進め、主要なブラウザ操作が API と接続されて
// ユーザー可視の成功状態へ到達することを検証する。
// 主要ユースケース追跡: REQ-AUTHENTICATION-013。
import { expect, test } from 'bun:test'
import {
  openWebView,
  authorizePath,
  clickButtonByAnyText,
  clickEnabledButtonByText,
  chooseSearchOption,
  clickButtonByText,
  clickElementByAriaLabel,
  clickLinkByText,
  clickMenuItemByText,
  clickSelector,
  clickSummaryByText,
  demo,
  POLL_INTERVAL_MS,
  navigateAndLogin,
  navigateAndLoginAsSystemAdmin,
  selectDropdownOption,
  setCheckboxValue,
  setInputValue,
  setSelectValue,
  setSelectValueAt,
  uiOrigin,
  waitForLocationHref,
  waitForPage,
  waitForUrl,
  waitForEmailURL,
  waitForInputValue,
  waitForText,
  totpCode,
} from './fixtures'

async function waitForPaginationPage(
  view: Bun.WebView,
  expected: number,
  timeoutMs = 15_000,
): Promise<number> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const position = String(
      await view.evaluate(`(() => [...document.querySelectorAll('span')]
        .map((element) => (element.textContent ?? '').trim())
        .find((text) => /^\\d+ \\/ \\d+$/.test(text)) ?? '')()`),
    )
    const match = position.match(/^(\d+) \/ (\d+)$/)
    if (match && Number(match[1]) === expected) return Number(match[2])
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout waiting for pagination page ${expected}`)
}

test('account profile can be updated from the browser', async () => {
  const view = await openWebView({ width: 1280, height: 2000 })
  try {
    await navigateAndLogin(view, '/account/profile', 'account-profile')

    const suffix = String(Date.now())
    const displayName = `Alice E2E ${suffix}`
    await clickLinkByText(view, accountProfileDictionary.en.edit)
    await waitForPage(view, 'account-profile-edit')
    await setInputValue(view, '#name', displayName)
    await setInputValue(view, '#given-name', 'Alice')
    await setInputValue(view, '#family-name', `Scenario ${suffix}`)
    await clickButtonByText(view, accountProfileDictionary.en.save)

    await waitForText(view, accountProfileDictionary.en.updated)
    await waitForText(view, displayName)
  } finally {
    view.close()
  }
}, 60_000)

test('account data export is triggered from the browser', async () => {
  const view = await openWebView({ width: 1280, height: 1600 })
  try {
    await navigateAndLogin(view, '/account/data', 'account-data')
    await view.evaluate(`(() => {
      window.__raDownloadClicked = false
      const original = HTMLAnchorElement.prototype.click
      HTMLAnchorElement.prototype.click = function () {
        window.__raDownloadClicked = true
        return original.call(this)
      }
    })()`)

    await clickButtonByText(view, accountDataDictionary.en.download)

    const deadline = Date.now() + 10_000
    while (Date.now() < deadline) {
      if ((await view.evaluate('window.__raDownloadClicked === true')) === true) {
        return
      }
      await Bun.sleep(POLL_INTERVAL_MS)
    }
    throw new Error('timeout waiting for data export download trigger')
  } finally {
    view.close()
  }
}, 60_000)

test('admin general settings can be updated from the browser', async () => {
  const view = await openWebView({ width: 1280, height: 1800 })
  try {
    await navigateAndLogin(view, '/admin/settings', 'admin-settings')

    const displayName = `Default organization ${Date.now()}`
    await clickButtonByText(view, adminSettingsDictionary.en.edit)
    await setInputValue(view, '#display-name', displayName)
    await clickButtonByText(view, accountProfileDictionary.en.save)

    await waitForText(view, adminSettingsDictionary.en.displayNameUpdatedNotice)
    await waitForText(view, displayName)
  } finally {
    view.close()
  }
}, 60_000)

// 1x1 の PNG。サーバーは形式を検証するので、署名だけでなく画像として完結したものを送る。
const logoPNGBase64 =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII='

//spec:covers REQ-TENANCY-004, EX-TENANCY-004-03: 管理画面からアップロードしたロゴの realm 配下の logo_url が、開発用ゲートウェイ越しに同じ PNG を返す。
test('admin logo upload is served back through the gateway under the realm', async () => {
  const view = await openWebView({ width: 1280, height: 1800 })
  const logoPreview = `document.querySelector('img[src*="/tenant-branding-assets/logo/"]')?.getAttribute('src') ?? ''`
  try {
    await navigateAndLogin(view, '/admin/settings', 'admin-settings')
    await clickButtonByText(view, adminSettingsDictionary.en.tabBrandingLabel)
    await waitForText(view, brandingTabDictionary.en.logoHint)

    // 非表示の file input へ File を渡し、Upload ボタンから選んだときと同じ change を起こす。
    await view.evaluate(`(() => {
      const bytes = Uint8Array.from(atob(${JSON.stringify(logoPNGBase64)}), (c) => c.charCodeAt(0))
      const input = document.querySelector('input[type="file"]')
      const transfer = new DataTransfer()
      transfer.items.add(new File([bytes], 'logo.png', { type: 'image/png' }))
      input.files = transfer.files
      input.dispatchEvent(new Event('change', { bubbles: true }))
    })()`)

    let logoURL = ''
    const deadline = Date.now() + 15_000
    while (logoURL === '' && Date.now() < deadline) {
      logoURL = String(await view.evaluate(logoPreview))
      if (logoURL === '') await Bun.sleep(POLL_INTERVAL_MS)
    }
    expect(logoURL).toMatch(/^\/realms\/default\/tenant-branding-assets\/logo\/[^/]+$/)

    // ゲートウェイが転送しなければ SPA の index.html が 200 で返るので、状態番号ではなく
    // Content-Type と本文のバイト列で backend まで届いたことを確かめる。
    const response = await fetch(`${uiOrigin}${logoURL}`)
    expect(response.status).toBe(200)
    expect(response.headers.get('content-type')).toBe('image/png')
    expect(
      Buffer.from(await response.arrayBuffer()).equals(Buffer.from(logoPNGBase64, 'base64')),
    ).toBe(true)
  } finally {
    // default テナントの branding を後続のテストへ残さない。
    if (String(await view.evaluate(logoPreview)) !== '') {
      await clickButtonByText(view, brandingTabDictionary.en.remove)
      const deadline = Date.now() + 15_000
      while (String(await view.evaluate(logoPreview)) !== '' && Date.now() < deadline) {
        await Bun.sleep(POLL_INTERVAL_MS)
      }
    }
    view.close()
  }
}, 60_000)

test('admin can create a shared SAML identity provider profile', async () => {
  const view = await openWebView({ width: 1280, height: 2200 })
  try {
    await navigateAndLogin(
      view,
      '/admin/settings/saml-idp-profiles/new',
      'admin-saml-idp-profile-create',
    )

    const profileName = `SAML partner ${Date.now()}`
    await setInputValue(view, '#saml-profile-name', profileName)
    await clickEnabledButtonByText(view, adminUsersDictionary.en.add)

    await waitForInputValue(view, profileName)
    await waitForText(view, adminSettingsDictionary.en.samlProfileSharedLabel)
  } finally {
    view.close()
  }
}, 60_000)

test('admin API access token lifecycle works with selected SCIM scopes', async () => {
  const view = await openWebView({ width: 1280, height: 2200 })
  try {
    await navigateAndLogin(view, '/admin/api-tokens', 'admin-api-tokens')
    await waitForText(view, adminSettingsDictionary.en.connectionInfoHeading)

    await clickLinkByText(view, adminSettingsDictionary.en.issueToken)
    await waitForPage(view, 'admin-api-token-create')
    const tokenDescription = `SCIM E2E ${Date.now()}`
    await setInputValue(view, '#token-desc', tokenDescription)
    await clickSummaryByText(view, adminSettingsDictionary.en.scimScopesHeading)
    await view.click('input[value="scim:users:read"]')
    await view.click('input[value="scim:users:write"]')
    await clickButtonByText(view, adminSettingsDictionary.en.issueToken)

    await waitForText(view, adminSettingsDictionary.en.apiTokenIssuedNotice)
    expect(
      await view.evaluate(`(() => [...document.querySelectorAll('input')]
        .map((input) => input.value)
        .find((value) => value.split('.').length === 3) ?? '')()`),
    ).toMatch(/^[^.]+\.[^.]+\.[^.]+$/)
    await clickLinkByText(view, adminSettingsDictionary.en.backToTokens)
    await waitForPage(view, 'admin-api-tokens')
    await waitForText(view, tokenDescription)

    // 失効済みのトークンの行にも無効な「Revoked」ボタンが並ぶので、このテストで発行した行の
    // ボタンを押す。一覧の並びは、同じテナントに残る他のトークンに左右される。
    const revoked = await view.evaluate(`(() => {
      const row = [...document.querySelectorAll('tr')]
        .find((node) => (node.textContent ?? '').includes(${JSON.stringify(tokenDescription)}))
      const button = row?.querySelector('button')
      if (!(button instanceof HTMLButtonElement) || button.disabled) return false
      button.click()
      return true
    })()`)
    expect(revoked).toBe(true)
    await clickSelector(view, '[role="dialog"] button:last-child')
    await waitForText(view, adminSettingsDictionary.en.tokenRevokedNotice)
  } finally {
    view.close()
  }
}, 60_000)

// selectMcpResourceServerRow は、URI が一致する行を選び、その行の削除ボタンが詳細の欄に
// 現れるまで待つ。表示名は前の実行の残りと重なりうるので、行は URI で特定する。
async function selectMcpResourceServerRow(
  view: Bun.WebView,
  resource: string,
  deleteButton: string,
  timeoutMs = 10_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const selected = await view.evaluate(`(() => {
      if (${deleteButton} !== null) return true
      const cell = [...document.querySelectorAll('tbody td')]
        .find((td) => td.textContent?.trim() === ${JSON.stringify(resource)})
      cell?.closest('tr')?.click()
      return false
    })()`)
    if (selected === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout selecting the MCP resource server row: ${resource}`)
}

test('admin MCP resource server lifecycle works from the browser', async () => {
  const view = await openWebView({ width: 1280, height: 1800 })
  try {
    await navigateAndLogin(view, '/admin/mcp-resource-servers', 'admin-mcp-resource-servers')

    const resource = `https://mcp-${Date.now()}.example.com`
    // register/edit now live on dedicated routes reached via links,
    // not an inline form on the list page, so the resulting notice from the old
    // same-page flow no longer carries across the redirect back to the list.
    await clickLinkByText(view, adminMcpResourceServersDictionary.en.registerResourceServer)
    await waitForUrl(view, /\/admin\/mcp-resource-servers\/new$/)
    await setInputValue(view, '#resource', resource)
    await setInputValue(view, '#name', 'MCP E2E')
    // 段階のスコープ（mcp.read など）は割当から載るので、登録のスコープには使えない。
    await setInputValue(view, '#scopes', 'files:read, files:write')
    // Gateway を使わない接続先として登録し、登録後に一覧へ戻る。
    // 送信のボタンは文言でなく形で選ぶ。
    await view.evaluate(`document.querySelector('form button[type="submit"]').click()`)
    await waitForPage(view, 'admin-mcp-resource-server-detail')
    await view.navigate(view.url.replace(/\/admin\/.*$/, '/admin/mcp-resource-servers'))
    await waitForUrl(view, /\/admin\/mcp-resource-servers$/)
    await waitForText(view, resource)

    // 他の spec も同じテナントへ接続先を登録するので、操作と確認は自分の行に限る。
    // 一覧は既定で先頭の行を選び、編集と削除は選択中の行の詳細の欄にだけ出る。
    // 実行順によって先頭は別の接続先になるので、URI が一致する行を選んでから操作する。
    // 削除ボタンの aria-label が URI を含み、その二つ上の要素が名前と状態を持つ。
    const deleteButton = `document.querySelector(${JSON.stringify(`[aria-label="Delete: ${resource}"]`)})`
    await selectMcpResourceServerRow(view, resource, deleteButton)
    await view.evaluate(`${deleteButton}.parentElement.querySelector('a[href$="/edit"]').click()`)
    await waitForUrl(view, /\/admin\/mcp-resource-servers\/[^/]+\/edit$/)
    await setInputValue(view, '#name', 'MCP E2E updated')
    await setInputValue(view, '#scopes', 'files:read')
    await setSelectValue(view, '#state', 'disabled')
    await clickButtonByText(view, adminMcpResourceServersDictionary.en.update)
    // 'Disabled' is also literal <option> text in the still-current edit form, so wait
    // for the post-save redirect back to the list before asserting the committed state.
    await waitForUrl(view, /\/admin\/mcp-resource-servers$/)
    await waitForText(view, 'MCP E2E updated')
    // 一覧へ戻ると選択も先頭へ戻るので、もう一度自分の行を選ぶ。
    await selectMcpResourceServerRow(view, resource, deleteButton)
    expect(
      await view.evaluate(`${deleteButton}.parentElement.parentElement.textContent`),
    ).toContain(adminMcpResourceServersDictionary.en.statusDisabled)

    await clickElementByAriaLabel(view, `Delete: ${resource}`)
    await view.click('[role="dialog"] button:last-child')
    // 削除の通知は URI ではなく表示名で示す。
    await waitForText(
      view,
      adminMcpResourceServersDictionary.en.deletedNotice.replace('{resource}', 'MCP E2E updated'),
    )
    expect(await view.evaluate(`${deleteButton} === null`)).toBe(true)
  } finally {
    view.close()
  }
}, 60_000)

test('admin signing key rotation action is available to tenant admins', async () => {
  const view = await openWebView({ width: 1280, height: 1800 })
  try {
    await navigateAndLogin(view, '/admin/keys', 'admin-keys')
    await waitForText(view, adminKeysDictionary.en.pageTitle)
    expect(
      await view.evaluate<boolean>(`(() => [...document.querySelectorAll('button')]
        .some((button) => (button.textContent ?? '').includes(${JSON.stringify(adminKeysDictionary.en.executeRotate)})))()`),
    ).toBe(true)
  } finally {
    view.close()
  }
}, 60_000)

test('account connected application consent can be revoked from the browser', async () => {
  const view = await openWebView({ width: 1280, height: 2000 })
  try {
    // 先に account audience でログインして browser session を確立する。新規 WebView
    // から直接 /authorize を開くとログインコンテキストが作られる前に SPA route を読むため、
    // consent の受理経路を安定して観測できない。
    await navigateAndLogin(view, '/account/applications', 'account-applications')
    await view.navigate(`${uiOrigin}${authorizePath(`consent-revoke-${Date.now()}`)}`)
    const deadline = Date.now() + 15_000
    let needsConsent = false
    while (Date.now() < deadline) {
      if (view.url.includes('localhost:3000/callback')) break
      if (
        (await view.evaluate(`document.querySelector('meta[name="idmagic:page"]')?.content`)) ===
        'consent'
      ) {
        needsConsent = true
        break
      }
      await Bun.sleep(POLL_INTERVAL_MS)
    }
    if (needsConsent)
      await clickButtonByAnyText(view, [
        consentPageDictionary.ja.allow,
        consentPageDictionary.en.allow,
      ])
    await waitForUrl(view, /localhost:3000\/callback/)

    await view.navigate(`${uiOrigin}/account/applications`)
    await waitForPage(view, 'account-applications')
    // demo-client は client_name を持たないため、Application カタログ名 "Demo Client" へ
    // 解決される。UUID は補助表記に留まる。
    await waitForText(view, 'Demo Client')
    // 同じ利用者で同意する他の spec (front-channel-logout など) の同意も一覧に残るので、
    // 先頭のボタンではなく Demo Client の名前を持つボタンを押し、一覧の空表示ではなくそのボタンの消失を確かめる。
    const revokeLabel = accountApplicationsDictionary.en.revokeLabel.replace(
      '{name}',
      'Demo Client',
    )
    await clickElementByAriaLabel(view, revokeLabel)
    await waitForText(view, 'Access for “Demo Client” has been revoked.')
    expect(
      await view.evaluate<boolean>(
        `document.querySelector(${JSON.stringify(`[aria-label="${revokeLabel}"]`)}) === null`,
      ),
    ).toBe(true)
  } finally {
    view.close()
  }
}, 60_000)

test('account TOTP enrollment and removal step-up work from the browser', async () => {
  const view = await openWebView({ width: 1280, height: 2200 })
  try {
    await navigateAndLogin(view, '/account/security', 'account-security')

    await clickButtonByText(view, accountSecurityDictionary.en.setUpTotp)
    await waitForText(view, accountSecurityDictionary.en.setupKey)
    const secret = String(
      await view.evaluate('document.querySelector("#totp-secret")?.value ?? ""'),
    )
    expect(secret).not.toBe('')
    await setInputValue(view, '#totp-code', totpCode(secret))
    await clickButtonByText(view, accountSecurityDictionary.en.completeEnrollment)
    await waitForText(view, accountSecurityDictionary.en.totpEnrolled)

    await setInputValue(view, '#remove-code', totpCode(secret))
    await clickButtonByText(view, accountSecurityDictionary.en.removeTotp)
    // ログインの直後のトークンは直近の認証を示すので、再認可を求められずに解除が通る。
    await waitForText(view, accountSecurityDictionary.en.totpRemoved)
  } finally {
    view.close()
  }
}, 60_000)

test('account session list can revoke a different browser session', async () => {
  const otherSession = await openWebView({ width: 1280, height: 1200 })
  try {
    await navigateAndLogin(otherSession, '/account', 'account-home')
  } finally {
    otherSession.close()
  }

  // Chrome backend は 1 プロセス内の WebView で Cookie を共有する。先の WebView を閉じて
  // プロセスを替えてから current session を作れば、サーバー上には独立した 2 session が残る。
  const currentSession = await openWebView({ width: 1280, height: 1800 })
  try {
    await navigateAndLogin(currentSession, '/account', 'account-home')
    await currentSession.navigate(`${uiOrigin}/account/activity`)
    await waitForPage(currentSession, 'account-activity')
    await waitForText(currentSession, accountActivityDictionary.en.endOther)
    const revokedSessionID = String(
      await currentSession.evaluate(`(() => {
      const target = [...document.querySelectorAll('button')]
        .find((button) => (button.textContent ?? '').trim() === ${JSON.stringify(accountActivityDictionary.en.end)})
      if (!target) return ''
      const sessionID = target.closest('[data-session-id]')?.getAttribute('data-session-id') ?? ''
      target.click()
      return sessionID
    })()`),
    )
    expect(revokedSessionID).not.toBe('')
    const deadline = Date.now() + 10_000
    while (Date.now() < deadline) {
      const revokedRowExists = Boolean(
        await currentSession.evaluate(`(() => [...document.querySelectorAll('[data-session-id]')]
          .some((row) => row.getAttribute('data-session-id') === ${JSON.stringify(revokedSessionID)}))()`),
      )
      if (!revokedRowExists) {
        // 行が消えるのは画面上の状態にすぎない。読み直してサーバーの一覧からも
        // 消えていることを確かめ、失効が実際に保存されたことまで観測する。
        await currentSession.navigate(`${uiOrigin}/account/activity`)
        await waitForPage(currentSession, 'account-activity')
        const reloadedRowExists = Boolean(
          await currentSession.evaluate(`(() => [...document.querySelectorAll('[data-session-id]')]
            .some((row) => row.getAttribute('data-session-id') === ${JSON.stringify(revokedSessionID)}))()`),
        )
        expect(reloadedRowExists).toBe(false)
        return
      }
      await Bun.sleep(POLL_INTERVAL_MS)
    }
    throw new Error('timeout waiting for the revoked session row to disappear')
  } finally {
    currentSession.close()
  }
}, 60_000)

// 監査一覧が UserAuthenticated の行に出す英語の表示名。
const USER_AUTHENTICATED_LABEL = 'User authentication succeeded'

test('admin audit log can be filtered and export can be triggered', async () => {
  const view = await openWebView({ width: 1280, height: 2000 })
  try {
    await navigateAndLogin(view, '/admin/audit_events', 'admin-audit-events')
    await view.evaluate(`(() => {
      window.__raAuditExportURL = ''
      const originalFetch = window.fetch.bind(window)
      window.fetch = (url, init) => {
        if (init?.method === 'POST' && String(url).includes('/audit-events/exports?')) {
          window.__raAuditExportURL = String(url)
        }
        return originalFetch(url, init)
      }
    })()`)

    // イベントカテゴリとユーザー ID (操作者) は同じ検索条件一覧の行として操作する。
    // 既定行 (field=quick.category) の値 select は 2 番目の <select>。
    await setSelectValueAt(view, '[data-slot="select-trigger"]', 1, 'authentication')
    await clickButtonByText(view, adminAuditEventsDictionary.en.addCondition)
    // 追加した行 (既定 field=event.type) の種類 select は 3 番目の <select>。
    await setSelectValueAt(view, '[data-slot="select-trigger"]', 2, 'quick.actor_id')
    await setInputValue(
      view,
      'input[placeholder="e.g., usr_… (the actor\'s user ID)"]',
      '00000000-0000-4000-8000-000000000001',
    )
    await clickButtonByText(view, adminAuditEventsDictionary.en.filterAction)

    // 検索実行後は URL が同期し、共有 URL / reload で同じ検索結果を復元できる。
    const searchURL = await waitForLocationHref(
      view,
      /category=authentication.*sub=00000000-0000-4000-8000-000000000001/,
    )
    // ログインは UserAuthenticated と SignInRiskDetected を同じ時刻で記録し、同時刻の順は
    // ID で決まる。先頭の行が選ばれて出る payload ではなく、一覧の行の表示名で確かめる。
    await waitForText(view, USER_AUTHENTICATED_LABEL)

    await clickButtonByText(view, adminAuditEventsDictionary.en.exportAction)
    await waitForText(view, adminAuditEventsDictionary.en.exportQueued)
    const exportURL = await view.evaluate('window.__raAuditExportURL ?? ""')
    expect(String(exportURL)).toContain('/api/admin/v1/audit-events/exports?')
    expect(String(exportURL)).toContain('category=authentication')
    expect(String(exportURL)).toContain('user_id=00000000-0000-4000-8000-000000000001')
    await clickButtonByText(view, adminAuditEventsDictionary.en.exportCancel)
    await waitForText(view, adminAuditEventsDictionary.en.exportCanceled)

    await view.navigate(searchURL)
    await waitForPage(view, 'admin-audit-events', 30_000)
    await waitForText(view, USER_AUTHENTICATED_LABEL)
  } finally {
    view.close()
  }
}, 60_000)

test('system audit export can be requested and canceled', async () => {
  const view = await openWebView({ width: 1280, height: 2000 })
  try {
    await navigateAndLoginAsSystemAdmin(view, '/system/audit-events', 'system-audit-events')
    await clickButtonByText(view, adminAuditEventsDictionary.en.exportAction)
    await waitForText(view, adminAuditEventsDictionary.en.exportQueued)
    expect(
      await view.evaluate('document.querySelector("[data-audit-export-id]")?.dataset.exportScope'),
    ).toBe('system')
    await clickButtonByText(view, adminAuditEventsDictionary.en.exportCancel)
    await waitForText(view, adminAuditEventsDictionary.en.exportCanceled)
  } finally {
    view.close()
  }
}, 60_000)

test('admin audit pagination preserves addressable history and supports both ends', async () => {
  const view = await openWebView({ width: 1280, height: 2000 })
  try {
    await navigateAndLogin(view, '/admin/audit_events?limit=1', 'admin-audit-events')
    const totalPages = await waitForPaginationPage(view, 1)
    expect(totalPages).toBeGreaterThan(1)

    await clickElementByAriaLabel(view, commonDictionary.en.nextPage)
    const secondURL = await waitForLocationHref(view, /limit=1.*cursor=/)
    await waitForPaginationPage(view, 2)

    await view.evaluate('history.back()')
    await waitForLocationHref(view, /\/admin\/audit_events\?limit=1$/)
    await waitForPaginationPage(view, 1)
    await view.evaluate('history.forward()')
    await waitForLocationHref(view, /limit=1.*cursor=/)
    await waitForPaginationPage(view, 2)

    await view.navigate(secondURL)
    await waitForPage(view, 'admin-audit-events', 30_000)
    await waitForPaginationPage(view, 2)

    await clickElementByAriaLabel(view, commonDictionary.en.firstPage)
    await waitForLocationHref(view, /\/admin\/audit_events\?limit=1$/)
    await waitForPaginationPage(view, 1)

    await clickElementByAriaLabel(view, commonDictionary.en.lastPage)
    await waitForLocationHref(view, /limit=1.*cursor=/)
    await waitForPaginationPage(view, totalPages)
    const lastDisabled = await view.evaluate(
      `document.querySelector('button[aria-label="Last"]').disabled`,
    )
    expect(lastDisabled).toBe(true)
  } finally {
    view.close()
  }
}, 90_000)

test('admin user attribute schema can add and delete a custom attribute', async () => {
  const view = await openWebView({ width: 1280, height: 2200 })
  try {
    await navigateAndLogin(view, '/admin/tenant/attributes', 'admin-tenant-attributes')

    const key = `e2e_attr_${Date.now()}`
    // adding an attribute now happens on a dedicated route reached via
    // a link, redirecting back to the list on success rather than showing a
    // same-page notice, so the new key showing up in the list is the success signal.
    await clickLinkByText(view, adminTenantAttributesDictionary.en.addAttribute)
    await waitForUrl(view, /\/admin\/tenant\/attributes\/new$/)
    await setInputValue(view, '#attr-label', 'E2E attribute')
    await setInputValue(view, '#attr-key', key)
    await setSelectValue(view, '#attr-type', 'string')
    await setSelectValue(view, '#attr-visibility', 'self_readable')
    await setCheckboxValue(view, '#attr-editable', true)
    await clickButtonByText(view, accountProfileDictionary.en.save)

    await waitForText(view, key)

    await clickElementByAriaLabel(view, `Delete ${key}`)
    expect(
      await view.evaluate(`document.querySelector('[role="dialog"]')?.textContent ?? ''`),
    ).toContain(key)
    await view.click('[role="dialog"] button:last-child')
    await waitForText(view, adminTenantAttributesDictionary.en.deletedNotice)
    await waitForText(view, adminTenantAttributesDictionary.en.noCustomAttributesNotice)
  } finally {
    view.close()
  }
}, 60_000)

// REQ-IDMANAGEMENT-017 / EX-IDMANAGEMENT-017-01, EX-IDMANAGEMENT-017-02, EX-IDMANAGEMENT-017-03.
// 実際のブラウザーが行うリンクの GET が確定を起こさないこと、確定が一度きりであることを、
// 配線されたルートと SMTP 受信先を通して確かめる。
test('account email change confirms through the local SMTP sink', async () => {
  const view = await openWebView({ width: 1280, height: 2000 })
  try {
    await navigateAndLogin(view, '/account/emails', 'account-emails')

    const nextEmail = `alice.e2e.${Date.now()}@example.com`
    await clickButtonByText(view, accountEmailsDictionary.en.change)
    await setInputValue(view, '#new-email', nextEmail)
    await clickButtonByText(view, accountEmailsDictionary.en.send)

    await waitForText(view, nextEmail)
    const verifyURL = await waitForEmailURL(nextEmail, '/account/email/verify')
    // リンクを二度開く。ブラウザーやメールスキャナーの先読みと同じ GET であり、
    // これで確定してしまうならトークンは一度も使われずに消える。
    await view.navigate(verifyURL)
    await waitForPage(view, 'email-verify')
    await view.navigate(verifyURL)
    await waitForPage(view, 'email-verify')
    await clickButtonByText(view, emailVerifyPageDictionary.en.confirmEmail)
    await waitForText(view, emailVerifyPageDictionary.en.confirmed)

    // 同じリンクをもう一度開いて確定すると拒否される。
    await view.navigate(verifyURL)
    await waitForPage(view, 'email-verify')
    await clickButtonByText(view, emailVerifyPageDictionary.en.confirmEmail)
    await waitForText(view, 'The confirmation link is invalid or expired.')
  } finally {
    view.close()
  }
}, 60_000)

// REQ-AUTHENTICATION-016 / EX-AUTHENTICATION-016-01, EX-AUTHENTICATION-016-03, EX-AUTHENTICATION-016-04。
// 実際のブラウザーが行うリンクの GET が消費を起こさないこと、確定が一度きりであることを、
// 配線されたルートと SMTP 受信先を通して確かめる。
test('password reset succeeds through the local SMTP sink without external mail', async () => {
  const view = await openWebView({ width: 1280, height: 1800 })
  try {
    const suffix = Date.now()
    const username = `reset-e2e-${suffix}`
    const email = `reset.e2e.${suffix}@example.com`
    const initialPassword = `initial-password-${suffix}`
    const nextPassword = `reset-password-${suffix}`

    await navigateAndLogin(view, '/admin/users', 'admin-users')
    await clickLinkByText(view, adminUsersDictionary.en.addUser)
    await waitForPage(view, 'admin-user-create')
    await setInputValue(view, 'input[name="preferred_username"]', username)
    await setInputValue(view, 'input[name="name"]', 'Reset E2E')
    await setInputValue(view, 'input[name="email"]', email)
    await setInputValue(view, 'input[name="password"]', initialPassword)
    await setCheckboxValue(view, 'input[name="email_verified"]', true)
    await clickEnabledButtonByText(view, adminUsersDictionary.en.add)
    await waitForPage(view, 'admin-user-detail')
    await waitForText(view, username)

    await view.navigate(`${uiOrigin}/forgot_password`)
    await waitForPage(view, 'forgot-password')
    await setInputValue(view, 'input[name="email"]', email)
    await clickButtonByText(view, passwordRecoveryDictionary.en.sendResetLink)
    await waitForText(view, passwordRecoveryDictionary.en.resetSent)

    const resetURL = await waitForEmailURL(email, '/reset_password')
    // リンクを二度開く。先読みで消費されるなら、この後の更新は通らない。
    await view.navigate(resetURL)
    await waitForPage(view, 'reset-password')
    await view.navigate(resetURL)
    await waitForPage(view, 'reset-password')
    await setInputValue(view, 'input[name="new_password"]', nextPassword)
    await clickButtonByText(view, passwordRecoveryDictionary.en.updatePassword)
    await waitForText(view, passwordRecoveryDictionary.en.passwordUpdated)

    // 同じリンクをもう一度開いて送信すると拒否される。
    await view.navigate(resetURL)
    await waitForPage(view, 'reset-password')
    await setInputValue(view, 'input[name="new_password"]', `${nextPassword}-again`)
    await clickButtonByText(view, passwordRecoveryDictionary.en.updatePassword)
    await waitForText(view, 'The reset link is invalid or expired.')
  } finally {
    view.close()
  }
}, 60_000)

test('admin application lifecycle and agent credential binding work from the browser', async () => {
  const view = await openWebView({ width: 1280, height: 2400 })
  try {
    const suffix = Date.now()
    const appName = `E2E OIDC App ${suffix}`
    const agentName = `e2e-agent-${suffix}`

    await navigateAndLogin(view, '/admin/applications', 'admin-applications')
    await clickLinkByText(view, adminApplicationsDictionary.en.addApplication)
    await waitForUrl(view, /\/admin\/applications\/new$/)
    await setInputValue(view, '#app-name', appName)
    await setInputValue(view, '#app-redirects', `https://client.example.test/callback/${suffix}`)
    await setInputValue(view, '#app-oidc-scope', 'openid profile email')
    // Agents can only be bound to clients that prove key possession (REQ-IDMANAGEMENT-074),
    // so the client authenticates with tls_client_auth. It has no secret to reveal, and
    // creation redirects straight to the detail page.
    await selectDropdownOption(view, 'client_secret_basic', 'tls_client_auth')
    await setInputValue(view, '#app-tls-dn', `CN=e2e-agent-${suffix}`)
    await clickEnabledButtonByText(view, adminUsersDictionary.en.add)
    // Excludes /new: that path also matches [^/]+$, so without the negative lookahead
    // this would resolve immediately against the still-current create-page URL instead
    // of waiting for the post-creation redirect to the real detail page.
    await waitForUrl(view, /\/admin\/applications\/(?!new$)[^/]+$/)
    const appDetailURL = view.url
    await waitForText(view, appName)

    const clientID = String(
      await view.evaluate(`(() => {
        const label = [...document.querySelectorAll('label')]
          .find((node) => node.textContent?.trim() === ${JSON.stringify(adminApplicationsDictionary.en.clientIdFieldLabel)})
        return label?.parentElement?.querySelector('code')?.textContent?.trim() ?? ''
      })()`),
    )
    expect(clientID).not.toBe('')
    await clickLinkByText(view, adminApplicationsDictionary.en.edit)
    await waitForUrl(view, /\/admin\/applications\/[^/]+\/edit$/)
    await waitForText(view, demo.username)
    await chooseSearchOption(
      view,
      adminApplicationsDictionary.en.selectUserFieldLabel,
      demo.username,
      demo.username,
    )
    await clickButtonByText(view, adminApplicationsDictionary.en.assign)
    await waitForText(view, demo.username)

    await view.navigate(`${uiOrigin}/admin/agents`)
    await waitForPage(view, 'admin-agents')
    // 資格情報の操作は専用の管理画面で即時に確定する。
    await clickLinkByText(view, adminAgentsDictionary.en.addAgent)
    await waitForUrl(view, /\/admin\/agents\/new$/)
    await setInputValue(view, '#agent-name', agentName)
    // 認証用クライアントはこのテストでは作らない。
    await clickSelector(view, 'input[name="auth-method"][value="later"]')
    await setInputValue(view, '#agent-description', 'E2E credential binding')
    await view.click('form button[type="submit"]')
    await waitForPage(view, 'admin-agent-detail')

    await clickLinkByText(view, adminAgentsDictionary.en.manageCredentials)
    await waitForPage(view, 'admin-agent-credentials')
    await view.evaluate(
      `[...document.querySelectorAll('label')].find(node => node.textContent.includes(${JSON.stringify(credentialFlowDictionary.en.existing)}))?.querySelector('input')?.click()`,
    )
    await setInputValue(view, '#agent-credential-client', clientID)
    await clickButtonByText(view, adminAgentsDictionary.en.bind)
    await waitForText(view, clientID)

    // 束縛の直後は一覧に ID が出ても、再読み込みが終わるまで解除ボタンは無効のままである。
    await clickEnabledButtonByText(view, adminAgentsDictionary.en.unbind)
    await clickSelector(view, '[role="dialog"] button:last-child')
    await waitForText(view, adminAgentsDictionary.en.noCredentialsNotice)

    await view.navigate(appDetailURL)
    await waitForText(view, appName)
    await clickButtonByText(view, adminAgentsDictionary.en.deleteAgent)
    await clickButtonByText(view, adminApplicationsDictionary.en.confirmDelete)
    await waitForPage(view, 'admin-applications')
  } finally {
    view.close()
  }
}, 90_000)

test('admin user list opens a user detail page', async () => {
  const view = await openWebView({ width: 1280, height: 1800 })
  try {
    await navigateAndLogin(view, '/admin/users', 'admin-users')
    // 一覧で先頭ユーザーが選択され、右ペインの「詳細」から専用詳細画面へ遷移する。
    await view.click('aside a[href*="/admin/users/"]:not([href$="/edit"])')
    await waitForPage(view, 'admin-user-detail')
    await waitForUrl(view, /\/admin\/users\/[^/]+$/)
    await waitForText(view, adminUsersDictionary.en.userId)
  } finally {
    view.close()
  }
}, 60_000)

// 第2層: 管理者による認証器リセット。alice (admin) は自身を対象に
// self-service で TOTP を登録し、admin console からその TOTP をリセットする。
// mfa_enrolled が false へ戻り、再登録を要求する通知が出て、ユーザー操作メニューが
// (削除済みのため) 「MFA 登録を承認」側の選択肢へ切り替わることを確認する。
// (Enrollment-required flow への実際の接続 = 次回ログインでの強制は、
// backend/shared/http/server_http の Go E2E テストで固定済み。)
test('admin can reset a user authenticator from the browser', async () => {
  const view = await openWebView({ width: 1280, height: 2200 })
  try {
    await navigateAndLogin(view, '/account/security', 'account-security')
    await clickButtonByText(view, accountSecurityDictionary.en.setUpTotp)
    await waitForText(view, accountSecurityDictionary.en.setupKey)
    const secret = String(
      await view.evaluate('document.querySelector("#totp-secret")?.value ?? ""'),
    )
    expect(secret).not.toBe('')
    await setInputValue(view, '#totp-code', totpCode(secret))
    await clickButtonByText(view, accountSecurityDictionary.en.completeEnrollment)
    await waitForText(view, accountSecurityDictionary.en.totpEnrolled)

    // alice の seed 済み UUID (seed/manifests/test.yaml) に直接遷移し、一覧の並びに
    // 依存せず対象を確定する。
    await view.navigate(`${uiOrigin}/admin/users/00000000-0000-4000-8000-000000000001`)
    await waitForPage(view, 'admin-user-detail')
    await waitForText(view, adminUsersDictionary.en.userId)

    await clickElementByAriaLabel(view, adminUsersDictionary.en.userActionsAriaLabel)
    await clickMenuItemByText(view, adminUsersDictionary.en.resetAuthenticators)
    await waitForText(view, adminUsersDictionary.en.resetAuthenticatorsBadge)
    // setCheckboxValue はこの base-ui 制御コンポーネントの onChange を確実に発火
    // しないため、実クリックで切り替える。
    await view.click('#reset-target-totp')
    await clickButtonByText(view, adminUsersDictionary.en.resetConfirm)
    await waitForText(view, adminUsersDictionary.en.authenticatorResetNotice)

    await clickElementByAriaLabel(view, adminUsersDictionary.en.userActionsAriaLabel)
    await waitForText(view, adminUsersDictionary.en.issueMfaEnrollmentBypass)
  } finally {
    view.close()
  }
}, 60_000)
