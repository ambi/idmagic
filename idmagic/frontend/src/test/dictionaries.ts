import { resolve } from 'node:path'
import type { untranslatedKeys } from '../lib/i18n/dictionary'
import { SUPPORTED_LOCALES } from '../lib/i18n/locale'

const sourceRoot = resolve(import.meta.dirname, '..')

export type Dictionary = Parameters<typeof untranslatedKeys>[0]

export type LoadedDictionary = { file: string; name: string; dictionary: Dictionary }

function isDictionary(value: unknown): value is Dictionary {
  return (
    typeof value === 'object' &&
    value !== null &&
    SUPPORTED_LOCALES.every((locale) => locale in value)
  )
}

// src の全 *.i18n.ts を読み、辞書の形をした export をすべて返す。files は辞書を持たない
// i18n ファイルを見つけるために、読んだファイルの一覧も返す。
export async function loadDictionaries(): Promise<{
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
