// 画面の操作と待ち合わせ。実ブラウザーの WebView と、ブラウザーなしの DomPage の両方で同じ操作を使う。
// 画面の中で評価するスクリプトも共有し、片方だけ別の操作を通して成功させない。
import { createHmac } from 'node:crypto'
import { accountSecurityDictionary } from '../../src/features/account/AccountSecurityPage.i18n'
import { totpPageDictionary } from '../../src/features/auth-flow/TotpPage.i18n'
import type { Locale } from '../../src/lib/i18n'
import { commonDictionary } from '../../src/lib/i18n/common.i18n'
import { WebViewCallExpired } from '../e2e/webview-deadline'
import type { Page } from './page'
import { POLL_INTERVAL_MS } from './polling'
import { demo, uiOrigin } from './stack'

// pageDiagnostics は、待ちが期限で落ちたときに本文へ添える手掛かりを、画面を開いた側から受け取る。
const pageDiagnostics = new WeakMap<object, () => string>()

export function attachPageDiagnostics(view: Page, describe: () => string): void {
  pageDiagnostics.set(view, describe)
}

// 待ちの失敗に添える本文の長さ。画面の種類とエラー表示を読み取れれば足りる。
const PAGE_TEXT_EXCERPT_LIMIT = 600

// describePageState は、待ちが期限で落ちた時点の画面を説明する。待っていた文言がなかった
// だけでは、条件の誤り、エラー画面、ログイン画面への遷移を見分けられないため、URL、ページの
// 種類、本文の抜粋、ページの console を並べる。画面の読み取り自体の失敗は説明に含めて返す。
async function describePageState(view: Page): Promise<string> {
  const lines: string[] = []
  try {
    const state = (await view.evaluate(`({
      url: location.href,
      page: document.querySelector('meta[name="idmagic:page"]')?.getAttribute('content') ?? null,
      text: (document.body?.innerText ?? '').replace(/\\s+/g, ' ').trim(),
    })`)) as { url: string; page: string | null; text: string }
    lines.push(
      `url: ${state.url}`,
      `page: ${state.page ?? 'none'}`,
      `text: ${state.text.slice(0, PAGE_TEXT_EXCERPT_LIMIT)}`,
    )
  } catch (error) {
    lines.push(`page state unavailable: ${String(error)}`)
  }
  lines.push(pageDiagnostics.get(view)?.() ?? 'no diagnostics')
  return lines.join('\n  ')
}

export function metaPage(view: Page): Promise<unknown> {
  return view.evaluate(
    'document.querySelector(\'meta[name="idmagic:page"]\')?.getAttribute("content") ?? null',
  )
}

export async function waitForPage(view: Page, kind: string, timeoutMs = 15_000): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      if ((await metaPage(view)) === kind) {
        return
      }
    } catch (error) {
      // 遷移中は evaluate が破棄済みの文書に当たって失敗しうる。これはリトライする。
      // 応答が返らなかったこと (WebViewCallExpired) は別である。飲めば、原因を調べずに
      // 再試行で隠したことになる。
      if (error instanceof WebViewCallExpired) throw error
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  const body = await view.evaluate(`document.body.textContent?.slice(0, 500) ?? ''`).catch(() => '')
  throw new Error(`timeout waiting for page kind=${kind}, body=${body}, last url=${view.url}`)
}

export async function waitForUrl(view: Page, pattern: RegExp, timeoutMs = 15_000): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    if (pattern.test(view.url)) {
      return
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout waiting for url ${pattern}, last=${view.url}`)
}

export async function waitForLocationPath(
  view: Page,
  expected: string,
  timeoutMs = 15_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    if ((await view.evaluate('window.location.pathname')) === expected) {
      return
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout waiting for location.pathname=${expected}`)
}

// view.url は History API 経由の SPA 遷移 (pushState/replaceState) を反映しないため、
// router navigation による URL 同期 は window.location.href を直接ポーリングして検証する。
export async function waitForLocationHref(
  view: Page,
  pattern: RegExp,
  timeoutMs = 15_000,
): Promise<string> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const href = String(await view.evaluate('window.location.href'))
    if (pattern.test(href)) {
      return href
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout waiting for location.href matching ${pattern}`)
}

// 無効なボタンへの click() は何も起こさずに戻り、失敗は次の待機の時間切れとして別の場所に出る。
// 押せない状態で呼ばれたらその場で失敗させる。有効になるのを待つ操作には clickEnabledButtonByText を使う。
function buttonClickError(result: unknown, label: string): Error | undefined {
  if (result === 'clicked') return undefined
  if (result === 'disabled') {
    return new Error(`button is disabled: ${label}; wait with clickEnabledButtonByText`)
  }
  return new Error(`button not found: ${label}`)
}

// ボタンとリンクは名前の完全一致で選ぶ。部分一致では「Add」が「Add role」に、「Delete」が
// 一覧の行の削除ボタンに当たり、意図と違う要素を押しても気づけないためである。
// 名前は aria-label、なければ前後と連続の空白を詰めた表示文字列とする。
const elementNameScript = `(element) =>
  element.getAttribute('aria-label') ?? (element.textContent ?? '').replace(/\\s+/g, ' ').trim()`

export async function clickButtonByText(view: Page, text: string): Promise<void> {
  const result = await view.evaluate(`(() => {
    const nameOf = ${elementNameScript}
    const target = [...document.querySelectorAll('button')]
      .find((b) => nameOf(b) === ${JSON.stringify(text)})
    if (!target) return 'missing'
    if (target.disabled) return 'disabled'
    target.click()
    return 'clicked'
  })()`)
  const error = buttonClickError(result, text)
  if (error) throw error
}

// selectDisplayLanguage はヘッダーの言語の切り替えを開き、指定した言語を選ぶ。切り替えの名前は
// 表示言語で替わるので、どちらの辞書の名前で始まるボタンでも受け付ける。
export async function selectDisplayLanguage(view: Page, locale: Locale): Promise<void> {
  const labels = [
    commonDictionary.ja.languageSwitcherLabel,
    commonDictionary.en.languageSwitcherLabel,
  ]
  const opened = await view.evaluate(`(() => {
    const trigger = [...document.querySelectorAll('button[aria-haspopup="menu"]')]
      .find((button) => ${JSON.stringify(labels)}.some((label) => (button.getAttribute('aria-label') ?? '').startsWith(label)))
    if (!trigger) return false
    trigger.click()
    return true
  })()`)
  if (opened !== true) throw new Error('language switcher not found')
  const deadline = Date.now() + 10_000
  while (Date.now() < deadline) {
    const chosen = await view.evaluate(`(() => {
      const option = document.querySelector('[role="menuitemradio"][lang=${JSON.stringify(locale)}]')
      if (!option) return false
      option.click()
      return true
    })()`)
    if (chosen === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`language option not found: ${locale}`)
}

export async function clickEnabledButtonByText(
  view: Page,
  text: string,
  timeoutMs = 10_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const clicked = await view.evaluate(`(() => {
      const nameOf = ${elementNameScript}
      const target = [...document.querySelectorAll('button')]
        .find((button) => nameOf(button) === ${JSON.stringify(text)} && !button.disabled)
      if (!target) return false
      target.click()
      return true
    })()`)
    if (clicked === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`enabled button not found: ${text}\n  ${await describePageState(view)}`)
}

// i18n 対象の利用者向け操作は、サポート済み locale のいずれで描画されても同じ振る舞いを
// 検証する。文言の一致そのものではなく、操作可能なボタンがあることを確認する。
export async function clickButtonByAnyText(view: Page, texts: string[]): Promise<void> {
  const result = await view.evaluate(`(() => {
    const nameOf = ${elementNameScript}
    const texts = ${JSON.stringify(texts)}
    const target = [...document.querySelectorAll('button')]
      .find((button) => texts.includes(nameOf(button)))
    if (!target) return 'missing'
    if (target.disabled) return 'disabled'
    target.click()
    return 'clicked'
  })()`)
  const error = buttonClickError(result, texts.join(' / '))
  if (error) throw error
}

export async function clickLinkByText(view: Page, text: string): Promise<void> {
  const clicked = await view.evaluate(`(() => {
    const nameOf = ${elementNameScript}
    const target = [...document.querySelectorAll('a')]
      .find((link) => nameOf(link) === ${JSON.stringify(text)})
    if (!(target instanceof HTMLElement)) return false
    target.click()
    return true
  })()`)
  if (clicked !== true) {
    throw new Error(`link not found: ${text}`)
  }
}

// clickLinkByHrefSuffix は、href がその接尾辞で終わるリンクが描かれるまで待ってから押す。
// ページの種類が切り替わった直後は、一覧の取得や表示言語の切り替えでリンクがまだ無いことがある。
export async function clickLinkByHrefSuffix(
  view: Page,
  suffix: string,
  timeoutMs = 10_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const clicked = await view.evaluate(`(() => {
      const target = [...document.links]
        .find((link) => link.getAttribute('href')?.endsWith(${JSON.stringify(suffix)}))
      if (!target) return false
      target.click()
      return true
    })()`)
    if (clicked === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(
    `timeout waiting for a link ending with: ${suffix}\n  ${await describePageState(view)}`,
  )
}

export async function hasText(view: Page, text: string): Promise<boolean> {
  return view.evaluate(
    `document.body.textContent?.includes(${JSON.stringify(text)}) ?? false`,
  ) as Promise<boolean>
}

export async function waitForText(view: Page, text: string, timeoutMs = 10_000): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    if (await hasText(view, text)) {
      return
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout waiting for text: ${text}\n  ${await describePageState(view)}`)
}

export async function setInputValue(
  view: Page,
  selector: string,
  value: string,
  timeoutMs = 10_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      const changed = await view.evaluate(`(() => {
        const input = document.querySelector(${JSON.stringify(selector)})
        if (!(input instanceof HTMLInputElement || input instanceof HTMLTextAreaElement)) return false
        input.focus()
        const prototype = input instanceof HTMLInputElement
          ? HTMLInputElement.prototype
          : HTMLTextAreaElement.prototype
        const descriptor = Object.getOwnPropertyDescriptor(prototype, 'value')
        descriptor?.set?.call(input, ${JSON.stringify(value)})
        input.dispatchEvent(new InputEvent('input', {
          bubbles: true,
          inputType: 'insertReplacementText',
          data: ${JSON.stringify(value)},
        }))
        input.dispatchEvent(new Event('change', { bubbles: true }))
        return true
      })()`)
      if (changed === true) return
    } catch (error) {
      // クライアント側の画面遷移中は evaluate が破棄済みの文書に当たりうるため、描画完了まで再試行する。
      // 応答が返らなかったことは別であり、飲まずに投げる。
      if (error instanceof WebViewCallExpired) throw error
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }

  const body = await view.evaluate(`document.body.textContent?.slice(0, 500) ?? ''`).catch(() => '')
  throw new Error(`timeout waiting for input ${selector}, body=${body}, last url=${view.url}`)
}

// selectedOptionLabel は、共通の選択部品のトリガーが表示する選択中の項目名を返す。トリガーは
// 開閉の記号も持つので、値の表示部分だけを読む。
export async function selectedOptionLabel(view: Page, selector: string): Promise<string> {
  return view.evaluate<string>(
    `document.querySelector(${JSON.stringify(`${selector} [data-slot="select-value"]`)})?.textContent?.trim() ?? ''`,
  )
}

export async function setSelectValue(view: Page, selector: string, value: string): Promise<void> {
  await setSelectValueAt(view, selector, 0, value)
}

// setSelectValueAt は selector に複数マッチする場合に index 番目 (0 始まり) の
// select を対象にする。複数の select が並ぶ検索条件行 UI 向け。
export async function setSelectValueAt(
  view: Page,
  selector: string,
  index: number,
  value: string,
): Promise<void> {
  await chooseSelectOption(view, selector, index, value, 'value')
}

export function selectOptionByLabel(view: Page, selector: string, label: string): Promise<string> {
  return chooseSelectOption(view, selector, 0, label, 'label')
}

async function chooseSelectOption(
  view: Page,
  selector: string,
  index: number,
  expected: string,
  match: 'label' | 'value',
): Promise<string> {
  const opened = await view.evaluate(`(() => {
    const trigger = document.querySelectorAll(${JSON.stringify(selector)})[${index}]
    if (!(trigger instanceof HTMLButtonElement) || trigger.disabled) return false
    trigger.click()
    return true
  })()`)
  if (!opened) {
    throw new Error(`select not found at index ${index}: ${selector}`)
  }
  const deadline = Date.now() + 10000
  while (Date.now() < deadline) {
    const selected = await view.evaluate<string | null>(`(() => {
      const trigger = document.querySelectorAll(${JSON.stringify(selector)})[${index}]
      const list = document.getElementById(trigger?.getAttribute('aria-controls') ?? '')
      const option = [...(list?.querySelectorAll('[role="option"][data-value]') ?? [])]
        .find((item) => ${match === 'label' ? 'item.textContent.trim()' : 'item.dataset.value'} === ${JSON.stringify(expected)})
      if (!(option instanceof HTMLElement)) return null
      option.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }))
      option.click()
      return option.dataset.value
    })()`)
    if (typeof selected === 'string') return selected
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`select option ${JSON.stringify(expected)} not found: ${selector}`)
}

// トリガーは Base UI の Select/DropdownMenu どちらも <button> を描画する。項目は Select が
// role="option" (ARIA listbox パターン)、DropdownMenu が role="menuitem" なので両方を対象にする。
export async function selectDropdownOption(
  view: Page,
  triggerText: string,
  optionText: string,
): Promise<void> {
  const openDeadline = Date.now() + 10_000
  let opened = false
  while (Date.now() < openDeadline) {
    opened = Boolean(
      await view.evaluate(`(() => {
        const target = [...document.querySelectorAll('button')]
          .find((button) => (button.textContent ?? '').includes(${JSON.stringify(triggerText)}) && !button.disabled)
        if (!(target instanceof HTMLElement)) return false
        target.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }))
        target.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))
        target.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }))
        target.dispatchEvent(new MouseEvent('mouseup', { bubbles: true, button: 0 }))
        target.click()
        return true
      })()`),
    )
    if (opened) break
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  if (!opened) {
    throw new Error(`dropdown trigger not found: ${triggerText}`)
  }

  const deadline = Date.now() + 10_000
  while (Date.now() < deadline) {
    const selected = await view.evaluate(`(() => {
      const target = [...document.querySelectorAll('[role="option"], [role="menuitem"]')]
        .find((item) => (item.textContent ?? '').includes(${JSON.stringify(optionText)}))
      if (!(target instanceof HTMLElement)) return false
      target.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }))
      target.click()
      return true
    })()`)
    if (selected === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  const available =
    await view.evaluate(`(() => [...document.querySelectorAll('[role="option"], [role="menuitem"]')]
    .map((item) => item.textContent?.trim() ?? '')
    .filter(Boolean)
    .join(' | '))()`)
  throw new Error(`dropdown option not found: ${optionText}; available=${available}`)
}

// chooseSearchOption はサーバー検索の選択部品（role="combobox" の入力欄）に検索語を入れ、
// 候補から optionText を含む項目を選ぶ。入力欄は名前の完全一致で選び、候補はテストデータ
// （利用者名やメールアドレス）を含む表示なので部分一致で選ぶ。
export async function chooseSearchOption(
  view: Page,
  inputName: string,
  query: string,
  optionText: string,
): Promise<void> {
  const deadline = Date.now() + 10_000
  let typed = false
  while (Date.now() < deadline && !typed) {
    typed = Boolean(
      await view.evaluate(`(() => {
        const input = [...document.querySelectorAll('input[role="combobox"]')]
          .find((node) => [node.getAttribute('aria-label'), '#' + node.id].includes(${JSON.stringify(inputName)}))
        if (!(input instanceof HTMLInputElement) || input.disabled) return false
        input.focus()
        input.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))
        Object.getOwnPropertyDescriptor(HTMLInputElement.prototype, 'value')?.set?.call(input, ${JSON.stringify(query)})
        input.dispatchEvent(new InputEvent('input', { bubbles: true, inputType: 'insertText', data: ${JSON.stringify(query)} }))
        return true
      })()`),
    )
    if (!typed) await Bun.sleep(POLL_INTERVAL_MS)
  }
  if (!typed)
    throw new Error(`search input not found: ${inputName}\n  ${await describePageState(view)}`)
  while (Date.now() < deadline) {
    // 直前に選んだ別の入力欄の候補は、閉じるまで DOM に残る。この入力欄が開いた一覧の中だけを探す。
    const selected = await view.evaluate(`(() => {
      const input = [...document.querySelectorAll('input[role="combobox"]')]
        .find((node) => [node.getAttribute('aria-label'), '#' + node.id].includes(${JSON.stringify(inputName)}))
      const list = document.getElementById(input?.getAttribute('aria-controls') ?? '')
      const target = [...(list?.querySelectorAll('[role="option"]') ?? [])]
        .find((item) => (item.textContent ?? '').includes(${JSON.stringify(optionText)}))
      if (!(target instanceof HTMLElement)) return false
      target.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }))
      target.click()
      return true
    })()`)
    if (selected === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`search option not found: ${optionText}\n  ${await describePageState(view)}`)
}

export async function clickMenuItemByText(view: Page, text: string): Promise<void> {
  const deadline = Date.now() + 10_000
  while (Date.now() < deadline) {
    const clicked = await view.evaluate(`(() => {
      const target = [...document.querySelectorAll('[role="menuitem"]')]
        .find((item) => (item.textContent ?? '').includes(${JSON.stringify(text)}))
      if (!(target instanceof HTMLElement)) return false
      target.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, button: 0 }))
      target.dispatchEvent(new MouseEvent('mousedown', { bubbles: true, button: 0 }))
      target.dispatchEvent(new PointerEvent('pointerup', { bubbles: true, button: 0 }))
      target.dispatchEvent(new MouseEvent('mouseup', { bubbles: true, button: 0 }))
      target.click()
      return true
    })()`)
    if (clicked === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`menu item not found: ${text}`)
}

export async function clickSummaryByText(view: Page, text: string): Promise<void> {
  const clicked = await view.evaluate(`(() => {
    const target = [...document.querySelectorAll('summary')]
      .find((summary) => (summary.textContent ?? '').includes(${JSON.stringify(text)}))
    if (!(target instanceof HTMLElement)) return false
    target.click()
    return true
  })()`)
  if (clicked !== true) {
    throw new Error(`summary not found: ${text}`)
  }
}

export async function setCheckboxValue(
  view: Page,
  selector: string,
  checked: boolean,
): Promise<void> {
  const changed = await view.evaluate(`(() => {
    const input = document.querySelector(${JSON.stringify(selector)})
    if (!(input instanceof HTMLInputElement) || input.type !== 'checkbox') return false
    input.checked = ${checked ? 'true' : 'false'}
    input.dispatchEvent(new Event('input', { bubbles: true }))
    input.dispatchEvent(new Event('change', { bubbles: true }))
    return true
  })()`)
  if (changed !== true) {
    throw new Error(`checkbox not found: ${selector}`)
  }
}

// 描画を待たずに querySelector(...).click() すると、要素がまだないときに null の click として
// 失敗し、どの要素だったかを名乗らない。出現を待って押し、見つからなければセレクターを示す。
// 無効なボタンの click() は何も起こさずに成功するので、有効になるまで待つ。
export async function clickSelector(
  view: Page,
  selector: string,
  timeoutMs = 10_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    const clicked = await view.evaluate(`(() => {
      const target = document.querySelector(${JSON.stringify(selector)})
      if (!(target instanceof HTMLElement) || target.matches(':disabled')) return false
      target.click()
      return true
    })()`)
    if (clicked === true) return
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`element not found or disabled: ${selector}, last url=${view.url}`)
}

export async function clickElementByAriaLabel(view: Page, label: string): Promise<void> {
  const clicked = await view.evaluate(`(() => {
    const target = document.querySelector(${JSON.stringify(`[aria-label="${label}"]`)})
    if (!(target instanceof HTMLElement)) return false
    target.click()
    return true
  })()`)
  if (clicked !== true) {
    throw new Error(`element not found by aria-label: ${label}`)
  }
}

export async function clickNavLinkByText(
  view: Page,
  navLabel: string,
  text: string,
): Promise<void> {
  const clicked = await view.evaluate(`(() => {
    const nav = document.querySelector(${JSON.stringify(`nav[aria-label="${navLabel}"]`)})
    if (!nav) return false
    const target = [...nav.querySelectorAll('a')]
      .find((a) => (a.textContent ?? '').trim() === ${JSON.stringify(text)})
    if (!target) return false
    target.click()
    return true
  })()`)
  if (clicked !== true) {
    throw new Error(`nav link not found: ${navLabel} / ${text}`)
  }
}

export async function clickNavLinkByAnyText(
  view: Page,
  navLabels: string[],
  texts: string[],
): Promise<void> {
  const clicked = await view.evaluate(`(() => {
    const navLabels = ${JSON.stringify(navLabels)}
    const texts = ${JSON.stringify(texts)}
    const nav = [...document.querySelectorAll('nav')]
      .find((candidate) => navLabels.includes(candidate.getAttribute('aria-label') ?? ''))
    if (!nav) return false
    const target = [...nav.querySelectorAll('a')]
      .find((link) => texts.includes((link.textContent ?? '').trim()))
    if (!target) return false
    target.click()
    return true
  })()`)
  if (clicked !== true) {
    throw new Error(`nav link not found: ${navLabels.join(' / ')} / ${texts.join(' / ')}`)
  }
}

export async function waitForAnyText(
  view: Page,
  texts: string[],
  timeoutMs = 10_000,
): Promise<void> {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    for (const candidate of texts) {
      if (await hasText(view, candidate)) return
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout waiting for text: ${texts.join(' / ')}`)
}

// username を渡せるのは、制御面のシナリオが system_admin を持つ別の投入済み利用者を
// 要するためである。投入した利用者はいずれも同じ user_password を共有する。
export async function loginFromCurrentPage(
  view: Page,
  username: string = demo.username,
): Promise<void> {
  await waitForPage(view, 'login')
  await view.click('input[name="username"]')
  await view.type(username)
  await view.click('input[name="password"]')
  await view.type(demo.password)
  await view.click('button[type="submit"]')
}

export async function navigateAndLogin(
  view: Page,
  path: string,
  expectedPage: string,
  username: string = demo.username,
): Promise<void> {
  await view.navigate(`${uiOrigin}${path}`)
  await loginFromCurrentPage(view, username)
  await waitForPage(view, expectedPage, 30_000)
}

// totpCode は RFC 6238 の 30 秒刻み、6 桁、SHA-1 のコードを secret から作る。
export function totpCode(secret: string, now = Date.now()): string {
  const counter = Math.floor(now / 1000 / 30)
  const key = decodeBase32(secret.replace(/\s+/g, ''))
  const message = Buffer.alloc(8)
  message.writeBigUInt64BE(BigInt(counter))
  const digest = createHmac('sha1', key).update(message).digest()
  const offset = digest[digest.length - 1] & 0x0f
  const binary =
    ((digest[offset] & 0x7f) << 24) |
    ((digest[offset + 1] & 0xff) << 16) |
    ((digest[offset + 2] & 0xff) << 8) |
    (digest[offset + 3] & 0xff)
  return String(binary % 1_000_000).padStart(6, '0')
}

const usedTotpSteps = new Map<string, number>()

// freshTotpCode は、この実行でまだ送っていないコードを返す。サーバーは受け付けたステップ以前の
// コードを拒否し、時計のずれとして次のステップまでを許す。続けて呼ぶと、次のステップのコードを返すか、
// サーバーがそれを受け付ける時刻まで待つ。
export async function freshTotpCode(secret: string): Promise<string> {
  const currentStep = () => Math.floor(Date.now() / 1000 / 30)
  const step = Math.max(currentStep(), (usedTotpSteps.get(secret) ?? 0) + 1)
  usedTotpSteps.set(secret, step)
  while (step > currentStep() + 1) await Bun.sleep(POLL_INTERVAL_MS)
  return totpCode(secret, step * 30_000)
}

function decodeBase32(value: string): Buffer {
  const alphabet = 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'
  let bits = ''
  for (const char of value.toUpperCase().replace(/=+$/, '')) {
    const index = alphabet.indexOf(char)
    if (index < 0) continue
    bits += index.toString(2).padStart(5, '0')
  }
  const bytes: number[] = []
  for (let i = 0; i + 8 <= bits.length; i += 8) {
    bytes.push(Number.parseInt(bits.slice(i, i + 8), 2))
  }
  return Buffer.from(bytes)
}

// systemAdminTotpSecret は、システム管理者が最初のシステムコンソールの spec で登録した TOTP の
// secret である。実行全体でサーバーは一つなので、登録は一度だけ行い、以降の spec はこの値でコードを作る。
let systemAdminTotpSecret: string | undefined

// navigateAndLoginAsSystemAdmin は、システム管理者として MFA で認証してシステムコンソールの path を開く。
// 制御面の操作は MFA で成立した認証を求める (REQ-SYSTEM-033)。TOTP がまだなければアカウントの
// セキュリティで登録し、パスワードの後に求められる TOTP、または MFA を求める再認可に答える。
export async function navigateAndLoginAsSystemAdmin(
  view: Page,
  path: string,
  expectedPage: string,
): Promise<void> {
  if (systemAdminTotpSecret === undefined) {
    await navigateAndLogin(view, '/account/security', 'account-security', demo.systemAdminUsername)
    await clickButtonByText(view, accountSecurityDictionary.en.setUpTotp)
    await waitForText(view, accountSecurityDictionary.en.setupKey)
    const secret = String(
      await view.evaluate('document.querySelector("#totp-secret")?.value ?? ""'),
    )
    if (secret === '') throw new Error('the TOTP enrollment showed no setup key')
    await setInputValue(view, '#totp-code', await freshTotpCode(secret))
    await clickButtonByText(view, accountSecurityDictionary.en.completeEnrollment)
    await waitForText(view, accountSecurityDictionary.en.totpEnrolled)
    systemAdminTotpSecret = secret
  }
  const secret = systemAdminTotpSecret
  await view.navigate(`${uiOrigin}${path}`)
  let deadline = Date.now() + 30_000
  while (Date.now() < deadline) {
    let page: unknown
    try {
      page = await metaPage(view)
    } catch {
      // 遷移中は evaluate が破棄済みの文書に当たって失敗しうる。これはリトライする。
    }
    if (page === expectedPage) return
    if (page === 'login') {
      await loginFromCurrentPage(view, demo.systemAdminUsername)
      await waitForPageToLeave(view, 'login')
    } else if (page === 'totp') {
      const code = await freshTotpCode(secret)
      // コードを待った時間は、画面の遷移を待つ期限に数えない。
      deadline = Date.now() + 30_000
      await setInputValue(view, '#code', code)
      await clickEnabledButtonByText(view, totpPageDictionary.en.verifyCode)
      await waitForPageToLeave(view, 'totp')
    } else {
      await Bun.sleep(POLL_INTERVAL_MS)
    }
  }
  throw new Error(`timeout waiting for page kind=${expectedPage} as the system administrator`)
}

async function waitForPageToLeave(view: Page, kind: string): Promise<void> {
  const deadline = Date.now() + 15_000
  while (Date.now() < deadline) {
    try {
      if ((await metaPage(view)) !== kind) return
    } catch {
      return
    }
    await Bun.sleep(POLL_INTERVAL_MS)
  }
  throw new Error(`timeout leaving page kind=${kind}`)
}

// registerMicrosoft365InPage は、ページの中で評価して Microsoft Entra ID のアプリを登録し、その ID を返す式を
// 作る。`api` と `account` を宣言した非同期の関数の中に埋め込む。Entra の連携はアプリが所有するので、
// ドメインを構成する spec はまずアプリを登録する。登録は割り当てを求めないので、続けて管理者自身を割り当てる。
export function registerMicrosoft365InPage(entraTenantID: string): string {
  return `await (async () => {
    const id = (await api.registerMicrosoft365Application(account.csrf_token, ${JSON.stringify(entraTenantID)})).application_id
    await api.assignApplication(account.csrf_token, id, { subject_type: 'user', subject_id: account.id })
    return id
  })()`
}

// removeEntraFederationInPage は、ページの中で評価する後始末の文である。`api` と `account` を宣言した
// 非同期の関数の中に埋め込む。Microsoft Entra ID のアプリごとに、構成したドメインへ Managed への切り戻しの
// 観測を取り込んでから解除し、ドメインがなくなったアプリを削除する。レルム探索のスタブは答えのないドメインに
// Unknown を返すので、解除はこの観測で判定される。スタブへ答えを与えた spec は、後始末の前に
// answerEntraRealm で戻す。
export const removeEntraFederationInPage = `
  const entraApplications = (await api.listWsFedRelyingParties())
    .filter(rp => rp.entra_profile && rp.application_id)
  for (const rp of entraApplications) {
    for (const configured of rp.entra_profile.domains) {
      await api.recordEntraFederationObservation(account.csrf_token, rp.application_id, configured.domain, {
        format: 'idmagic.entra-federation-observation.v1',
        entra_tenant_id: rp.entra_profile.entra_tenant_id,
        domain: configured.domain,
        authentication_type: 'Managed', // e2e-wording: data（Entra の応答の値）
        retrieved_at: new Date().toISOString(),
        federation_configurations: [],
      })
      await api.removeEntraFederationDomain(account.csrf_token, rp.application_id, configured.domain)
    }
    await api.deleteAdminApplication(account.csrf_token, rp.application_id)
  }
`
