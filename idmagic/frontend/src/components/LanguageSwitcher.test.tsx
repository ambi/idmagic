import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { afterEach, describe, expect, it } from 'bun:test'
import { LocaleProvider, SUPPORTED_LOCALES } from '../lib/i18n'
import { commonDictionary } from '../lib/i18n/common.i18n'
import { restoreGlobals, stubGlobal } from '../test/globals'
import { LanguageSwitcher } from './LanguageSwitcher'

// 主要ユースケース追跡: REQ-SYSTEM-008。

// 切り替えのボタンは一つだけなので役割で引き、名前は toHaveAccessibleName で確かめる。
// waitFor の中では DOM 要素を比べる失敗の表示が遅く時間切れになるので、真偽値で比べる。
function trigger() {
  return screen.getByRole('button')
}

async function choose(name: string) {
  fireEvent.click(trigger())
  const menu = await screen.findByRole('menu')
  fireEvent.click(within(menu).getByRole('menuitemradio', { name }))
}

describe('LanguageSwitcher', () => {
  afterEach(() => {
    window.localStorage.clear()
    restoreGlobals()
    document.documentElement.lang = ''
  })

  // 言語が増えてもヘッダーのボタンは一つのままで、候補はメニューの中にだけ並ぶ。
  // 閉じた状態で各言語のボタンを並べる実装と、選択中の印を持たない実装を検出する。
  it('keeps every language behind one trigger that names the current language', async () => {
    render(
      <LocaleProvider initialLocale="ja">
        <LanguageSwitcher />
      </LocaleProvider>,
    )

    expect(screen.getAllByRole('button')).toHaveLength(1)
    expect(trigger()).toHaveAccessibleName(`${commonDictionary.ja.languageSwitcherLabel}: 日本語`)
    expect(trigger()).toHaveAttribute('aria-haspopup', 'menu')

    fireEvent.click(trigger())
    const menu = await screen.findByRole('menu')
    const options = within(menu).getAllByRole('menuitemradio')
    expect(options.map((option) => option.textContent)).toEqual(['日本語', 'English'])
    expect(options.map((option) => option.getAttribute('lang'))).toEqual([...SUPPORTED_LOCALES])
    expect(within(menu).getByRole('menuitemradio', { name: '日本語' })).toHaveAttribute(
      'aria-checked',
      'true',
    )
    expect(within(menu).getByRole('menuitemradio', { name: 'English' })).toHaveAttribute(
      'aria-checked',
      'false',
    )
  })

  it('uses English by default and persists an explicit Japanese choice', async () => {
    render(
      <LocaleProvider>
        <LanguageSwitcher />
      </LocaleProvider>,
    )

    expect(trigger()).toHaveAccessibleName(`${commonDictionary.en.languageSwitcherLabel}: English`)

    await choose('日本語')

    await waitFor(() => expect(screen.queryByRole('menu') === null).toBe(true))
    expect(trigger()).toHaveAccessibleName(`${commonDictionary.ja.languageSwitcherLabel}: 日本語`)
    expect(document.documentElement.lang).toBe('ja')
    expect(window.localStorage.getItem('idmagic.displayLocale')).toBe('ja')
  })

  // 選ぶか Escape で閉じたら、フォーカスがトリガーへ戻ることを見る。フォーカスがメニューごと
  // 消えると、キーボードの利用者はヘッダーの位置を失う。実キーでの走査と活性化は、
  // E2E の language-switcher.spec.ts が実ブラウザーで観測する。
  it('returns focus to the trigger after choosing or dismissing with Escape', async () => {
    render(
      <LocaleProvider initialLocale="ja">
        <LanguageSwitcher />
      </LocaleProvider>,
    )

    await choose('English')
    await waitFor(() => expect(screen.queryByRole('menu') === null).toBe(true))
    await waitFor(() => expect(document.activeElement === trigger()).toBe(true))

    fireEvent.click(trigger())
    await screen.findByRole('menu')
    fireEvent.keyDown(document.activeElement ?? document.body, { key: 'Escape' })
    await waitFor(() => expect(screen.queryByRole('menu') === null).toBe(true))
    await waitFor(() => expect(document.activeElement === trigger()).toBe(true))
    expect(document.documentElement.lang).toBe('en')
  })

  // 明示選択の効き方を 3 点で見る。文言が選んだ辞書へ替わること、選択がブラウザーへ
  // 保存されること、そして次の表示でその保存が優先されることである。保存だけを見る検査は、
  // 保存はするが読み直さない実装を通す。その実装では、利用者が毎回選び直すことになる。
  //
  //spec:covers EX-SYSTEM-003-01: 表示言語に en を明示選択すると文言が en 辞書へ替わり、選択がブラウザーへ保存されて以後の表示で優先されること。
  it('switches the dictionary on an explicit English choice and prefers it next time', async () => {
    const first = render(
      <LocaleProvider initialLocale="ja">
        <LanguageSwitcher />
      </LocaleProvider>,
    )

    await choose('English')

    await waitFor(() => expect(trigger()).toBeInTheDocument())
    expect(document.documentElement.lang).toBe('en')
    expect(window.localStorage.getItem('idmagic.displayLocale')).toBe('en')
    first.unmount()

    // 次のアクセス。ブラウザー言語は ja だが、保存済みの明示選択が優先される。
    render(
      <LocaleProvider>
        <LanguageSwitcher />
      </LocaleProvider>,
    )
    expect(trigger()).toHaveAccessibleName(`${commonDictionary.en.languageSwitcherLabel}: English`)
  })

  // 認可リクエストはブラウザーの遷移なので、明示選択の後に URL の ui_locales を持つ新しい
  // ページの寿命が始まる。再描画で同じ木を見るだけの検査は、再解決が起きないので
  // ヒントを保存済み設定より先に読む実装を通す。そこで木を捨て、URL を差し替えてから描き直す。
  //
  //spec:covers EX-SYSTEM-008-02: ja を明示選択済みの利用者へ ui_locales=en の認可リクエストが来ても、画面が ja 辞書で表示されること。
  it('keeps an explicit Japanese choice when an authorization request hints English', async () => {
    const first = render(
      <LocaleProvider initialLocale="en">
        <LanguageSwitcher />
      </LocaleProvider>,
    )
    await choose('日本語')
    await waitFor(() => expect(document.documentElement.lang).toBe('ja'))
    first.unmount()

    stubGlobal('location', {
      ...window.location,
      pathname: '/authorize',
      search: '?client_id=web-app&ui_locales=en',
    })
    render(
      <LocaleProvider>
        <LanguageSwitcher />
      </LocaleProvider>,
    )

    expect(trigger()).toHaveAccessibleName(`${commonDictionary.ja.languageSwitcherLabel}: 日本語`)
    expect(document.documentElement.lang).toBe('ja')
  })
})
