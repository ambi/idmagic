import type { TenantBrandingResponse } from '../../src/types'
import { adminSettingsDictionary } from '../../src/features/admin-settings/AdminSettingsPage.i18n'
import { brandingTabDictionary } from '../../src/features/admin-settings/BrandingTab.i18n'
import { shellDictionary } from '../../src/lib/i18n/shell.i18n'
import { expect, test } from 'bun:test'
import {
  authorizePath,
  clickButtonByText,
  clickElementByAriaLabel,
  navigateAndLogin,
  navigateAndLoginAsSystemAdmin,
  loginFromCurrentPage,
  openWebView,
  POLL_INTERVAL_MS,
  withSignedInView,
  setInputValue,
  uiOrigin,
  waitForPage,
  waitForText,
} from './fixtures'

//spec:covers REQ-TENANCY-052: 管理画面から認証画面の側面を変更し、テナントの文言と非表示の両方でログイン画面と同意画面を開く。
test('Tenant branding controls the sign-in aside', async () => {
  const admin = await openWebView({ width: 1280, height: 960 })
  let original: TenantBrandingResponse['sign_in_aside']
  let changed = false
  try {
    await navigateAndLogin(admin, '/admin/settings', 'admin-settings')
    await clickButtonByText(admin, adminSettingsDictionary.en.tabBrandingLabel)
    original = await admin.evaluate(
      `import('/src/api.ts').then(async (api) => (await api.getBranding()).sign_in_aside)`,
    )

    async function selectAside(label: string) {
      await clickElementByAriaLabel(admin, brandingTabDictionary.en.signInAsideLabel)
      await waitForText(admin, label)
      await admin.evaluate(
        `[...document.querySelectorAll('[role="option"]')].find((item) => item.textContent.trim() === ${JSON.stringify(label)}).click()`,
      )
    }
    await selectAside(brandingTabDictionary.en.signInAsideCustom)
    await setInputValue(admin, '#branding-sign-in-aside-title', 'Staff sign-in')
    await admin.click('#branding-sign-in-aside-text')
    await admin.type('Use the account provided by your organization.')
    await clickButtonByText(admin, brandingTabDictionary.en.save)
    changed = true
    await waitForText(admin, brandingTabDictionary.en.brandingUpdatedNotice)

    const brandedLogin = await openWebView({ width: 1280, height: 960 })
    try {
      await brandedLogin.navigate(
        `${uiOrigin}${authorizePath('custom-sign-in-aside')}&prompt=login%20consent`,
      )
      await waitForPage(brandedLogin, 'login')
      await waitForText(brandedLogin, 'Staff sign-in')
      await waitForText(brandedLogin, 'Use the account provided by your organization.')
      await loginFromCurrentPage(brandedLogin)
      await waitForPage(brandedLogin, 'consent')
      await waitForText(brandedLogin, 'Staff sign-in')
      await waitForText(brandedLogin, 'Use the account provided by your organization.')
    } finally {
      brandedLogin.close()
    }

    await selectAside(brandingTabDictionary.en.signInAsideHidden)
    await clickButtonByText(admin, brandingTabDictionary.en.save)
    await waitForText(admin, brandingTabDictionary.en.brandingUpdatedNotice)
    const compactLogin = await openWebView({ width: 1280, height: 960 })
    try {
      // 同意画面まで進めるので、共有スタックで先に保存された同意に依存させない。
      await compactLogin.navigate(
        `${uiOrigin}${authorizePath('hidden-sign-in-aside')}&prompt=login%20consent`,
      )
      await waitForPage(compactLogin, 'login')
      expect(
        await compactLogin.evaluate(`new Promise((resolve) => {
          const deadline = performance.now() + 3000
          function observe() {
            const { left, width } = document.querySelector('main').getBoundingClientRect()
            const offset = Math.abs(left + width / 2 - innerWidth / 2)
            if (offset < 2 || performance.now() >= deadline) resolve(offset)
            else requestAnimationFrame(observe)
          }
          observe()
        })`),
      ).toBeLessThan(2)
      await loginFromCurrentPage(compactLogin)
      await waitForPage(compactLogin, 'consent')
      // ブランド設定は画面の表示後に届くので、枠が消えるまで待つ。
      expect(
        await compactLogin.evaluate(`new Promise((resolve) => {
          const deadline = performance.now() + 3000
          function observe() {
            const present = document.querySelector('.auth-aside') !== null
            if (!present || performance.now() >= deadline) resolve(present)
            else requestAnimationFrame(observe)
          }
          observe()
        })`),
      ).toBe(false)
    } finally {
      compactLogin.close()
    }
  } finally {
    try {
      if (changed) {
        await admin.evaluate(`(async () => {
          const api = await import('/src/api.ts')
          const account = await api.request('/api/auth/account')
          await api.updateBranding(account.csrf_token, { sign_in_aside: ${JSON.stringify(original ?? { mode: 'default' })} })
        })()`)
      }
    } finally {
      admin.close()
    }
  }
}, 120_000)

//spec:covers REQ-FRONTEND-005, REQ-FRONTEND-012, REQ-TENANCY-004: 狭い画面での操作中のテナントの表示と、管理 API の保存からブラウザーの配色、ロゴ、ポータル、focus とシステム画面の隔離までを観測する。
test('saved branding themes admin pages and leaves the system console unchanged', async () => {
  let view = await openWebView({ width: 1280, height: 960 })
  let restore: { branding: TenantBrandingResponse; token: string; csrf: string } | undefined
  try {
    await navigateAndLogin(view, '/admin', 'admin-dashboard')
    restore = await view.evaluate(`(async () => {
      const api = await import('/src/api.ts')
      const account = await api.request('/api/auth/account')
      const branding = await api.getBranding()
      const token = JSON.parse(sessionStorage.getItem('ra_oidc_token_admin')).accessToken
      await api.updateBranding(account.csrf_token, {
        product_name: 'Acme Admin', primary_color: '#ffff00', accent_color: '#663399'
      })
      return { branding, token, csrf: account.csrf_token }
    })()`)
    for (const [path, marker] of [
      ['/admin', 'admin-dashboard'],
      ['/admin/users', 'admin-users'],
      ['/admin/settings', 'admin-settings'],
    ]) {
      await view.navigate(`${uiOrigin}${path}`)
      await waitForPage(view, marker!)
      await waitForText(view, 'Acme Admin')
      await view.evaluate(
        'Promise.all(document.getAnimations().map(animation => animation.finished))',
      )
      const colors = await view.evaluate<{
        title: string
        header: string
        selected: string
        overflow: boolean
      }>(`(() => {
        const selected = document.querySelector('aside a[aria-current="page"]')
        return {
          title: getComputedStyle(document.querySelector('h1')).color,
          header: getComputedStyle(document.querySelector('header')).backgroundColor,
          selected: selected ? getComputedStyle(selected).color : '',
          overflow: document.documentElement.scrollWidth > innerWidth
        }
      })()`)
      expect(colors.title).toBe('rgb(2, 6, 23)')
      expect(colors.header).toBe('rgb(243, 239, 247)')
      expect(colors.selected).toBe('rgb(102, 51, 153)')
      expect(colors.overflow).toBe(false)
      await Bun.write(`../../.verification/admin-branding-${marker}.png`, await view.screenshot())
    }

    await clickButtonByText(view, adminSettingsDictionary.en.tabBrandingLabel)
    await setInputValue(view, '#branding-product-name', 'Acme Updated')
    await clickButtonByText(view, brandingTabDictionary.en.save)
    await waitForText(view, 'Acme Updated')
    expect(
      await view.evaluate(
        `document.querySelector('.app-header').textContent.includes('Acme Updated')`,
      ),
    ).toBe(true)

    await view.navigate(`${uiOrigin}/admin/users`)
    await waitForPage(view, 'admin-users')
    await waitForText(view, 'Acme Updated')
    await view.evaluate(
      'Promise.all(document.getAnimations().map(animation => animation.finished))',
    )
    expect(
      await view.evaluate(`(() => {
      const action = document.querySelector('[data-slot="button"][data-variant="default"]')
      const color = getComputedStyle(action)
      return { background: color.backgroundColor, foreground: color.color }
    })()`),
    ).toEqual({ background: 'rgb(255, 255, 0)', foreground: 'rgb(0, 0, 0)' })
    await clickElementByAriaLabel(view, shellDictionary.en.accountMenu)
    expect(
      await view.evaluate(
        `getComputedStyle(document.querySelector('[role="menu"]')).getPropertyValue('--primary').trim()`,
      ),
    ).toBe('#ffff00')
    await view.press('Escape')
    await view.evaluate(`document.activeElement.blur()`)
    await view.press('Tab')
    await view.evaluate(
      'Promise.all(document.getAnimations().map(animation => animation.finished))',
    )
    const focus = await view.evaluate<{
      visible: boolean
      outline: string
      width: string
      element: string
    }>(`(() => {
      const element = document.activeElement
      const style = getComputedStyle(element)
      return { visible: element.matches(':focus-visible'), outline: style.outlineColor, width: style.outlineWidth, element: element.outerHTML.slice(0, 500) }
    })()`)
    expect(focus.visible).toBe(true)
    expect(focus).toMatchObject({ outline: 'rgb(102, 51, 153)' })
    expect(focus.width).toBe('2px')

    await view.resize(390, 844)
    // 狭い画面でも、操作中のテナントをほかの部品と重ねずに見せる。
    const tenant = `document.querySelector('header section[aria-label="${shellDictionary.en.currentTenant}"]')`
    expect(
      await view.evaluate(`(() => {
        const box = ${tenant}.getBoundingClientRect()
        const hit = document.elementFromPoint(box.left + 8, box.top + box.height / 2)
        return box.width > 0 && box.right <= innerWidth && ${tenant}.contains(hit)
      })()`),
    ).toBe(true)
    // 高さ 64px の一段目と、テナントを示す二段目だけに収まる。
    expect(
      await view.evaluate(`document.querySelector('header').getBoundingClientRect().height`),
    ).toBeLessThan(110)
    await Bun.write('../../.verification/admin-branding-mobile-header.png', await view.screenshot())
    await clickElementByAriaLabel(view, shellDictionary.en.adminNavigation)
    expect(
      await view.evaluate(
        `getComputedStyle(document.querySelector('[role="menu"]')).getPropertyValue('--primary').trim()`,
      ),
    ).toBe('#ffff00')
    expect(await view.evaluate('document.documentElement.scrollWidth > innerWidth')).toBe(false)
    await Bun.write('../../.verification/admin-branding-mobile.png', await view.screenshot())

    // 別のログインセッションでも保存済みのテーマを持ち込まない。
    view.close()
    view = await openWebView({ width: 1280, height: 960 })
    await navigateAndLoginAsSystemAdmin(view, '/system/tenants', 'system-tenants')
    expect(await view.evaluate(`document.querySelector('[data-admin-theme]') === null`)).toBe(true)
    expect(
      await view.evaluate(`document.querySelector('header').textContent.includes('Acme Updated')`),
    ).toBe(false)
    expect(
      await view.evaluate(
        `getComputedStyle(document.querySelector('header')).getPropertyValue('--primary').trim()`,
      ),
    ).toBe('#020617')
  } finally {
    try {
      if (restore) {
        const response = await fetch(`${uiOrigin}/realms/default/api/admin/v1/tenant/branding`, {
          method: 'PATCH',
          headers: {
            'Content-Type': 'application/json',
            Authorization: `Bearer ${restore.token}`,
            'X-CSRF-Token': restore.csrf,
          },
          body: JSON.stringify({
            product_name: restore.branding.product_name ?? '',
            primary_color: restore.branding.primary_color ?? '',
            accent_color: restore.branding.accent_color ?? '',
          }),
        })
        expect(response.status).toBe(200)
      }
    } finally {
      view.close()
    }
  }
}, 120_000)

// 1x1 の PNG。サーバーは形式を検証するので、署名だけでなく画像として完結したものを送る。
const logoPNGBase64 =
  'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNkYAAAAAYAAjCB0C8AAAAASUVORK5CYII='

//spec:covers REQ-TENANCY-004, EX-TENANCY-004-03: 管理画面からアップロードしたロゴの realm 配下の logo_url が、開発用ゲートウェイ越しに同じ PNG を返す。
test('admin logo upload is served back through the gateway under the realm', async () => {
  await withSignedInView(
    { width: 1280, height: 1800, path: '/admin/settings', page: 'admin-settings' },
    async (view) => {
      const logoPreview = `document.querySelector('img[src*="/tenant-branding-assets/logo/"]')?.getAttribute('src') ?? ''`
      try {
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
      }
    },
  )
}, 60_000)
