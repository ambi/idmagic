// 実キーの走査と、その結果を読む前の待ち合わせ。
//
// キーの送り方には条件がある。`press("Tab")` と `press("Enter")` は WebKit の編集コマンドへ
// 写像されるので、ボタンの上では何も起きず、Tab ではフォーカスが 1 つも動かない。生の文字
// (`"\t"` と `" "`) は raw keyDown/keyUp へ落ちるため、実際の走査と活性化になる。
//
// 結果は時間ではなく、ページの状態で待つ。Base UI のフォーカストラップは、ポップアップの前後に
// 置いたガードで Tab を受け、次のアニメーションフレームで焦点を内側へ戻す。固定の数十ミリ秒を
// 待って読むと、負荷の高い CI ではガードに居る瞬間を読む。フレームを待てば、負荷によらず戻した
// 後を読める。

export const TAB = '\t'
export const ACTIVATE = ' '

// 条件が成り立たないと判定するまでの上限。成り立てばすぐに進むので、待ち時間にはならない。
const CONDITION_LIMIT_MS = 10_000

/**
 * ページで 2 フレーム進むのを待つ。1 フレーム目で、キー入力の後に予約されたフレームの処理
 * (フォーカスガードの戻しなど) が走り、2 フレーム目で、その結果の描画が終わる。
 */
export async function settleFrames(view: Bun.WebView): Promise<void> {
  const settled = await view.evaluate(`new Promise((resolve) => {
    const timer = setTimeout(() => resolve(false), ${CONDITION_LIMIT_MS})
    requestAnimationFrame(() => requestAnimationFrame(() => { clearTimeout(timer); resolve(true) }))
  })`)
  if (settled !== true) throw new Error('ページのアニメーションフレームが進まなかった')
}

/** Tab を 1 回押し、走査の結果が落ち着くまで待つ。 */
export async function pressTab(view: Bun.WebView): Promise<void> {
  await view.press(TAB)
  await settleFrames(view)
}

/**
 * `condition` (ページで評価する JavaScript の式) が成り立つまで、フレームごとに確かめる。
 * 成り立たないまま上限を過ぎたら、`what` を添えて失敗する。
 */
export async function waitForCondition(
  view: Bun.WebView,
  condition: string,
  what: string,
): Promise<void> {
  const met = await view.evaluate(`new Promise((resolve) => {
    const deadline = performance.now() + ${CONDITION_LIMIT_MS}
    const check = () => {
      if (Boolean(${condition})) return resolve(true)
      if (performance.now() >= deadline) return resolve(false)
      requestAnimationFrame(check)
    }
    check()
  })`)
  if (met !== true)
    throw new Error(`${what} が ${CONDITION_LIMIT_MS / 1000} 秒以内に成り立たなかった`)
}

/**
 * 有限の CSS 遷移とアニメーションが終わるまで待つ。無限に繰り返すもの (読み込み中の表示など)
 * は終わらないので含めない。フォーカスリングの遷移の途中を読まないために使う。
 * ページで評価する async 関数の本体に埋め込む式である。
 */
export const SETTLE_ANIMATIONS = `async (elements) => {
  await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)))
  const running = elements.flatMap((el) => el.getAnimations())
    .filter((animation) => animation.effect?.getComputedTiming().endTime !== Infinity)
  await Promise.all(running.map((animation) => animation.finished.catch(() => undefined)))
}`
