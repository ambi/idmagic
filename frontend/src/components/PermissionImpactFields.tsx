import { Select } from '@/components/ui/select'
import { useDictionary } from '../lib/i18n'
import type { PermissionImpact } from '../types'
import { Label } from './ui/label'
import { permissionImpactDictionary } from './PermissionImpact.i18n'

export function PermissionImpactFields({
  id,
  label,
  value,
  onChange,
}: {
  id: string
  label?: string
  value?: PermissionImpact | null
  onChange: (value: PermissionImpact | null) => void
}) {
  const t = useDictionary(permissionImpactDictionary)
  return (
    <fieldset className="grid gap-2 rounded-md border p-3">
      <legend className="px-1 text-sm font-medium">{label ?? t.impact}</legend>
      <Label htmlFor={`${id}-changes`}>{t.changes}</Label>
      <Select
        id={`${id}-changes`}
        value={value?.changes ?? ''}
        onValueChange={(next) =>
          onChange(
            next
              ? {
                  changes: next as PermissionImpact['changes'],
                  personal_data: value?.personal_data ?? true,
                }
              : null,
          )
        }
        options={[
          { value: '', label: t.unknown },
          { value: 'none', label: t.none },
          { value: 'reversible', label: t.reversible },
          { value: 'irreversible', label: t.irreversible },
        ]}
      />
      {value ? (
        <>
          <Label htmlFor={`${id}-personal-data`}>{t.personalLabel}</Label>
          <Select
            id={`${id}-personal-data`}
            value={String(value.personal_data ?? true)}
            onValueChange={(next) => onChange({ ...value, personal_data: next === 'true' })}
            options={[
              { value: 'true', label: t.yes },
              { value: 'false', label: t.no },
            ]}
          />
        </>
      ) : null}
    </fieldset>
  )
}
