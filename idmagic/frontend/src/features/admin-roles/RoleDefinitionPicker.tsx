import { IconX } from '@tabler/icons-react'
import { type ReactNode, useState } from 'react'
import { tenantURL } from '../../api'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { Button } from '../../components/ui/button'
import { SearchableSelect } from '../../components/ui/combobox'
import { useDictionary } from '../../lib/i18n'
import type { RoleDefinition } from '../../types'
import { roleDefinitionPickerDictionary } from './RoleDefinitionPicker.i18n'

// ADMIN_ROLE はテナント全体の管理権限を与える組み込みのロールである。
export const ADMIN_ROLE = 'admin'

// RoleDefinitionPicker は、テナントのロールの定義だけを候補に示してロールを加える入力である。
// 定義のない名前を入力して加える操作は置かない (REQ-IDMANAGEMENT-109)。
// showSelected が false なら、選んだロールの一覧は呼び出し側が示す。
export function RoleDefinitionPicker({
  id,
  definitions,
  selected,
  onChange,
  showSelected = true,
  disabled = false,
}: {
  id?: string
  definitions: readonly RoleDefinition[]
  selected: readonly string[]
  onChange: (roles: string[]) => void
  showSelected?: boolean
  disabled?: boolean
}) {
  const t = useDictionary(roleDefinitionPickerDictionary)
  const options = definitions
    .filter((definition) => !selected.includes(definition.name))
    .map((definition) => ({
      value: definition.name,
      label: definition.description
        ? `${definition.name} — ${definition.description}`
        : definition.name,
    }))
  return (
    <div className="grid gap-2">
      {showSelected &&
        (selected.length === 0 ? (
          <p className="text-xs text-slate-500">{t.noRoles}</p>
        ) : (
          <ul className="flex flex-col divide-y divide-slate-100 rounded-md border border-slate-200">
            {selected.map((role) => {
              const definition = definitions.find((item) => item.name === role)
              return (
                <li key={role} className="flex items-center gap-3 px-3 py-2">
                  <span className="min-w-0 flex-1">
                    <span className="block font-mono text-xs font-semibold text-slate-900">
                      {role}
                    </span>
                    <span className="block truncate text-xs text-slate-500">
                      {definition ? definition.description : t.undefinedRole}
                    </span>
                  </span>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    disabled={disabled}
                    aria-label={t.removeRole.replace('{role}', role)}
                    onClick={() => onChange(selected.filter((name) => name !== role))}
                  >
                    <IconX aria-hidden="true" />
                  </Button>
                </li>
              )
            })}
          </ul>
        ))}
      <SearchableSelect
        id={id}
        value=""
        onValueChange={(role) => {
          if (role) onChange([...selected, role])
        }}
        options={options}
        placeholder={options.length > 0 ? t.chooseRole : t.noCandidates}
        aria-label={t.chooseRole}
        disabled={disabled || options.length === 0}
      />
      <a className="text-xs text-indigo-700 hover:underline" href={tenantURL('/admin/roles')}>
        {t.openDefinitions}
      </a>
    </div>
  )
}

// newlyAddsAdmin は、保存が before になかった admin を加えるかを返す。すでに持つ admin の保存は確認しない。
export function newlyAddsAdmin(before: readonly string[], after: readonly string[]): boolean {
  return after.includes(ADMIN_ROLE) && !before.includes(ADMIN_ROLE)
}

// useAdminGrantConfirmation は、admin を新しく加える保存の前に確認を挟む (REQ-IDMANAGEMENT-109)。
// confirmIfNeeded は確認が要らなければ proceed をすぐに呼び、要るなら確認の後にだけ呼ぶ。
export function useAdminGrantConfirmation(target: string): {
  confirmIfNeeded: (
    before: readonly string[],
    after: readonly string[],
    proceed: () => void,
  ) => void
  dialog: ReactNode
} {
  const t = useDictionary(roleDefinitionPickerDictionary)
  const [pending, setPending] = useState<{ proceed: () => void } | null>(null)
  return {
    confirmIfNeeded(before, after, proceed) {
      if (newlyAddsAdmin(before, after)) setPending({ proceed })
      else proceed()
    },
    dialog: pending ? (
      <ConfirmActionDialog
        title={t.adminGrantTitle}
        target={target}
        description={t.adminGrantDescription}
        confirmLabel={t.adminGrantConfirm}
        onClose={() => setPending(null)}
        onConfirm={() => {
          setPending(null)
          pending.proceed()
        }}
      />
    ) : null,
  }
}
