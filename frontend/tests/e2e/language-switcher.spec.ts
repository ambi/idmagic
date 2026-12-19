import { loginPageDictionary } from '../../src/features/auth-flow/LoginPage.i18n'
import { commonDictionary } from '../../src/lib/i18n/common.i18n'
import { LOCALE_NATIVE_NAMES } from '../../src/lib/i18n/locale'
import { expect, test } from 'bun:test'
import { openWebView, uiOrigin, waitForAnyText, waitForPage } from './fixtures'

// 言語の切り替えを、狭い画面の実ブラウザーでキーボードだけで操作する
// (docs/design/application/user-interface.md の言語の切り替え)。
// Happy DOM の単体テストは Base UI のメニューの実キーの走査と活性化を再現できないので、ここで持つ。
//
// キーの送り方は authentication-accessibility.spec.ts と同じ条件に従う。生の文字 (`"\t"` と `" "`)
// は raw keyDown/keyUp へ落ちるため、実際の走査と活性化になる。
const TAB = '\t'
const ACTIVATE = ' '

const LABELS = JSON.stringify([
  commonDictionary.ja.languageSwitcherLabel,
  commonDictionary.en.languageSwitcherLabel,
])
const IS_TRIGGER = `((el) => el.matches('button[aria-haspopup="menu"]') &&
  ${LABELS}.some((label) => (el.getAttribute('aria-label') ?? '').startsWith(label)))`

async function focused(view: Bun.WebView, match: string): Promise<boolean> {
  return (
    (await view.evaluate(
      `(() => { const el = document.activeElement; return el ? Boolean((${match})(el)) : false })()`,
    )) === true
  )
}

async function waitUntil(view: Bun.WebView, script: string, what: string): Promise<void> {
  const deadline = Date.now() + 10_000
  while (Date.now() < deadline) {
    if ((await view.evaluate(script)) === true) return
    await Bun.sleep(40)
  }
  throw new Error(`${what} が 10 秒以内に成り立たなかった`)
}

//spec:covers EX-SYSTEM-003-01: 表示言語を明示選択すると文言がその辞書へ替わり、選択がブラウザーへ保存されること。
test('a narrow screen reaches the language switcher and chooses a language with the keyboard', async () => {
  const view = await openWebView({ width: 390, height: 844 })
  try {
    await view.navigate(`${uiOrigin}/account`)
    await waitForPage(view, 'login')
    await waitForAnyText(view, [loginPageDictionary.en.submit])

    // 狭い画面でも切り替えは表示され、言語名を省いてもボタンの名前で現在の言語を伝える。
    const trigger = (await view.evaluate(`(() => {
      const el = [...document.querySelectorAll('button')].find(${IS_TRIGGER})
      if (!el) return null
      const rect = el.getBoundingClientRect()
      return { name: el.getAttribute('aria-label'), visible: rect.width > 0 && rect.height > 0 && rect.right <= innerWidth }
    })()`)) as { name: string; visible: boolean } | null
    expect(trigger).toEqual({
      name: `${commonDictionary.en.languageSwitcherLabel}: ${LOCALE_NATIVE_NAMES.en}`,
      visible: true,
    })

    let pressed = 0
    while (!(await focused(view, IS_TRIGGER))) {
      if (pressed++ > 24) throw new Error('キーボードの走査で言語の切り替えに届かなかった')
      await view.press(TAB)
      await Bun.sleep(40)
    }

    await view.press(ACTIVATE)
    await waitUntil(
      view,
      `(() => document.activeElement?.getAttribute('role') === 'menuitemradio')()`,
      'メニューの項目へのフォーカスの移動',
    )
    expect(
      await view.evaluate(`[...document.querySelectorAll('[role="menuitemradio"]')].map((el) =>
        [el.getAttribute('lang'), el.textContent.trim(), el.getAttribute('aria-checked')])`),
    ).toEqual([
      ['ja', LOCALE_NATIVE_NAMES.ja, 'false'],
      ['en', LOCALE_NATIVE_NAMES.en, 'true'],
    ])
    // 最初の項目は日本語である。活性化すると選択して閉じ、フォーカスはトリガーへ戻る。
    expect(await view.evaluate(`document.activeElement.getAttribute('lang')`)).toBe('ja')
    await view.press(ACTIVATE)

    await waitForAnyText(view, [loginPageDictionary.ja.submit])
    await waitUntil(
      view,
      `(() => !document.querySelector('[role="menu"]'))()`,
      'メニューを閉じること',
    )
    await waitUntil(
      view,
      `(() => { const el = document.activeElement; return el ? Boolean((${IS_TRIGGER})(el)) : false })()`,
      'トリガーへのフォーカスの復帰',
    )
    expect(await view.evaluate(`document.documentElement.lang`)).toBe('ja')
    expect(await view.evaluate(`localStorage.getItem('idmagic.displayLocale')`)).toBe('ja')
  } finally {
    view.close()
  }
}, 60_000)
