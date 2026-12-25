import { type FormEvent, type ReactNode, useState } from 'react'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { Toast } from '../../components/ui/toast'
import { useDictionary } from '../../lib/i18n'
import { MCP_STAGES, type McpStage } from '../../lib/mcpAccess'
import {
  type StageAssignmentsDictionary,
  stageAssignmentsDictionary,
} from './stageAssignments.i18n'

export function stageLabel(t: StageAssignmentsDictionary, stage: McpStage): string {
  return stage === 'use_read'
    ? t.stageUseRead
    : stage === 'use_reversible'
      ? t.stageUseReversible
      : t.stageUseAll
}

// StageAssignmentRow は一つの割当である。leading は段階の前に、trailing は段階の後に示す列の中身である。
export type StageAssignmentRow = {
  key: string
  name: string
  stage: McpStage
  leading: ReactNode[]
  trailing?: ReactNode[]
}

// StageAssignmentPanel は、割当の一覧、段階の変更、取消、追加を一つの部品にする。何を割り当てるか
// （主体か MCP サーバーか）は呼び出し元が決める。onApply は next が null なら割当を取り消し、
// 書けなければ false を返す。失敗しても、選んだ段階と追加の対象は残す。
export function StageAssignmentPanel({
  id,
  leadingColumns,
  trailingColumns = [],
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
  trailingColumns?: string[]
  rows: StageAssignmentRow[]
  emptyNotice: string
  truncated: boolean
  busy: boolean
  onApply: (key: string, next: McpStage | null) => Promise<boolean>
  addHeading: string
  addFields: ReactNode
  // addTarget は追加する対象である。選んでいない間は undefined にする。
  addTarget?: { key: string; name: string }
  addDisabled?: boolean
  onAdded: () => void
}) {
  const t = useDictionary(stageAssignmentsDictionary)
  const [pendingStages, setPendingStages] = useState<Map<string, McpStage>>(new Map())
  const [newStage, setNewStage] = useState<McpStage>('use_read')
  const [revoking, setRevoking] = useState<StageAssignmentRow>()
  const [revokeError, setRevokeError] = useState('')
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const stageOptions = MCP_STAGES.map((value) => ({ value, label: stageLabel(t, value) }))
  const canAdd = addTarget !== undefined && !addDisabled && !busy

  async function add(event: FormEvent) {
    event.preventDefault()
    if (!addTarget || !canAdd) return
    setError('')
    if (await onApply(addTarget.key, newStage)) {
      setNotice(
        t.assigned.replace('{name}', addTarget.name).replace('{stage}', stageLabel(t, newStage)),
      )
      onAdded()
    } else {
      setError(t.assignFailed)
    }
  }

  async function changeStage(row: StageAssignmentRow, next: McpStage) {
    setError('')
    if (await onApply(row.key, next)) {
      setNotice(t.stageChanged.replace('{name}', row.name).replace('{stage}', stageLabel(t, next)))
    } else {
      setError(t.assignFailed)
    }
  }

  async function revoke(row: StageAssignmentRow) {
    setRevokeError('')
    if (await onApply(row.key, null)) {
      setNotice(t.revoked.replace('{name}', row.name))
      // 後で同じ対象を割り当て直したときに、取り消す前の選択を引き継がない。
      setPendingStages((current) => {
        const next = new Map(current)
        next.delete(row.key)
        return next
      })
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
                {[...leadingColumns, t.stage, ...trailingColumns].map((label) => (
                  <th key={label} className="p-2">
                    {label}
                  </th>
                ))}
                <th />
              </tr>
            </thead>
            <tbody>
              {rows.map((row) => {
                const pending = pendingStages.get(row.key) ?? row.stage
                return (
                  <tr key={row.key} className="border-t">
                    {row.leading.map((cell, index) => (
                      <td key={leadingColumns[index]} className="p-2">
                        {cell}
                      </td>
                    ))}
                    <td className="p-2">
                      <Select
                        aria-label={`${t.stage}: ${row.name}`}
                        value={pending}
                        disabled={truncated || busy}
                        onValueChange={(next) =>
                          setPendingStages((current) =>
                            new Map(current).set(row.key, next as McpStage),
                          )
                        }
                        options={stageOptions}
                      />
                    </td>
                    {row.trailing?.map((cell, index) => (
                      <td key={trailingColumns[index]} className="p-2">
                        {cell}
                      </td>
                    ))}
                    <td className="space-x-2 p-2 text-right whitespace-nowrap">
                      <Button
                        type="button"
                        variant="outline"
                        disabled={truncated || busy || pending === row.stage}
                        onClick={() => void changeStage(row, pending)}
                      >
                        {t.change}
                      </Button>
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
          <div className="space-y-1">
            <Label htmlFor={`${id}-stage`}>{t.stage}</Label>
            <Select
              id={`${id}-stage`}
              value={newStage}
              disabled={busy}
              onValueChange={(next) => setNewStage(next as McpStage)}
              options={stageOptions}
            />
          </div>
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
