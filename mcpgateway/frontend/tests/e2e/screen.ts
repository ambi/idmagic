// 実ブラウザーの画面を、利用者が読む文言とラベルで操作する。
const waitTimeout = 15_000
const pollInterval = 25

// 表示言語の初期値はブラウザーの言語で決まるので、実行する環境の言語から切り離す。
const language = '--accept-lang=en-US'

// Ubuntu 23.10 以降とコンテナーでは、sandbox を保った Chrome が起動できない。その場合だけ外す。
const backends: Bun.WebView.Backend[] = [
  { type: 'chrome', argv: [language] },
  { type: 'chrome', argv: [language, '--no-sandbox', '--disable-dev-shm-usage'] },
]

type LogEntry = { entry: { source: string; level: string; text: string } }

/** openScreen は Chrome で画面を開く。描けない環境では、待たせずに理由を述べて失敗する。 */
export async function openScreen(): Promise<Screen> {
  const failures: string[] = []
  for (const backend of backends) {
    try {
      const view = new Bun.WebView({ width: 1280, height: 900, backend })
      await Promise.race([
        view.navigate('about:blank'),
        Bun.sleep(20_000).then(() => {
          throw new Error('no answer within 20 seconds')
        }),
      ])
      const screen = new Screen(view)
      await screen.watchViolations()
      return screen
    } catch (error) {
      failures.push(String(error))
    }
  }
  throw new Error(
    `Chrome could not be started; run outside the sandbox with Chrome installed:\n${failures.join('\n')}`,
  )
}

export class Screen {
  /** 画面が Content Security Policy に違反した記録である。 */
  readonly violations: string[] = []
  private marks = 0

  constructor(readonly view: Bun.WebView) {}

  async watchViolations() {
    this.view.addEventListener('Log.entryAdded', (event) => {
      const { entry } = (event as MessageEvent<LogEntry>).data
      if (entry.text.includes('Content Security Policy')) this.violations.push(entry.text)
    })
    await this.view.cdp('Log.enable')
  }

  async open(url: string) {
    await this.view.navigate(url)
  }

  path(): Promise<string> {
    return this.view.evaluate<string>('location.pathname')
  }

  /** see は、見出しか本文に文言が現れるまで待つ。 */
  async see(...texts: string[]) {
    for (const text of texts)
      await this.until(`document.body.innerText.includes(${JSON.stringify(text)})`, `“${text}”`)
  }

  async heading(text: string) {
    await this.until(
      `document.querySelector('h1')?.textContent === ${JSON.stringify(text)}`,
      `the heading “${text}”`,
    )
  }

  /** press は、名前が一致するボタンかリンクを押す。within を渡すと、その文言を含む枠の中から選ぶ。 */
  async press(name: string, within?: string) {
    await this.click(control(name, within), `the button “${name}”`)
  }

  /** check は、名前が一致するチェックボックスかラジオボタンを選ぶ。 */
  async check(name: string, within?: string) {
    const found = `${scope(within)}.flatMap((area) => [...area.querySelectorAll('label')])
      .find((label) => label.innerText.split('\\n').includes(${JSON.stringify(name)}))`
    await this.click(found, `the choice “${name}”`)
  }

  /** fill は、ラベルの入力欄を値で置き換える。 */
  async fill(label: string, value: string) {
    const selector = await this.click(labelled(label), `the field “${label}”`)
    await this.view.evaluate(`document.querySelector(${JSON.stringify(selector)}).select()`)
    await this.view.type(value)
    await this.view.evaluate(`document.activeElement.blur()`)
  }

  async value(label: string): Promise<string> {
    const selector = await this.mark(labelled(label), `the field “${label}”`)
    return this.view.evaluate<string>(`document.querySelector(${JSON.stringify(selector)}).value`)
  }

  /** choose は、ラベルの選択欄から名前で選ぶ。 */
  async choose(label: string, option: string) {
    await this.click(labelled(label), `the selection “${label}”`)
    const found = `[...document.querySelectorAll('[role=option]')]
      .find((item) => item.textContent === ${JSON.stringify(option)})`
    await this.click(found, `the option “${option}”`)
  }

  private async click(expression: string, what: string): Promise<string> {
    const selector = await this.mark(expression, what)
    await this.view.click(selector, { timeout: waitTimeout }).catch((error) => {
      throw new Error(`could not press ${what} at ${this.view.url}: ${error}`)
    })
    return selector
  }

  private async mark(expression: string, what: string): Promise<string> {
    this.marks += 1
    const id = String(this.marks)
    await this.until(
      `(() => {
        const found = ${expression}
        found?.setAttribute('data-e2e', '${id}')
        // 画面の外や固定したヘッダーの下にある要素は押せない。
        found?.scrollIntoView({ block: 'center' })
        return Boolean(found)
      })()`,
      what,
    )
    return `[data-e2e="${id}"]`
  }

  private async until(expression: string, what: string) {
    const deadline = Date.now() + waitTimeout
    for (;;) {
      // 遷移の途中では評価が破棄済みの文書に当たって失敗し得るので、期限まで繰り返す。
      if (await this.view.evaluate<boolean>(expression).catch(() => false)) return
      if (Date.now() > deadline) {
        const text = await this.view.evaluate<string>('document.body.innerText').catch(String)
        throw new Error(
          `timed out waiting for ${what} at ${this.view.url}:\n${text.slice(0, 2000)}`,
        )
      }
      await Bun.sleep(pollInterval)
    }
  }
}

const visible = '(node) => node.checkVisibility()'

/** scope は、文言を含む枠のうち最も内側のものを返す式である。 */
const scope = (within?: string) =>
  within === undefined
    ? `[document.querySelector('[role=dialog], dialog[open]') ?? document]`
    : `[...document.querySelectorAll('section, tr, .item, [data-item]')].filter((area) =>
        area.innerText.includes(${JSON.stringify(within)})).slice(-1)`

const control = (name: string, within?: string) =>
  `${scope(within)}.flatMap((area) => [...area.querySelectorAll('button, a, summary')])
    .filter(${visible}).find((node) => node.textContent.trim() === ${JSON.stringify(name)} && !node.disabled)`

const labelled = (label: string) =>
  `[...document.querySelectorAll('label')].filter(${visible})
    .find((node) => (node.querySelector('span') ?? node).textContent === ${JSON.stringify(label)})?.control`
