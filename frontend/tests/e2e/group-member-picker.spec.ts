import { expect, test } from 'bun:test'
import { adminGroupsDictionary } from '../../src/features/admin-groups/AdminGroupsPage.i18n'
import {
  clickEnabledButtonByText,
  withSignedInView,
  setInputValue,
  uiOrigin,
  waitForPage,
} from './fixtures'

// 選択欄は外枠と入力欄の二つの要素で描く。輪郭が二重にならないことは、算出後のスタイルでしか分からない。
test('the member picker draws a single focus outline', async () => {
  await withSignedInView(
    {
      width: 1440,
      height: 1800,
      path: '/realms/default/admin/groups/new',
      page: 'admin-group-create',
    },
    async (view) => {
      await setInputValue(view, '#group-name', `focus-outline-${Date.now()}`)
      await clickEnabledButtonByText(view, adminGroupsDictionary.en.add)
      await waitForPage(view, 'admin-group-detail')
      const groupPath = String(await view.evaluate('window.location.pathname'))
      await view.navigate(`${uiOrigin}${groupPath}/edit`)
      await waitForPage(view, 'admin-group-edit')
      const picker = 'input[aria-label="User to add"]'
      await view.click(picker)
      expect(
        await view.evaluate(`(() => {
      const input = document.querySelector(${JSON.stringify(picker)})
      const field = getComputedStyle(input)
      const outer = getComputedStyle(input.parentElement)
      return {
        focused: document.activeElement === input && input.matches(':focus-visible'),
        fieldOutline: field.outlineStyle,
        fieldShadow: field.boxShadow,
        outerOutline: outer.outlineWidth,
      }
    })()`),
      ).toEqual({ focused: true, fieldOutline: 'none', fieldShadow: 'none', outerOutline: '2px' })
    },
  )
}, 60_000)
