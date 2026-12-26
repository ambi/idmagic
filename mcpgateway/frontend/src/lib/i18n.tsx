import { createContext, type ReactNode, useContext, useEffect, useState } from 'react'

const storageKey = 'mcp-gateway-locale'

/** Translate は、英語と日本語の文言から表示言語のものを選ぶ。 */
export type Translate = (en: string, ja: string) => string

type LocaleValue = { japanese: boolean; t: Translate; switchLocale: () => void }

const LocaleContext = createContext<LocaleValue | undefined>(undefined)

export function LocaleProvider({ children }: { children: ReactNode }) {
  const [japanese, setJapanese] = useState(() =>
    (localStorage.getItem(storageKey) ?? navigator.language).toLowerCase().startsWith('ja'),
  )
  useEffect(() => {
    document.documentElement.lang = japanese ? 'ja' : 'en'
  }, [japanese])
  const switchLocale = () => {
    localStorage.setItem(storageKey, japanese ? 'en' : 'ja')
    setJapanese(!japanese)
  }
  const t: Translate = (en, ja) => (japanese ? ja : en)
  return <LocaleContext value={{ japanese, t, switchLocale }}>{children}</LocaleContext>
}

export function useLocale(): LocaleValue {
  const value = useContext(LocaleContext)
  if (!value) throw new Error('LocaleProvider is missing')
  return value
}
