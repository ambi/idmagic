import { IconAlertTriangle, IconCheck, IconX } from '@tabler/icons-react'
import { type ReactNode, useState } from 'react'
import { Button } from './ui/button'
import { Card } from './ui/card'

export type CsvImportRowError = { row: number; column?: string; code: string }

export type CsvImportCounts = { error_total: number }

export type CsvImportResultView<R extends CsvImportCounts> = {
  counts: R
  errors: CsvImportRowError[]
  jobId: string
  previousCursor: string | null
  nextCursor: string | null
  currentPage: number
  totalPages: number
}

export type CsvImportResultText = {
  applyImportConfirmButton: string
  cancel: string
  close: string
  importErrorColumnHeader: string
  importErrorPageStatus: string
  importFieldColumnHeader: string
  importRowColumnHeader: string
  nextPage: string
  previousPage: string
}

export type CsvImportConfirmation = {
  title: string
  description: string
  /** 取り消せない変更を含むときだけ渡す。確認するまで適用できない。 */
  warning?: { message: string; acknowledgement: string }
}

export function CsvImportResultSummary<R extends CsvImportCounts>({
  t,
  target,
  title,
  result,
  success = false,
  busy = false,
  onErrorPage,
}: {
  t: CsvImportResultText
  target: {
    counts: (result: R) => { label: string; value: number }[]
    irreversible?: (result: R) => ReactNode
    successNotice: (result: R) => ReactNode
    errorMessage: (code: string) => string
    columnLabel: (column: string | undefined) => string
  }
  title: string
  result: CsvImportResultView<R>
  success?: boolean
  busy?: boolean
  onErrorPage: (cursor: string) => void
}) {
  const counts = target.counts(result.counts)
  return (
    <div className="grid gap-3">
      <h2 className="text-sm font-semibold text-slate-900">{title}</h2>
      <div
        className={`grid grid-cols-2 gap-3 ${counts.length > 4 ? 'sm:grid-cols-5' : 'sm:grid-cols-4'}`}
      >
        {counts.map((item) => (
          <div
            key={item.label}
            className="rounded-lg border border-slate-200 bg-white p-3 text-center"
          >
            <p className="text-xl font-semibold text-slate-900">{item.value}</p>
            <p className="text-xs text-slate-500">{item.label}</p>
          </div>
        ))}
      </div>

      {target.irreversible?.(result.counts)}

      {success && target.successNotice(result.counts)}
      {result.errors.length > 0 && (
        <div className="overflow-hidden rounded-xl border border-slate-200">
          <table className="w-full text-left text-sm">
            <thead className="bg-slate-50 text-xs font-semibold uppercase tracking-wide text-slate-500">
              <tr>
                <th className="px-4 py-2">{t.importRowColumnHeader}</th>
                <th className="px-4 py-2">{t.importFieldColumnHeader}</th>
                <th className="px-4 py-2">{t.importErrorColumnHeader}</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {result.errors.map((rowError) => (
                <tr key={`${rowError.row}-${rowError.column ?? ''}-${rowError.code}`}>
                  <td className="px-4 py-2 font-mono text-xs">{rowError.row}</td>
                  <td className="px-4 py-2 text-xs text-slate-600">
                    {target.columnLabel(rowError.column)}
                  </td>
                  <td className="px-4 py-2">{target.errorMessage(rowError.code)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {result.counts.error_total > result.errors.length && (
        <div className="flex items-center justify-between text-xs text-slate-500">
          <span>
            {t.importErrorPageStatus
              .replace('{current}', String(result.currentPage))
              .replace('{total}', String(result.totalPages))}
          </span>
          <div className="flex gap-2">
            <Button
              type="button"
              variant="outline"
              disabled={!result.previousCursor || busy}
              onClick={() => result.previousCursor && onErrorPage(result.previousCursor)}
            >
              {t.previousPage}
            </Button>
            <Button
              type="button"
              variant="outline"
              disabled={!result.nextCursor || busy}
              onClick={() => result.nextCursor && onErrorPage(result.nextCursor)}
            >
              {t.nextPage}
            </Button>
          </div>
        </div>
      )}
    </div>
  )
}

/** 取り消せない変更の件数を並べる枠。 */
export function IrreversibleImportCounts({
  heading,
  items,
  note,
}: {
  heading: string
  items: { label: string; value: number }[]
  note?: string
}) {
  return (
    <div className="rounded-xl border border-amber-200 bg-amber-50 p-3">
      <h3 className="text-xs font-semibold uppercase tracking-wide text-amber-800">{heading}</h3>
      <div className={`mt-2 grid gap-3 ${items.length > 1 ? 'grid-cols-2' : ''}`}>
        {items.map((item) => (
          <div
            key={item.label}
            className="rounded-lg border border-amber-200 bg-white p-3 text-center"
          >
            <p className="text-xl font-semibold text-amber-900">{item.value}</p>
            <p className="text-xs text-amber-700">{item.label}</p>
          </div>
        ))}
      </div>
      {note && <p className="mt-2 text-xs text-amber-800">{note}</p>}
    </div>
  )
}

// 取り消せない変更を含む適用は、件数を読んだうえで明示的に確認させる。CSV の 1 列が
// 大量の削除や権限の剥奪を起こしうるため、確認は多層の防御のうちの 1 つである。
export function ApplyCsvImportConfirmDialog({
  t,
  confirmation,
  busy,
  onClose,
  onConfirm,
}: {
  t: CsvImportResultText
  confirmation: CsvImportConfirmation
  busy: boolean
  onClose: () => void
  onConfirm: () => void
}) {
  // 開くたびに部品が作り直されるので、確認は毎回やり直しになる。
  const [acknowledged, setAcknowledged] = useState(false)
  const { title, description, warning } = confirmation
  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-950/35 p-5 backdrop-blur-[2px]"
      role="dialog"
      aria-modal="true"
      aria-labelledby="apply-import-title"
    >
      <button
        type="button"
        className="absolute inset-0 cursor-default"
        aria-label={t.close}
        onClick={onClose}
      />
      <Card className="relative w-full max-w-lg overflow-hidden shadow-2xl">
        <div className="flex items-start justify-between border-b border-slate-200 px-6 py-5">
          <div className="flex gap-3">
            <span className="flex size-9 shrink-0 items-center justify-center rounded-full bg-amber-50 text-amber-700">
              <IconAlertTriangle size={18} aria-hidden="true" />
            </span>
            <div>
              <h2 id="apply-import-title" className="text-xl font-semibold">
                {title}
              </h2>
              <p className="mt-1 text-sm text-slate-500">{description}</p>
            </div>
          </div>
          <Button variant="ghost" className="px-2.5" onClick={onClose} aria-label={t.close}>
            <IconX size={18} aria-hidden="true" />
          </Button>
        </div>
        {warning && (
          <div className="border-b border-amber-200 bg-amber-50 px-6 py-4">
            <p className="text-sm font-semibold text-amber-900">{warning.message}</p>
            <label className="mt-3 flex items-center gap-2 text-sm text-amber-900">
              <input
                type="checkbox"
                checked={acknowledged}
                onChange={(event) => setAcknowledged(event.target.checked)}
              />
              {warning.acknowledgement}
            </label>
          </div>
        )}
        <div className="flex justify-end gap-2 border-t border-slate-200 bg-slate-50 px-6 py-4">
          <Button type="button" variant="outline" onClick={onClose} disabled={busy}>
            {t.cancel}
          </Button>
          <Button
            type="button"
            onClick={onConfirm}
            disabled={busy || (warning !== undefined && !acknowledged)}
          >
            <IconCheck size={16} aria-hidden="true" />
            {t.applyImportConfirmButton}
          </Button>
        </div>
      </Card>
    </div>
  )
}
