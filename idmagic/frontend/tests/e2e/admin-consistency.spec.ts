import { adminUsersDictionary } from '../../src/features/admin-users/AdminUsersPage.i18n'
import { shellDictionary } from '../../src/components/shell.i18n'
import { expect, test } from 'bun:test'
import { withSignedInView, waitForPage, waitForText } from './fixtures'

test('navigation fits a short desktop and opens another area with keyboard or pointer', async () => {
  await withSignedInView(
    { width: 1280, height: 768, path: '/admin/api-tokens', page: 'admin-api-tokens' },
    async (view) => {
      expect(
        await view.evaluate(`(() => {
      const sidebar = document.querySelector('aside')
      return sidebar.scrollHeight <= sidebar.clientHeight
    })()`),
      ).toBe(true)
      const trigger = 'aside section[aria-label="Directory"] button'
      await view.evaluate(`(() => {
      const trigger = document.querySelector(${JSON.stringify(trigger)})
      trigger.focus()
      trigger.dispatchEvent(new KeyboardEvent('keydown', { key: 'ArrowDown', bubbles: true }))
    })()`)
      await waitForText(view, shellDictionary.en.userAttributes)
      expect(
        await view.evaluate(
          `document.querySelector('[role="menuitem"][href$="/admin/users"]') !== null`,
        ),
      ).toBe(true)
      await view.evaluate(
        `document.activeElement.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))`,
      )
      expect(
        await view.evaluate(
          `(async () => {
          const trigger = document.querySelector(${JSON.stringify(trigger)})
          for (let frame = 0; frame < 60; frame++) {
            if (document.activeElement === trigger) return true
            await new Promise(requestAnimationFrame)
          }
          return false
        })()`,
        ),
      ).toBe(true)
      // 閉じる動きを持たない popup は、閉じた後に DOM へ残らない。
      expect(
        await view.evaluate(
          `(async () => {
          for (let frame = 0; frame < 60; frame++) {
            if (document.querySelector('[role="menu"]') === null) return true
            await new Promise(requestAnimationFrame)
          }
          return false
        })()`,
        ),
      ).toBe(true)
      await view.evaluate('window.__navigationMarker = "kept"')
      await view.evaluate(`(() => {
      const trigger = document.querySelector(${JSON.stringify(trigger)})
      trigger.dispatchEvent(new PointerEvent('pointerover', { pointerType: 'mouse', bubbles: true }))
      trigger.dispatchEvent(new MouseEvent('mouseenter'))
      trigger.dispatchEvent(new MouseEvent('mousemove', { bubbles: true }))
    })()`)
      await waitForText(view, shellDictionary.en.userAttributes)
      await view.click('[role="menuitem"][href$="/admin/users"]')
      await waitForPage(view, 'admin-users')
      expect(await view.evaluate('window.__navigationMarker')).toBe('kept')
      expect(
        await view.evaluate(
          `document.querySelector('aside a[aria-current="page"]')?.textContent.trim()`,
        ),
      ).toBe(adminUsersDictionary.en.pageTitle)
    },
  )
}, 60_000)

test('creation forms use one column on a narrow screen', async () => {
  await withSignedInView(
    {
      width: 390,
      height: 844,
      path: '/admin/mcp-resource-servers/new',
      page: 'admin-mcp-resource-server-create',
    },
    async (view) => {
      const layout = await view.evaluate<{ stacked: boolean; overflow: boolean }>(`(() => {
      const name = document.querySelector('#name').getBoundingClientRect()
      const client = document.querySelector('#resource').getBoundingClientRect()
      return { stacked: client.top > name.top + 30, overflow: document.documentElement.scrollWidth > window.innerWidth }
    })()`)
      expect(layout.stacked).toBe(true)
      expect(layout.overflow).toBe(false)
    },
  )
}, 60_000)
