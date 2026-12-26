// UX-LOCALE (docs/modules/system/): idmagic は ja/en のみをサポート対象とする。
export const SUPPORTED_LOCALES = ['ja', 'en'] as const

export type Locale = (typeof SUPPORTED_LOCALES)[number]

// FallbackLocale (glossary): 未対応 locale・辞書 key 欠落時に用いる既定 locale。
export const FALLBACK_LOCALE: Locale = 'en'

// VITE_DEFAULT_LOCALE はビルド時にアプリケーション起動設定として注入される。
// 対応外・未設定の値をそのまま利用者へ露出せず、製品既定の英語へ戻す。
export function configuredDefaultLocale(value = import.meta.env.VITE_DEFAULT_LOCALE): Locale {
  return parseLocaleTag(value) ?? FALLBACK_LOCALE
}

export function isSupportedLocale(value: string | null | undefined): value is Locale {
  return value != null && (SUPPORTED_LOCALES as readonly string[]).includes(value)
}

// parseLocaleTag は BCP47 言語タグ ("en-US" など) から対応 primary language を取り出す。
export function parseLocaleTag(tag: string | null | undefined): Locale | undefined {
  if (!tag) return undefined
  const primary = tag.split('-')[0]?.toLowerCase()
  return isSupportedLocale(primary) ? primary : undefined
}

// 言語の切り替えでは、各言語をその言語自身の名称で示す。今の表示言語を読めない利用者も
// 自分の言語を見つけられるよう、表示言語の辞書では翻訳しない。
export const LOCALE_NATIVE_NAMES: Record<Locale, string> = {
  ja: '日本語',
  en: 'English',
}
