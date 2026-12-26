import { useDictionary } from '../../lib/i18n'
import type { McpAssignmentRange } from '../../lib/mcpAccess'
import { mcpAssignmentsDictionary } from './mcpAssignments.i18n'

// registeredScopes は、範囲のうち MCP サーバーに登録のあるスコープを返す。
export function registeredScopes(range: McpAssignmentRange, scopes: string[]): string[] {
  return range === 'all' ? scopes : scopes.filter((scope) => range.includes(scope))
}

// McpAssignmentRangeField は、割当が許すスコープを登録のスコープから一つずつ選ばせる (REQ-OAUTH2-119)。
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
  value: string[]
  disabled: boolean
  onChange: (next: string[]) => void
}) {
  const t = useDictionary(mcpAssignmentsDictionary)
  return (
    <fieldset id={id} aria-label={label} className="space-y-1">
      {scopes.map((scope) => (
        <label key={scope} className="flex items-center gap-2 text-sm">
          <input
            type="checkbox"
            checked={value.includes(scope)}
            disabled={disabled}
            onChange={(event) =>
              onChange(
                scopes.filter((item) =>
                  item === scope ? event.target.checked : value.includes(item),
                ),
              )
            }
          />
          <code>{scope}</code>
        </label>
      ))}
      {value.length === 0 ? <p className="text-xs text-slate-600">{t.scopeRequired}</p> : null}
    </fieldset>
  )
}

// McpAssignmentRangeNotes は、範囲のうち欄やスコープの一覧だけでは読み取れないことを示す。
export function McpAssignmentRangeNotes({
  range,
  scopes,
}: {
  range: McpAssignmentRange
  scopes: string[]
}) {
  const t = useDictionary(mcpAssignmentsDictionary)
  if (range === 'all') {
    return (
      <p className="mt-1 text-xs text-slate-600">
        {scopes.length > 0 ? t.includesLaterScopes : t.noScopes}
      </p>
    )
  }
  const unregistered = range.filter((scope) => !scopes.includes(scope))
  return unregistered.length > 0 ? (
    <p className="mt-1 text-xs text-amber-800">
      {t.unregistered.replace('{scopes}', unregistered.join(' '))}
    </p>
  ) : null
}
