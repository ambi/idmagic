import type { Locale } from '../../lib/i18n'
import names from './eventNames.json'

const namesByType = {
  ja: new Map(Object.entries(names.ja).map(([type, name]) => [type.toLowerCase(), name])),
  en: new Map(Object.entries(names.en).map(([type, name]) => [type.toLowerCase(), name])),
}

export function friendlyEventName(type: string, locale: Locale): string {
  return namesByType[locale].get(type.toLowerCase()) ?? type
}
