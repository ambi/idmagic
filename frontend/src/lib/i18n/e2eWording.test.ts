import { describe, expect, it } from 'bun:test'
import { resolve } from 'node:path'
import { loadDictionaries } from '../../test/dictionaries'
import { SUPPORTED_LOCALES } from './locale'

const testsRoot = resolve(import.meta.dirname, '../../../tests')

// pattern は値の正規表現を一度だけ作って持つ。リテラルごとに全項目の正規表現を作り直すと、
// 並列で動く検査の中でテストが制限時間を超える。
type Entry = { ref: string; value: string; pattern: RegExp | undefined }

// 一重引用符と二重引用符の文字列リテラルを行ごとに取り出す。ブラウザーで評価する
// テンプレートリテラルの中の引用符も対象にし、辞書の値は ${JSON.stringify(...)} で埋めさせる。
const literalPattern = /'((?:[^'\\\n]|\\.)*)'|"((?:[^"\\\n]|\\.)*)"/g

// 入力欄へ入れる値はテストデータなので、入力の補助を呼ぶ行は比べない。外部サービスの応答を
// 模した値のように、画面の文言と同じ綴りのデータは、行に `e2e-wording: data` と理由を書く。
const skippedLine =
  /^\s*(import|export \{|\} from|\/\/)|\b(setInputValue|setSelectValue|setCheckboxValue)\(|e2e-wording: data/

function literals(source: string): { line: number; content: string; text: string }[] {
  return source.split('\n').flatMap((content, index) => {
    if (skippedLine.test(content)) return []
    return [...content.matchAll(literalPattern)].map((match) => ({
      line: index + 1,
      content,
      text: (match[1] ?? match[2] ?? '').replace(/\\(.)/g, '$1'),
    }))
  })
}

const placeholder = /\{[A-Za-z]+\}/g
const hasPlaceholder = /\{[A-Za-z]+\}/

function escapeRegExp(text: string): string {
  return text.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
}

// プレースホルダーを持つ値は、埋めた後の文字列と一致する正規表現にする。
// 固定部分が短い値（"{count} 件" など）はテストデータと偶然一致するので比べない。
function templatePattern(value: string): RegExp | undefined {
  const fixed = value.replace(placeholder, '')
  if (fixed.trim().length < 8) return undefined
  const source = value.split(placeholder).map(escapeRegExp).join('.+')
  return new RegExp(`^${source}$`)
}

// 辞書の値の一部だけを待つ呼び出しも、文言を変えると壊れる。短い断片や空白のない識別子は
// テストデータ（スコープ、設定値）と偶然重なるので、画面の文言を待つか押す呼び出しの引数で、
// この長さ以上の断片だけを数える。
const minimumFragmentLength = 12

// 小文字の識別子（API の状態値、ドメイン）、URL、大文字だけの記号（HTTP メソッド）は、
// 辞書の値と同じ綴りでもテストデータとして使うので比べない。辞書の値を埋める .replace の
// プレースホルダー名も比べない。
const dataLike = /^([a-z][a-z0-9_.:/-]*|[A-Z0-9_]+|\w+:\/\/\S*|\{[A-Za-z]+\})$/
const textHelperCall =
  /\b(waitForText|waitForAnyText|waitForNoText|hasText|click\w*ByText|clickButtonByAnyText|selectDropdownOption)\(/

function findWording(text: string, line: string, entries: Entry[]): Entry | undefined {
  if (!/\p{L}/u.test(text) || dataLike.test(text)) return undefined
  const fragment =
    text.length >= minimumFragmentLength && /\s|[^ -~]/.test(text) && textHelperCall.test(line)
  return (
    entries.find(({ value }) => value === text) ??
    entries.find(({ pattern }) => pattern?.test(text)) ??
    (fragment
      ? entries.find(({ value }) => !hasPlaceholder.test(value) && value.includes(text))
      : undefined)
  )
}

describe('screen specs', () => {
  // E2E が画面の文言を直書きすると、辞書の文言を変えるたびに E2E だけが壊れ、全件を
  // ブラウザーで流すまで見つからない。辞書の値と同じ文字列は辞書から参照させる。
  it('take screen wording from the dictionaries instead of string literals', async () => {
    const { dictionaries } = await loadDictionaries()
    const entries: Entry[] = dictionaries.flatMap(({ file, name, dictionary }) =>
      SUPPORTED_LOCALES.flatMap((locale) =>
        Object.entries(dictionary[locale])
          .filter(([, value]) => value.trim().length >= 2)
          .map(([key, value]) => ({
            ref: `${file}#${name}.${locale}.${key}`,
            value,
            pattern: templatePattern(value),
          })),
      ),
    )
    const files = await Array.fromAsync(
      new Bun.Glob('{e2e,scenarios,support}/**/*.ts').scan({ cwd: testsRoot }),
    )
    const violations: string[] = []
    for (const file of files.sort()) {
      const source = await Bun.file(resolve(testsRoot, file)).text()
      for (const { line, content, text } of literals(source)) {
        const entry = findWording(text, content, entries)
        if (entry) violations.push(`tests/${file}:${line}: ${JSON.stringify(text)} = ${entry.ref}`)
      }
    }

    expect(files.length).toBeGreaterThan(0)
    expect(violations).toEqual([])
  })
})
