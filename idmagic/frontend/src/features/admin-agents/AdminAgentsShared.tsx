import type { AgentSummaryResponse } from '../../types'
import { useState } from 'react'
import { searchAdminGroups, searchAdminUserOptions } from '../../api/admin'
import { RemoteSearchSelect, type SearchSelectOption } from '../../components/ui/combobox'
import { useDictionary } from '../../lib/i18n'
import { adminAgentsDictionary, type AdminAgentsDictionary } from './AdminAgentsPage.i18n'

const STATUS_STYLES: Record<AgentSummaryResponse['status'], string> = {
  active: 'bg-emerald-100 text-emerald-700',
  disabled: 'bg-slate-200 text-slate-600',
  killed: 'bg-rose-100 text-rose-700',
}

// AgentOwner は Agent の責任者である。User か Group のどちらか一つを指す (REQ-IDMANAGEMENT-073)。
export type AgentOwner = { type: 'user' | 'group'; id: string }

export function agentOwner(agent: AgentSummaryResponse): AgentOwner {
  return agent.owner_group_id
    ? { type: 'group', id: agent.owner_group_id }
    : { type: 'user', id: agent.owner_user_id ?? '' }
}

// ownerInput は、選んだ種類の所有者だけを API の入力にする。空の値は所有者を指定しない。
export function ownerInput(owner: AgentOwner): {
  owner_user_id?: string
  owner_group_id?: string
} {
  if (!owner.id) return {}
  return owner.type === 'group' ? { owner_group_id: owner.id } : { owner_user_id: owner.id }
}

// OwnerLabel は所有者の種類と名前を示す。名前を引けなければ ID のまま示す。
export function OwnerLabel({ agent, name }: { agent: AgentSummaryResponse; name?: string }) {
  const t = useDictionary(adminAgentsDictionary)
  const owner = agentOwner(agent)
  if (!owner.id) return <>—</>
  return (
    <>
      {owner.type === 'group' ? `${t.ownerTypeGroup}: ` : ''}
      {name ?? <span className="font-mono">{owner.id}</span>}
    </>
  )
}

const searchOwners: Record<
  AgentOwner['type'],
  (query: string, limit: number) => Promise<SearchSelectOption[]>
> = {
  user: searchAdminUserOptions,
  // エージェントのグループは責任を負えない (REQ-IDMANAGEMENT-073)。
  group: async (query, limit) =>
    (await searchAdminGroups(query, limit))
      .filter((group) => group.member_type !== 'agent')
      .map((group) => ({ value: group.id, label: group.name })),
}

// OwnerFields は所有者の種類を選ばせ、名前でテナント全体から検索して選ばせる (REQ-FRONTEND-007)。
// 名前の分からない現在の所有者も、別の値に見せず ID のまま表示する。
export function OwnerFields({
  id,
  value,
  onChange,
  ownerName,
  emptyLabel,
  help,
  disabled,
}: {
  id: string
  value: AgentOwner
  onChange: (value: AgentOwner) => void
  // 現在の所有者の名前。検索の候補に現れなくても表示を保つ。
  ownerName?: string
  // ユーザーを選ばないときの意味（既定の所有者など）。
  emptyLabel?: string
  help: string
  disabled?: boolean
}) {
  const t = useDictionary(adminAgentsDictionary)
  const [chosen, setChosen] = useState<SearchSelectOption | null>(null)
  const [initial] = useState(value)
  const knownName = value.id === initial.id && value.type === initial.type ? ownerName : undefined
  const selected = !value.id
    ? undefined
    : chosen?.value === value.id
      ? chosen
      : { value: value.id, label: knownName || value.id }
  const targetLabel = value.type === 'group' ? t.ownerGroupLabel : t.ownerUserLabel
  return (
    <fieldset className="grid gap-1.5" disabled={disabled}>
      <legend className="mb-1.5 text-sm font-medium">{t.ownerSubLabel}</legend>
      <div className="flex gap-4 text-sm">
        {(
          [
            ['user', t.ownerTypeUser],
            ['group', t.ownerTypeGroup],
          ] as const
        ).map(([type, label]) => (
          <label key={type} className="flex items-center gap-2">
            <input
              type="radio"
              name={`${id}-type`}
              value={type}
              checked={value.type === type}
              onChange={() => onChange({ type, id: '' })}
            />
            {label}
          </label>
        ))}
      </div>
      <RemoteSearchSelect
        key={value.type}
        id={id}
        aria-label={targetLabel}
        value={value.id}
        selectedOption={selected}
        onValueChange={(next, option) => {
          setChosen(option)
          onChange({ type: value.type, id: next })
        }}
        search={searchOwners[value.type]}
        placeholder={value.type === 'user' ? emptyLabel : undefined}
        disabled={disabled}
      />
      <p className="text-xs text-slate-500">
        {help}
        {value.type === 'group' ? ` ${t.ownerGroupHelp}` : ''}
      </p>
    </fieldset>
  )
}

// ApprovalField は Agent の区分を、区分が決める結果だけで示す。オンは supervised、オフは autonomous である
// (REQ-IDMANAGEMENT-105)。
export function ApprovalField({
  id,
  value,
  onChange,
  disabled,
}: {
  id: string
  value: AgentSummaryResponse['kind']
  onChange: (value: AgentSummaryResponse['kind']) => void
  disabled?: boolean
}) {
  const t = useDictionary(adminAgentsDictionary)
  return (
    <div className="grid gap-1.5">
      <label className="flex items-center gap-2 text-sm font-medium">
        <input
          id={id}
          type="checkbox"
          checked={value === 'supervised'}
          disabled={disabled}
          aria-describedby={`${id}-help`}
          onChange={(event) => onChange(event.target.checked ? 'supervised' : 'autonomous')}
        />
        {t.approvalLabel}
      </label>
      <p id={`${id}-help`} className="text-xs text-slate-500">
        {t.approvalHelp}
      </p>
    </div>
  )
}

export function approvalText(kind: AgentSummaryResponse['kind'], t: AdminAgentsDictionary) {
  return kind === 'supervised' ? t.approvalOn : t.approvalOff
}

function statusLabel(status: AgentSummaryResponse['status'], t: AdminAgentsDictionary) {
  return { active: t.statusActive, disabled: t.statusDisabled, killed: t.statusKilled }[status]
}

export function StatusBadge({ status }: { status: AgentSummaryResponse['status'] }) {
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
