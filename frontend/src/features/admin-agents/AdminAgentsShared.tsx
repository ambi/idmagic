import { useState } from 'react'
import { searchAdminUserOptions } from '../../api/admin'
import { RemoteSearchSelect, type SearchSelectOption } from '../../components/ui/combobox'
import { useDictionary } from '../../lib/i18n'
import type { AdminAgent } from '../../types'
import { adminAgentsDictionary, type AdminAgentsDictionary } from './AdminAgentsPage.i18n'

const STATUS_STYLES: Record<AdminAgent['status'], string> = {
  active: 'bg-emerald-100 text-emerald-700',
  disabled: 'bg-slate-200 text-slate-600',
  killed: 'bg-rose-100 text-rose-700',
}

// OwnerSelect は所有者を利用者名でテナント全体から検索して選ばせる (REQ-FRONTEND-007)。
// 名前の分からない現在の所有者も、別の値に見せず ID のまま表示する。
export function OwnerSelect({
  id,
  value,
  onChange,
  ownerName,
  emptyLabel,
  disabled,
}: {
  id: string
  value?: string
  onChange?: (value: string) => void
  // 現在の所有者の名前。検索の候補に現れなくても表示を保つ。
  ownerName?: string
  // 空の値の意味（既定の所有者など）。値を消すと空に戻る。
  emptyLabel?: string
  disabled?: boolean
}) {
  const [chosen, setChosen] = useState<SearchSelectOption | null>(null)
  const selected =
    value && chosen?.value === value
      ? chosen
      : value
        ? { value, label: ownerName || value }
        : undefined
  return (
    <RemoteSearchSelect
      id={id}
      value={value ?? ''}
      selectedOption={selected}
      onValueChange={(next, option) => {
        setChosen(option)
        onChange?.(next)
      }}
      search={searchAdminUserOptions}
      placeholder={emptyLabel}
      disabled={disabled}
    />
  )
}

export function kindLabel(kind: AdminAgent['kind'], t: AdminAgentsDictionary) {
  return kind === 'autonomous' ? t.kindAutonomous : t.kindSupervised
}

function statusLabel(status: AdminAgent['status'], t: AdminAgentsDictionary) {
  return { active: t.statusActive, disabled: t.statusDisabled, killed: t.statusKilled }[status]
}

export function StatusBadge({ status }: { status: AdminAgent['status'] }) {
  const t = useDictionary(adminAgentsDictionary)
  return (
    <span
      className={`inline-flex items-center rounded-full px-2 py-0.5 text-xs font-semibold ${STATUS_STYLES[status]}`}
    >
      {statusLabel(status, t)}
    </span>
  )
}

export function optionalValue(value: FormDataEntryValue | null) {
  const normalized = String(value ?? '').trim()
  return normalized || undefined
}
