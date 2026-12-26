import { Select } from '../../components/ui/select'
import { useDictionary } from '../../lib/i18n'
import type { McpAssignmentRange } from '../../lib/mcpAccess'
import { mcpAssignmentsDictionary } from './mcpAssignments.i18n'

// McpAssignmentRangeField は割当の範囲を「すべて」か登録のスコープから選ばせる (REQ-OAUTH2-119)。
// スコープを登録していない MCP サーバーには選ぶものがないので、呼び出し元はこの欄を示さない。
export function McpAssignmentRangeField({
  id,
  label,
  scopes,
  value,
  disabled,
  onChange,
}: {
  id: string
  label: string
  scopes: string[]
  value: McpAssignmentRange
  disabled: boolean
  onChange: (next: McpAssignmentRange) => void
}) {
  const t = useDictionary(mcpAssignmentsDictionary)
  return (
    <div className="space-y-2">
      <Select
        id={id}
        aria-label={label}
        value={value === 'all' ? 'all' : 'selected'}
        disabled={disabled}
        onValueChange={(next) => onChange(next === 'all' ? 'all' : [])}
        options={[
          { value: 'all', label: t.rangeAll },
          { value: 'selected', label: t.rangeSelected },
        ]}
      />
      {value === 'all' ? null : (
        <fieldset aria-label={`${label}: ${t.rangeSelected}`} className="space-y-1">
          {scopes.map((scope) => (
            <label key={scope} className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={value.includes(scope)}
                disabled={disabled}
                onChange={(event) =>
                  onChange(
                    event.target.checked
                      ? scopes.filter((item) => item === scope || value.includes(item))
                      : value.filter((item) => item !== scope),
                  )
                }
              />
              <code>{scope}</code>
            </label>
          ))}
          {value.length === 0 ? <p className="text-xs text-slate-600">{t.rangeRequired}</p> : null}
        </fieldset>
      )}
    </div>
  )
}
