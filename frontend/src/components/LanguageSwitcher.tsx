import { IconChevronDown, IconWorld } from '@tabler/icons-react'
import { commonDictionary } from '../lib/i18n/common.i18n'
import {
  isSupportedLocale,
  LOCALE_NATIVE_NAMES,
  SUPPORTED_LOCALES,
  useDictionary,
  useLocale,
} from '../lib/i18n'
import { cn } from '../lib/utils'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuTrigger,
} from './ui/dropdown-menu'

// LanguageSwitcher は DisplayLanguage を明示的に切り替える chrome 部品 (UX-LOCALE)。
// 言語が増えてもヘッダーのボタンを増やさないよう、一つのトリガーから開くメニューに候補を並べる
// (docs/design/application/user-interface.md の言語の切り替え)。
// 選択は useLocale 経由で即時反映し、以後の起動では保存済み設定として優先される。
export function LanguageSwitcher({ className }: { className?: string }) {
  const { locale, setLocale } = useLocale()
  const t = useDictionary(commonDictionary)
  const current = LOCALE_NATIVE_NAMES[locale]

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        aria-label={`${t.languageSwitcherLabel}: ${current}`}
        className={cn(
          'flex h-9 items-center gap-1.5 rounded-md px-2 text-xs font-medium text-slate-600 transition-colors hover:bg-slate-100 hover:text-slate-950 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-blue-600/30 data-popup-open:bg-slate-100',
          className,
        )}
      >
        <IconWorld size={18} stroke={1.8} aria-hidden="true" />
        <span className="hidden sm:inline" lang={locale}>
          {current}
        </span>
        <IconChevronDown size={14} className="hidden text-slate-400 sm:block" aria-hidden="true" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-auto min-w-40">
        <DropdownMenuRadioGroup
          value={locale}
          onValueChange={(value: unknown) => {
            if (typeof value === 'string' && isSupportedLocale(value)) setLocale(value)
          }}
        >
          {SUPPORTED_LOCALES.map((option) => (
            <DropdownMenuRadioItem key={option} value={option} lang={option} closeOnClick>
              {LOCALE_NATIVE_NAMES[option]}
            </DropdownMenuRadioItem>
          ))}
        </DropdownMenuRadioGroup>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
