import { accountApprovalsDictionary } from '../../src/features/account/AccountApprovalsPage.i18n'
import { consentPageDictionary } from '../../src/features/auth-flow/ConsentPage.i18n'
// docs/requirements/standards.md の WCAG22-KEYBOARD と WCAG22-FOCUS を、実ブラウザーの認証画面、
// アカウントポータル、管理コンソールで観測する。
//
// この 2 件の標準要件は算出後の状態でしか区別できない。前者は実キーの走査と活性化がフォーカスをどう
// 動かすかであり、後者は Tailwind を算出したあとのスタイルとヒットテストである。Happy DOM の
// 単体テストで書けるのは「クラス名が付いている」までなので、この 2 件は E2E が持つ。
// 残る 2 件 (WCAG22-LABELS-ERRORS / WCAG22-STATUS) は認証画面、アカウントポータル、共通部品の単体テストが持つ。
//
// キーの送り方と、結果を読む前の待ち合わせは keyboard.ts が定める。
import { expect, test } from 'bun:test'
import { adminUsersDictionary } from '../../src/features/admin-users/AdminUsersPage.i18n'
import { commonDictionary } from '../../src/lib/i18n/common.i18n'
import {
  authorizePath,
  demo,
  withSignedInView,
  openWebView,
  uiOrigin,
  waitForPage,
  waitForUrl,
} from './fixtures'
import { ACTIVATE, pressTab, FINISH_ANIMATIONS, settleFrames, waitForCondition } from './keyboard'

type FocusReport = {
  label: string
  focusable: boolean
  obscured: boolean
  indicator: string[]
}

/** 一覧の表を除いた、本文の文字列。行を選ぶと替わる詳細の表示を読むために使う。 */
const DETAIL_TEXT = `(() => {
  const main = document.querySelector('main').cloneNode(true)
  main.querySelectorAll('table').forEach((table) => table.remove())
  return main.textContent
})()`

/** いま焦点のある要素を、失敗したときに読める文字列にする。 */
const ACTIVE_LABEL = `(() => {
  const el = document.activeElement
  if (!el) return 'none'
  return [el.tagName, el.getAttribute('type') ?? '', el.getAttribute('name') ?? '',
    (el.getAttribute('aria-label') ?? el.textContent ?? '').trim().slice(0, 24)].join('|')
})()`

async function activeLabel(view: Bun.WebView): Promise<string> {
  return String(await view.evaluate(ACTIVE_LABEL))
}

/**
 * 走査だけで、`match` を満たす要素へフォーカスを移す。`match` は `el` を受ける JavaScript の
 * 式である。上限まで押しても届かないなら、その要素はキーボードから到達できない。
 */
async function tabUntil(view: Bun.WebView, match: string, limit = 24): Promise<void> {
  const test = `(() => { const el = document.activeElement; return el ? Boolean(${match}) : false })()`
  // 直前の活性化 (ダイアログを開くなど) が焦点を動かし終えてから読み始める。
  await settleFrames(view)
  for (let pressed = 0; pressed <= limit; pressed++) {
    if ((await view.evaluate(test)) === true) return
    await pressTab(view)
  }
  throw new Error(
    `キーボードの走査が ${limit} 回で ${match} に届かなかった。最後の焦点=${await activeLabel(view)}`,
  )
}

/**
 * いま出ている画面のフォーカス表示を測る。`focus()` の直後は遷移の途中なので、要素の遷移が
 * 終わってから読む。途中で読むと、透明なリング (遷移の初期フレーム) を「表示が無い」と
 * 読み違える。
 */
const MEASURE_FOCUS = (selector: string, start: number, end: number) => `(() => {
  const finish = ${FINISH_ANIMATIONS}
  const paint = (el) => {
    const style = getComputedStyle(el)
    return {
      outlineStyle: style.outlineStyle, outlineWidth: style.outlineWidth,
      boxShadow: style.boxShadow, borderColor: style.borderColor,
      borderWidth: style.borderWidth, backgroundColor: style.backgroundColor,
    }
  }
  const transparent = (color) =>
    color === 'transparent' ||
    /rgba\\([^)]*,\\s*0(?:\\.0+)?\\s*\\)/.test(color) ||
    /\\/\\s*0(?:\\.0+)?\\s*\\)/.test(color)
  const shadows = (value) =>
    value === 'none' ? [] : value.split(/,(?![^(]*\\))/).map((part) => part.trim())
  const drawnShadow = (shadow) => {
    const color = shadow.match(/^[a-z]+\\([^)]*\\)|^#[0-9a-f]+|^[a-z]+/i)?.[0] ?? ''
    const lengths = shadow.replace(color, '').match(/-?\\d*\\.?\\d+px/g) ?? []
    return !transparent(color) && lengths.some((length) => parseFloat(length) !== 0)
  }
  const label = (el) => [el.tagName, el.getAttribute('type') ?? '', el.getAttribute('name') ?? '',
    (el.getAttribute('aria-label') ?? el.textContent ?? '').trim().slice(0, 24)].join('|')

  const elements = [...document.querySelectorAll(${JSON.stringify(selector)})].slice(${start}, ${end})
  document.activeElement?.blur?.()
  finish(elements)
  const base = elements.map(paint)

  const report = []
  for (let index = 0; index < elements.length; index++) {
    const el = elements[index]
    el.focus()
    finish([el])
    const focusable = document.activeElement === el
    const focused = paint(el)
    const before = base[index]
    const indicator = []
    if (focused.outlineStyle !== 'none' && parseFloat(focused.outlineWidth) > 0) indicator.push('outline')
    if (shadows(focused.boxShadow).some(drawnShadow) &&
        focused.boxShadow !== before.boxShadow) indicator.push('shadow')
    if (focused.borderColor !== before.borderColor && !transparent(focused.borderColor) &&
        parseFloat(focused.borderWidth) > 0) indicator.push('border')
    if (focused.backgroundColor !== before.backgroundColor &&
        !transparent(focused.backgroundColor)) indicator.push('background')
    const box = el.getBoundingClientRect()
    const topmost = document.elementFromPoint(box.left + box.width / 2, box.top + box.height / 2)
    el.blur()
    finish([el])
    report.push({
      label: label(el), focusable, indicator,
      obscured: !(topmost === el || el.contains(topmost)),
    })
  }
  return JSON.stringify(report)
})()`

async function measureFocus(
  view: Bun.WebView,
  selector = 'a[href], button, input, select, textarea, [tabindex]',
): Promise<FocusReport[]> {
  // セッションの一覧など、共有の E2E 環境で件数が増える画面もある。
  // 1 回の evaluate が 10 秒の期限を越えないよう、各要素の表示が落ち着くまでの待機を分割する。
  const count = await view.evaluate<number>(
    `document.querySelectorAll(${JSON.stringify(selector)}).length`,
  )
  const report: FocusReport[] = []
  const batchSize = 8
  for (let start = 0; start < count; start += batchSize) {
    const batch = JSON.parse(
      String(await view.evaluate(MEASURE_FOCUS(selector, start, start + batchSize))),
    ) as FocusReport[]
    report.push(...batch)
  }
  return report
}

/** `tabUntil` へ渡す、表示文字列でボタンを選ぶ式。画面の言語が切り替わっても効くよう両方見る。 */
function buttonWithText(texts: string[]): string {
  return `el.tagName === 'BUTTON' && ${JSON.stringify(texts)}.some((text) => (el.textContent ?? '').includes(text))`
}

//spec:covers WCAG22-KEYBOARD: サインインから同意までの認証操作は、ポインターを 1 度も使わずに
// キーボードだけで完了する。走査で届き、走査で活性化し、判断がクライアントへ返るところまで
// 到達する。
//
// この試験は view.click を 1 度も呼ばない。呼べば「マウスで押せた」ことしか言えず、行を
// 区別できない。
//
// 同意は「許可」ではなく「拒否」で終える。許可すると同意レコードが残り、同じサーバーを
// 共有するあとの spec から同意の段が消えてしまう。拒否は AuthorizationRequest を Rejected に
// するだけでレコードを残さないので、共有の状態に触れずに済む。許可の側は「走査で届く」ところ
// まで観測する。
test('every authentication step completes with the keyboard alone', async () => {
  const view = await openWebView({ width: 1280, height: 2000 })
  try {
    // prompt=consent で毎回同意画面を通す。指定が無いと、先に同意を与えた spec があるかどうかで
    // この試験が測る歩数が変わる。
    await view.navigate(`${uiOrigin}${authorizePath('wcag-keyboard')}&prompt=consent`)
    await waitForPage(view, 'login')

    // 走査の順序が文書の順序から外れていないこと。正の tabindex は順序を書き換えるので、
    // 画面を読む順と操作する順がずれる。
    expect(
      await view.evaluate<number>(`[...document.querySelectorAll('[tabindex]')]
        .map((el) => el.tabIndex).filter((index) => index > 0).length`),
    ).toBe(0)

    await tabUntil(view, `el.getAttribute('name') === 'username'`)
    await view.type(demo.username)
    await tabUntil(view, `el.getAttribute('name') === 'password'`)
    await view.type(demo.password)
    await tabUntil(view, `el.tagName === 'BUTTON' && el.getAttribute('type') === 'submit'`)
    await view.press(ACTIVATE)

    // 同意画面に着いたこと自体が、サインインがキーボードだけで完了した証拠である。
    // サーバーはここへ、認証が成立した要求しか回さない。
    await waitForPage(view, 'consent')
    await tabUntil(
      view,
      buttonWithText([consentPageDictionary.ja.allow, consentPageDictionary.en.allow]),
    )
    await tabUntil(
      view,
      buttonWithText([accountApprovalsDictionary.ja.deny, consentPageDictionary.en.deny]),
    )
    await view.press(ACTIVATE)

    await waitForUrl(view, /localhost:3000\/callback/)
    const callback = new URL(view.url)
    expect(callback.searchParams.get('error')).toBe('access_denied')
    expect(callback.searchParams.get('state')).toBe('wcag-keyboard')
  } finally {
    view.close()
  }
}, 60_000)

//spec:covers WCAG22-KEYBOARD, WCAG22-FOCUS: アカウントの各画面で現在地のリンクへ実キーで到達し、画面内の操作に視認可能なフォーカス表示があり、ナビゲーションをキーボードで実行できること。
test.each([
  ['/account', 'account-home'],
  ['/account/security', 'account-security'],
  ['/account/activity', 'account-activity'],
  ['/account/applications', 'account-applications'],
])(
  'account keyboard and focus: %s',
  async (path, marker) => {
    await withSignedInView(
      { width: 1280, height: 2000, path: path, page: marker },
      async (view) => {
        await tabUntil(view, `el.matches('nav a[aria-current="page"]')`, 40)
        const report = await measureFocus(
          view,
          'nav a[aria-current="page"], main a[href], main button, main input, main select, main textarea',
        )
        expect(report.some((stop) => stop.focusable)).toBe(true)
        expect(report.filter((stop) => stop.focusable && stop.indicator.length === 0)).toEqual([])
        expect(report.filter((stop) => stop.focusable && stop.obscured)).toEqual([])
        const destination = path === '/account' ? '/account/security' : '/account'
        await tabUntil(
          view,
          `el.matches('nav a') && new URL(el.href).pathname.endsWith(${JSON.stringify(destination)})`,
          60,
        )
        await view.press('\r')
        await waitForPage(view, path === '/account' ? 'account-security' : 'account-home')
      },
    )
  },
  90_000,
)

//spec:covers WCAG22-KEYBOARD, WCAG22-FOCUS: 管理者が表の利用者選択をキーボードで実行し、確認ダイアログ内で走査して取り消せること。
test('admin user table and confirmation dialog can be operated with the keyboard', async () => {
  await withSignedInView(
    { width: 1600, height: 2000, path: '/admin/users', page: 'admin-users' },
    async (view) => {
      await tabUntil(view, `el.matches('nav a[aria-current="page"]')`, 60)
      await tabUntil(view, `el.matches('table button[aria-pressed="false"]')`, 60)
      await view.press(ACTIVATE)
      await waitForCondition(
        view,
        `document.activeElement?.getAttribute('aria-pressed') === 'true'`,
        '焦点のある行の選択',
      )
      const report = await measureFocus(
        view,
        'table button[aria-pressed="true"], nav a[aria-current="page"]',
      )
      expect(report.filter((stop) => stop.focusable).length).toBeGreaterThanOrEqual(2)
      expect(
        report.filter((stop) => stop.focusable && (stop.obscured || stop.indicator.length === 0)),
      ).toEqual([])

      // 最初の行を選び直して、確定の直前で取り消す。
      await tabUntil(view, `el.matches('table tbody tr:first-child button')`, 80)
      await view.press(ACTIVATE)
      await tabUntil(
        view,
        buttonWithText([
          adminUsersDictionary.en.disableAccount,
          adminUsersDictionary.ja.disableAccount,
        ]),
        80,
      )
      await view.press(ACTIVATE)
      await tabUntil(view, `el.closest('[role="dialog"]') && el.tagName === 'BUTTON'`, 10)
      for (let index = 0; index < 4; index++) {
        await pressTab(view)
        expect(
          await view.evaluate(`Boolean(document.activeElement?.closest('[role="dialog"]'))`),
        ).toBe(true)
      }
      const dialogFocus = await measureFocus(view, '[role="dialog"] button')
      expect(dialogFocus.filter((stop) => stop.focusable).length).toBeGreaterThanOrEqual(2)
      expect(
        dialogFocus.filter(
          (stop) => stop.focusable && (stop.obscured || stop.indicator.length === 0),
        ),
      ).toEqual([])
      await tabUntil(
        view,
        buttonWithText([commonDictionary.en.cancel, commonDictionary.ja.cancel]),
        4,
      )
      await view.press(ACTIVATE)
      // 閉じる遷移が終わってダイアログが外れ、焦点が開いたボタンへ戻るのを待つ。
      await waitForCondition(
        view,
        `document.querySelector('[role="dialog"]') === null`,
        '取り消したダイアログの消去',
      )
      await waitForCondition(
        view,
        `document.activeElement?.textContent.trim() === ${JSON.stringify(adminUsersDictionary.en.disableAccount)}`,
        '開いたボタンへの焦点の復帰',
      )
    },
  )
}, 90_000)

//spec:covers WCAG22-KEYBOARD, WCAG22-FOCUS: 詳細を並べて示す一覧で、未選択の行の選択ボタンに Tab で到達し、Space でも Enter でも選択でき、詳細が選んだ行に替わること。選択ボタンに視認可能なフォーカス表示があること。
test.each([
  ['/admin/groups', 'admin-groups', 'Space', ACTIVATE],
  ['/admin/roles', 'admin-roles', 'Space', ACTIVATE],
  ['/admin/audit_events', 'admin-audit-events', 'Enter', '\r'],
])(
  'admin list row selection with the keyboard: %s (%s, %s)',
  async (path, marker, _keyName, key) => {
    await withSignedInView({ width: 1600, height: 2000, path, page: marker }, async (view) => {
      // 詳細は表の外に出る。選択の前後で、選んだ行に固有の文字列が表の外にあるかを読む。
      await tabUntil(view, `el.matches('table button[aria-pressed="false"]')`, 80)
      const detailBefore = String(await view.evaluate(DETAIL_TEXT))
      const rowLabel = String(
        await view.evaluate(`document.activeElement.querySelector('span')?.textContent
          ?? document.activeElement.textContent`),
      ).trim()
      expect(rowLabel).not.toBe('')
      await view.press(key)
      await waitForCondition(
        view,
        `document.activeElement?.matches('table button[aria-pressed="true"]')`,
        '焦点のある行の選択',
      )
      expect(
        await view.evaluate(
          `document.querySelectorAll('table button[aria-pressed="true"]').length`,
        ),
      ).toBe(1)
      await waitForCondition(
        view,
        `${DETAIL_TEXT} !== ${JSON.stringify(detailBefore)} && ${DETAIL_TEXT}.includes(${JSON.stringify(rowLabel)})`,
        '選んだ行の詳細の表示',
      )
      const report = await measureFocus(view, 'table button[aria-pressed="true"]')
      expect(report).toHaveLength(1)
      expect(report[0]?.focusable).toBe(true)
      expect(report[0]?.obscured).toBe(false)
      expect(report[0]?.indicator).not.toEqual([])
    })
  },
  90_000,
)

//spec:covers WCAG22-KEYBOARD, WCAG22-FOCUS: 管理者の共通フォームの入力欄に実キーで到達し、フォーカスした欄へ入力できること。
test('admin creation form is reachable and usable with the keyboard', async () => {
  await withSignedInView(
    { width: 1280, height: 1600, path: '/admin/users/new', page: 'admin-user-create' },
    async (view) => {
      await tabUntil(view, `el.matches('#preferred_username')`, 60)
      await view.type('wcag-keyboard')
      expect(await view.evaluate(`document.activeElement.value`)).toBe('wcag-keyboard')
      const report = await measureFocus(view, '#preferred_username, #password')
      expect(report.filter((stop) => stop.focusable)).toHaveLength(2)
      expect(
        report.filter((stop) => stop.focusable && (stop.obscured || stop.indicator.length === 0)),
      ).toEqual([])
    },
  )
}, 90_000)

//spec:covers WCAG22-FOCUS: 走査で止まる要素はどれも、視認できるフォーカス表示を持ち、他の要素に
// 完全に隠れていない。表示の有無だけを見ると、透明なリングを描く実装も通ってしまうので、
// 非フォーカス時との差と、その差が透明でないことの両方を読む。
test('every focus stop on an authentication screen is visible and unobscured', async () => {
  const view = await openWebView({ width: 1280, height: 2000 })
  try {
    await view.navigate(`${uiOrigin}${authorizePath('wcag-focus')}&prompt=consent`)
    await waitForPage(view, 'login')

    const login = await measureFocus(view)
    expect(login.length).toBeGreaterThan(3)
    expect(login.filter((stop) => stop.focusable && stop.indicator.length === 0)).toEqual([])
    expect(login.filter((stop) => stop.focusable && stop.obscured)).toEqual([])

    // 同意画面はサインインの後ろにあり、要素の種類も違う。1 画面だけでは標準要件を満たしたと
    // 言えないので、続きの画面でも同じことを測る。ここは標準要件が言う対象ではないので、
    // サインイン自体はポインターで進めてよい。
    await view.click('input[name="username"]')
    await view.type(demo.username)
    await view.click('input[name="password"]')
    await view.type(demo.password)
    await view.click('button[type="submit"]')
    await waitForPage(view, 'consent')

    const consent = await measureFocus(view)
    expect(consent.length).toBeGreaterThan(1)
    expect(consent.filter((stop) => stop.focusable && stop.indicator.length === 0)).toEqual([])
    expect(consent.filter((stop) => stop.focusable && stop.obscured)).toEqual([])
  } finally {
    view.close()
  }
}, 60_000)
