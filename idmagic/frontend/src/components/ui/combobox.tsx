'use client'

import { Combobox as ComboboxPrimitive } from '@base-ui/react/combobox'
import { IconCheck, IconChevronDown, IconX } from '@tabler/icons-react'
import { useEffect, useRef, useState } from 'react'

import { cn } from '@/lib/utils'
import { commonDictionary } from '../../lib/i18n/common.i18n'
import { useDictionary } from '../../lib/i18n'
import { useAdminThemeProps } from '../AdminTheme'

export type ComboboxOption = { value: string; label: string }

type SearchableSelectProps = {
  value: string
  onValueChange: (value: string) => void
  options: ComboboxOption[]
  placeholder?: string
  emptyMessage?: string
  className?: string
  id?: string
  disabled?: boolean
  'aria-label'?: string
}

// 大量の選択肢（グループ・ユーザー等）から1件を検索して選ぶための薄いラッパー。
// 素の <select>/Select は選択肢数が多いと一覧を目視で探すしかなく破綻するため、
// 入力による絞り込みができる Base UI combobox を使う。
function SearchableSelect({
  value,
  onValueChange,
  options,
  placeholder,
  emptyMessage,
  className,
  id,
  disabled,
  'aria-label': ariaLabel,
}: SearchableSelectProps) {
  const theme = useAdminThemeProps()
  const t = useDictionary(commonDictionary)
  const resolvedPlaceholder = placeholder ?? t.searchPlaceholder
  const selected = options.find((option) => option.value === value) ?? null
  return (
    <ComboboxPrimitive.Root
      items={options}
      value={selected}
      onValueChange={(next) => onValueChange((next as ComboboxOption | null)?.value ?? '')}
      disabled={disabled}
    >
      <ComboboxPrimitive.InputGroup
        data-slot="searchable-select"
        className={cn(
          'flex h-9 w-full items-center gap-1 rounded-md border border-input bg-transparent pr-1.5 pl-2.5 text-sm shadow-xs transition-[color,box-shadow] focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/50 dark:bg-input/30',
          className,
        )}
      >
        <ComboboxPrimitive.Input
          id={id}
          placeholder={resolvedPlaceholder}
          aria-label={ariaLabel ?? resolvedPlaceholder}
          className="h-full w-full border-0 bg-transparent text-sm outline-none placeholder:text-muted-foreground"
        />
        <ComboboxPrimitive.Clear
          className="flex size-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:text-foreground"
          aria-label={t.clearSelection}
        >
          <IconX className="size-3.5" aria-hidden="true" />
        </ComboboxPrimitive.Clear>
        <ComboboxPrimitive.Trigger
          className="flex size-6 shrink-0 items-center justify-center text-muted-foreground"
          aria-label={resolvedPlaceholder}
        >
          <IconChevronDown className="size-4" aria-hidden="true" />
        </ComboboxPrimitive.Trigger>
      </ComboboxPrimitive.InputGroup>

      <ComboboxPrimitive.Portal {...theme}>
        <ComboboxPrimitive.Positioner className="z-50 outline-none" sideOffset={4}>
          <ComboboxPrimitive.Popup className="max-h-(--available-height) w-(--anchor-width) min-w-48 overflow-y-auto rounded-md bg-popover text-popover-foreground shadow-sm ring-1 ring-foreground/10 outline-none">
            <ComboboxPrimitive.Empty className="px-3 py-2 text-xs text-muted-foreground">
              {emptyMessage ?? t.noSearchResults}
            </ComboboxPrimitive.Empty>
            <ComboboxPrimitive.List className="p-1">
              {(item: ComboboxOption) => (
                <ComboboxPrimitive.Item
                  key={item.value}
                  value={item}
                  className="relative flex w-full cursor-default items-center gap-2 rounded-sm py-1.5 pr-8 pl-2 text-sm outline-hidden select-none data-highlighted:bg-accent data-highlighted:text-accent-foreground"
                >
                  {item.label}
                  <ComboboxPrimitive.ItemIndicator className="absolute right-2 flex size-4 items-center justify-center">
                    <IconCheck className="size-4" aria-hidden="true" />
                  </ComboboxPrimitive.ItemIndicator>
                </ComboboxPrimitive.Item>
              )}
            </ComboboxPrimitive.List>
          </ComboboxPrimitive.Popup>
        </ComboboxPrimitive.Positioner>
      </ComboboxPrimitive.Portal>
    </ComboboxPrimitive.Root>
  )
}

export type SearchSelectOption = ComboboxOption

// REMOTE_SEARCH_LIMIT は、サーバー検索の候補を一度に示す件数である (REQ-FRONTEND-007)。
export const REMOTE_SEARCH_LIMIT = 20

// 利用者が語を入力または消去したときだけ検索の語を変える。項目の選択で入力欄に名前が入っても検索し直さない。
const QUERY_EDIT_REASONS = new Set<string>(['input-change', 'input-clear', 'clear-press'])

type RemoteSearchSelectProps = Omit<SearchableSelectProps, 'options' | 'onValueChange'> & {
  // selectedOption は選択済みの値の表示名である。候補に現れなくても表示を保つ。
  selectedOption?: SearchSelectOption
  onValueChange: (value: string, option: SearchSelectOption | null) => void
  // search は前後の空白を除いた語で、テナント全体から最大 limit 件の候補を返す。
  search: (query: string, limit: number) => Promise<SearchSelectOption[]>
  debounceMs?: number
}

type SearchState =
  | { status: 'idle' | 'loading'; options: SearchSelectOption[] }
  | { status: 'loaded'; options: SearchSelectOption[] }
  | { status: 'failed'; options: SearchSelectOption[] }

// RemoteSearchSelect は、ユーザーやグループのように手元に全件を持てない対象を、入力した語で
// サーバーに問い合わせて選ぶ。手元での絞り込みはせず、最後の語に対する応答だけを候補にする。
function RemoteSearchSelect({
  value,
  selectedOption,
  onValueChange,
  search,
  debounceMs = 250,
  placeholder,
  emptyMessage,
  className,
  id,
  disabled,
  'aria-label': ariaLabel,
}: RemoteSearchSelectProps) {
  const theme = useAdminThemeProps()
  const t = useDictionary(commonDictionary)
  const resolvedPlaceholder = placeholder ?? t.searchPlaceholder
  const [open, setOpen] = useState(false)
  const [query, setQuery] = useState('')
  const [state, setState] = useState<SearchState>({ status: 'idle', options: [] })
  const latestRequest = useRef(0)
  const searchRef = useRef(search)
  searchRef.current = search

  useEffect(() => {
    if (!open) return
    const request = ++latestRequest.current
    setState((current) => ({ status: 'loading', options: current.options }))
    const timer = setTimeout(() => {
      searchRef.current(query.trim(), REMOTE_SEARCH_LIMIT).then(
        (options) => {
          if (request === latestRequest.current) setState({ status: 'loaded', options })
        },
        () => {
          if (request === latestRequest.current) setState({ status: 'failed', options: [] })
        },
      )
    }, debounceMs)
    return () => clearTimeout(timer)
  }, [open, query, debounceMs])

  const selected =
    state.options.find((option) => option.value === value) ??
    (selectedOption?.value === value ? selectedOption : null)

  return (
    <ComboboxPrimitive.Root
      items={state.options}
      filter={null}
      value={value ? selected : null}
      onValueChange={(next) => {
        const option = (next as SearchSelectOption | null) ?? null
        onValueChange(option?.value ?? '', option)
      }}
      onOpenChange={setOpen}
      onInputValueChange={(next, details) => {
        if (QUERY_EDIT_REASONS.has(details.reason)) setQuery(next)
      }}
      disabled={disabled}
    >
      <ComboboxPrimitive.InputGroup
        data-slot="searchable-select"
        className={cn(
          'flex h-9 w-full items-center gap-1 rounded-md border border-input bg-transparent pr-1.5 pl-2.5 text-sm shadow-xs transition-[color,box-shadow] focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/50 dark:bg-input/30',
          className,
        )}
      >
        <ComboboxPrimitive.Input
          id={id}
          placeholder={resolvedPlaceholder}
          // id で画面のラベルと結ぶときは、そのラベルを名前にする。
          aria-label={ariaLabel ?? (id ? undefined : resolvedPlaceholder)}
          className="h-full w-full border-0 bg-transparent text-sm outline-none placeholder:text-muted-foreground"
        />
        <ComboboxPrimitive.Clear
          className="flex size-6 shrink-0 items-center justify-center rounded text-muted-foreground hover:text-foreground"
          aria-label={t.clearSelection}
        >
          <IconX className="size-3.5" aria-hidden="true" />
        </ComboboxPrimitive.Clear>
        <ComboboxPrimitive.Trigger
          className="flex size-6 shrink-0 items-center justify-center text-muted-foreground"
          aria-label={resolvedPlaceholder}
        >
          <IconChevronDown className="size-4" aria-hidden="true" />
        </ComboboxPrimitive.Trigger>
      </ComboboxPrimitive.InputGroup>

      <ComboboxPrimitive.Portal {...theme}>
        <ComboboxPrimitive.Positioner className="z-50 outline-none" sideOffset={4}>
          <ComboboxPrimitive.Popup className="max-h-(--available-height) w-(--anchor-width) min-w-48 overflow-y-auto rounded-md bg-popover text-popover-foreground shadow-sm ring-1 ring-foreground/10 outline-none">
            <RemoteSearchStatus state={state} emptyMessage={emptyMessage} />
            <ComboboxPrimitive.List className="p-1">
              {(item: SearchSelectOption) => (
                <ComboboxPrimitive.Item
                  key={item.value}
                  value={item}
                  className="relative flex w-full cursor-default items-center gap-2 rounded-sm py-1.5 pr-8 pl-2 text-sm outline-hidden select-none data-highlighted:bg-accent data-highlighted:text-accent-foreground"
                >
                  {item.label}
                  <ComboboxPrimitive.ItemIndicator className="absolute right-2 flex size-4 items-center justify-center">
                    <IconCheck className="size-4" aria-hidden="true" />
                  </ComboboxPrimitive.ItemIndicator>
                </ComboboxPrimitive.Item>
              )}
            </ComboboxPrimitive.List>
            {state.status === 'loaded' && state.options.length >= REMOTE_SEARCH_LIMIT ? (
              <p className="border-t px-3 py-2 text-xs text-muted-foreground">
                {t.refineSearchHint}
              </p>
            ) : null}
          </ComboboxPrimitive.Popup>
        </ComboboxPrimitive.Positioner>
      </ComboboxPrimitive.Portal>
    </ComboboxPrimitive.Root>
  )
}

function RemoteSearchStatus({
  state,
  emptyMessage,
}: {
  state: SearchState
  emptyMessage?: string
}) {
  const t = useDictionary(commonDictionary)
  if (state.status === 'failed') {
    return (
      <p role="alert" className="px-3 py-2 text-xs text-destructive">
        {t.searchFailed}
      </p>
    )
  }
  if (state.status === 'loading' && state.options.length === 0) {
    return <p className="px-3 py-2 text-xs text-muted-foreground">{t.searchingCandidates}</p>
  }
  if (state.status === 'loaded' && state.options.length === 0) {
    return (
      <p className="px-3 py-2 text-xs text-muted-foreground">{emptyMessage ?? t.noSearchResults}</p>
    )
  }
  return null
}

export { RemoteSearchSelect, SearchableSelect }
