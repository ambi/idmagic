import { fieldErrorDictionary } from '../../src/components/FieldError.i18n'
import { expect, test } from 'bun:test'
import { withSignedInView, waitForText } from './fixtures'

// セルが行の高さまで伸びると、隣の欄のエラーで欄の中の余白が増えて入力欄が動く。配置は DOM の代替実装では測れない。
test('a field error does not move the neighboring field', async () => {
  await withSignedInView(
    {
      width: 1440,
      height: 1800,
      path: '/realms/default/admin/agents/new',
      page: 'admin-agent-create',
    },
    async (view) => {
      const top = () =>
        view.evaluate(`document.querySelector('#agent-description').getBoundingClientRect().top`)
      const before = await top()
      await view.evaluate(
        `document.querySelector('#agent-name').dispatchEvent(new FocusEvent('focusout', { bubbles: true }))`,
      )
      await waitForText(view, fieldErrorDictionary.en.required)
      expect(await top()).toBe(before)
    },
  )
}, 60_000)
