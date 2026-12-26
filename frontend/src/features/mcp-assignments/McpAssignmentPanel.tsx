import { type FormEvent, type ReactNode, useState } from 'react'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Label } from '../../components/ui/label'
import { Toast } from '../../components/ui/toast'
import { useDictionary } from '../../lib/i18n'
import { type McpAssignmentRange, sameRange } from '../../lib/mcpAccess'
import { McpAssignmentRangeField } from './McpAssignmentRangeField'
import { mcpAssignmentsDictionary } from './mcpAssignments.i18n'

// McpAssignmentRow は一つの割当である。leading は範囲の前に示す列の中身で、scopes は MCP サーバーの登録の
// スコープである。
export type McpAssignmentRow = {
  key: string
  name: string
  range: McpAssignmentRange
  scopes: string[]
  leading: ReactNode[]
}

// McpAssignmentPanel は、割当の一覧、範囲の変更、取消、追加を一つの部品にする。何を割り当てるか
// （主体か MCP サーバーか）は呼び出し元が決める。onApply は next が null なら割当を取り消し、
// 書けなければ false を返す。失敗しても、選んだ範囲と追加の対象は残す。
export function McpAssignmentPanel({
  id,
  leadingColumns,
  rows,
  emptyNotice,
  truncated,
  busy,
  onApply,
  addHeading,
  addFields,
  addTarget,
  addDisabled = false,
  onAdded,
}: {
  id: string
  leadingColumns: string[]
  rows: McpAssignmentRow[]
  emptyNotice: string
  truncated: boolean
  busy: boolean
  onApply: (key: string, next: McpAssignmentRange | null) => Promise<boolean>
  addHeading: string
  addFields: ReactNode
  // addTarget は追加する対象である。選んでいない間は undefined にする。
  addTarget?: { key: string; name: string; scopes: string[] }
  addDisabled?: boolean
  onAdded: () => void
}) {
  const t = useDictionary(mcpAssignmentsDictionary)
  const [pendingRanges, setPendingRanges] = useState<Map<string, McpAssignmentRange>>(new Map())
  const [newRange, setNewRange] = useState<McpAssignmentRange>('all')
  const [revoking, setRevoking] = useState<McpAssignmentRow>()
  const [revokeError, setRevokeError] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  // 追加の対象を変えても選んだ範囲を保つ。黙って「すべて」へ戻すと、意図より広く割り当てるためである。
  const addRange =
    newRange === 'all' || !addTarget?.scopes.length
      ? 'all'
      : newRange.filter((scope) => addTarget.scopes.includes(scope))
  const canAdd = addTarget !== undefined && !addDisabled && !busy && addRange.length > 0

  async function add(event: FormEvent) {
    event.preventDefault()
    if (!addTarget || !canAdd) return
    setError('')
    if (await onApply(addTarget.key, addRange)) {
      setNotice(t.assigned.replace('{name}', addTarget.name))
      setNewRange('all')
      onAdded()
    } else {
      setError(t.assignFailed)
    }
  }

  function forgetPending(row: McpAssignmentRow) {
    setPendingRanges((current) => {
      const next = new Map(current)
      next.delete(row.key)
      return next
    })
  }

  async function changeRange(row: McpAssignmentRow, next: McpAssignmentRange) {
    setError('')
    if (await onApply(row.key, next)) {
      setNotice(t.changed.replace('{name}', row.name))
      forgetPending(row)
    } else {
      setError(t.assignFailed)
    }
  }

  async function revoke(row: McpAssignmentRow) {
    setRevokeError('')
    if (await onApply(row.key, null)) {
      setNotice(t.revoked.replace('{name}', row.name))
      // 後で同じ対象を割り当て直したときに、取り消す前の選択を引き継がない。
      forgetPending(row)
      setRevoking(undefined)
    } else {
      setRevokeError(t.revokeFailed)
    }
  }

  return (
    <>
      {truncated ? <Alert variant="destructive">{t.truncated}</Alert> : null}
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      {rows.length === 0 ? (
        <p className="text-sm">{emptyNotice}</p>
      ) : (
        <div className="overflow-x-auto">
          <table className="w-full text-left text-sm">
            <thead>
              <tr>
                {[...leadingColumns, t.range].map((label) => (
                  <th key={label} className="p-2">
                    {label}
                  </th>
                ))}
                <th />
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => {
                const registered =
                  row.range === 'all'
                    ? row.range
                    : row.range.filter((scope) => row.scopes.includes(scope))
                const pending = pendingRanges.get(row.key) ?? registered
                const unregistered =
                  row.range === 'all'
                    ? []
                    : row.range.filter((scope) => !row.scopes.includes(scope))
                return (
                  <tr key={row.key} className="border-t">
                    {row.leading.map((cell, index) => (
                      <td key={leadingColumns[index]} className="p-2">
                        {cell}
                      </td>
                    ))}
                    <td className="p-2">
                      {row.scopes.length > 0 ? (
                        <McpAssignmentRangeField
                          id={`${id}-range-${row.key}`}
                          label={`${t.range}: ${row.name}`}
                          scopes={row.scopes}
                          value={pending}
                          disabled={truncated || busy}
                          onChange={(next) =>
                            setPendingRanges((current) => new Map(current).set(row.key, next))
                          }
                        />
                      ) : row.range === 'all' ? (
                        t.rangeAll
                      ) : null}
                      {unregistered.length > 0 ? (
                        <p className="mt-1 text-xs text-amber-800">
                          {t.unregistered.replace('{scopes}', unregistered.join(' '))}
                        </p>
                      ) : null}
                    </td>
                    <td className="space-x-2 p-2 text-right whitespace-nowrap">
                      {row.scopes.length > 0 ? (
                        <Button
                          type="button"
                          variant="outline"
                          disabled={
                            truncated ||
                            busy ||
                            pending.length === 0 ||
                            sameRange(pending, row.range)
                          }
                          onClick={() => void changeRange(row, pending)}
                        >
                          {t.change}
                        </Button>
                      ) : null}
                      <Button
                        type="button"
                        variant="outline"
                        disabled={truncated || busy}
                        onClick={() => {
                          setRevokeError('')
                          setRevoking(row)
                        }}
                      >
                        {t.revoke}
                      </Button>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
      <form
        onSubmit={(event) => void add(event)}
        className="space-y-3 rounded-md border p-4"
        aria-labelledby={`${id}-add`}
      >
        <h3 id={`${id}-add`} className="font-semibold">
          {addHeading}
        </h3>
        <div className="grid gap-3 sm:grid-cols-3">
          {addFields}
          {addTarget && addTarget.scopes.length > 0 ? (
            <div className="space-y-1">
              <Label htmlFor={`${id}-range`}>{t.range}</Label>
              <McpAssignmentRangeField
                id={`${id}-range`}
                label={t.range}
                scopes={addTarget.scopes}
                value={addRange}
                disabled={busy}
                onChange={setNewRange}
              />
            </div>
          ) : null}
        </div>
        <div className="flex justify-end">
          <Button type="submit" disabled={!canAdd}>
            {busy ? t.adding : t.add}
          </Button>
        </div>
      </form>
      {revoking ? (
        <ConfirmActionDialog
          title={t.revokeTitle}
          target={revoking.name}
          description={t.revokeDescription}
          confirmLabel={t.revokeConfirm}
          busy={busy}
          error={revokeError}
          onClose={() => setRevoking(undefined)}
          onConfirm={() => void revoke(revoking)}
        />
      ) : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />
    </>
  )
}
