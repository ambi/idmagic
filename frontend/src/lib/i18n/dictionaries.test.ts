import { describe, expect, it } from 'bun:test'
import { resolve } from 'node:path'
import { untranslatedKeys } from './dictionary'
import { SUPPORTED_LOCALES } from './locale'

const sourceRoot = resolve(import.meta.dirname, '../..')

type Dictionary = Parameters<typeof untranslatedKeys>[0]

function isDictionary(value: unknown): value is Dictionary {
  return (
    typeof value === 'object' &&
    value !== null &&
    SUPPORTED_LOCALES.every((locale) => locale in value)
  )
}

type LoadedDictionary = { file: string; name: string; dictionary: Dictionary }

async function loadDictionaries(): Promise<{
  files: string[]
  dictionaries: LoadedDictionary[]
}> {
  const files = await Array.fromAsync(new Bun.Glob('**/*.i18n.ts').scan({ cwd: sourceRoot }))
  const dictionaries: LoadedDictionary[] = []
  for (const file of files) {
    const exports: Record<string, unknown> = await import(resolve(sourceRoot, file))
    for (const [name, dictionary] of Object.entries(exports)) {
      if (isDictionary(dictionary)) dictionaries.push({ file, name, dictionary })
    }
  }
  return { files, dictionaries }
}

// 和字は平仮名、片仮名、漢字と長音符である。句読点や括弧の全角の約物は含めない。
// 約物の前後には空白を置かないので、英数字との間の空白を求める相手から外す。
const kana = String.raw`[\p{sc=Hiragana}\p{sc=Katakana}\p{sc=Han}ー]`

// 日本語の UI 文言の表記の規則のうち、文字の並びだけで判定できるもの。
// 規則の全体と、機械で判定しない言い回しの規則は UI 設計の「文言」の節が定める。
const jaWordingRules: { rule: string; pattern: RegExp }[] = [
  { rule: '丸括弧は全角（）にする', pattern: /[()]/ },
  {
    rule: '和字に続く疑問符、感嘆符、コロンは全角にする',
    pattern: new RegExp(`${kana}[?!:]`, 'u'),
  },
  // 英数字に続くコロンも、和文や変数が続くなら全角にする。設定値のような半角の並びは残す。
  { rule: '和文が続くコロンは全角にする', pattern: new RegExp(`: (${kana}|\\{)`, 'u') },
  {
    rule: '英数字と和字の間に半角スペースを置く',
    pattern: new RegExp(`[A-Za-z0-9{}]${kana}|${kana}[A-Za-z0-9{}]`, 'u'),
  },
  { rule: '三点リーダーは … 一字にする', pattern: /\.\.\./ },
  {
    rule: '長音を付ける（サーバー、プロバイダー、コネクター）',
    pattern: /(サーバ|プロバイダ|コネクタ|パラメータ|ユーザ|ブラウザ|フィルタ)(?!ー)/,
  },
  { rule: '「取消」ではなく「キャンセル」か「取り消し」にする', pattern: /取消/ },
  { rule: '「割当」ではなく「割り当て」にする', pattern: /割当/ },
  { rule: '失敗は「できませんでした」で書く', pattern: /に失敗しました/ },
  { rule: '処理中は「〜中…」で書く', pattern: /ています…/ },
  { rule: '疑問文は「？」で終える', pattern: /ますか[。]|ますか$/ },
  {
    rule: '確認の実行ボタンは「確定」「〜を確定」ではなく操作の名前にする',
    pattern: /^([^。]+を)?確定$/,
  },
  { rule: '文が続く「？」「！」の後には全角スペースを置く', pattern: /[？！](?![　」）]|$)/ },
]

const enWordingRules: { rule: string; pattern: RegExp }[] = [
  { rule: 'Use a single … for an ellipsis', pattern: /\.\.\./ },
  {
    rule: "Write failures as Couldn't …",
    pattern: /\b(Failed to|failed to|Unable to|unable to|Could not|could not)\b/,
  },
  {
    rule: 'Name the action on a confirm button instead of Confirm …',
    pattern:
      /^Confirm( (deletion|delete|disable|enable|apply|kill|revocation|revoke|removal|remove|changes))?$/,
  },
]

const wordingRules = { ja: jaWordingRules, en: enWordingRules } as const

describe('every *.i18n.ts dictionary', () => {
  // defineDictionary は ja の欠けた訳を en で埋めて画面に出すので、漏れは型エラーにも画面の
  // 空白にもならない。ここで全辞書の欠落を集め、漏れを CI で止める。
  it('translates every ja key without falling back to en', async () => {
    const { files, dictionaries } = await loadDictionaries()
    const filesWithDictionary = new Set(dictionaries.map(({ file }) => file))
    const untranslated = dictionaries.flatMap(({ file, name, dictionary }) =>
      untranslatedKeys(dictionary).map((key) => `${file}#${name}.${key}`),
    )

    expect(files.length).toBeGreaterThan(0)
    expect(files.filter((file) => !filesWithDictionary.has(file))).toEqual([])
    expect(untranslated).toEqual([])
  })

  //spec:covers REQ-SYSTEM-010: 選んだ表示言語で表示する全辞書の文言が、言語ごとに同じ表記の規則で書かれている。
  // 画面ごとに書き手が表記を選ぶと、新しい画面を足すたびに揺れが戻るため、全辞書を CI で検査する。
  it('writes every ja and en value with the wording rules', async () => {
    const { dictionaries } = await loadDictionaries()
    const violations = dictionaries.flatMap(({ file, name, dictionary }) =>
      SUPPORTED_LOCALES.flatMap((locale) =>
        Object.entries(dictionary[locale]).flatMap(([key, value]) =>
          wordingRules[locale]
            .filter(({ pattern }) => pattern.test(value))
            .map(({ rule }) => `${file}#${name}.${locale}.${key}: ${rule}: ${value}`),
        ),
      ),
    )

    expect(violations).toEqual([])
  })
})
