import { Button } from './ui/button'
import { Card } from './ui/card'

// ConfirmDialog は、対象ごとに文を組み立てる破壊的操作の確認である。message で影響範囲を読ませる。
export function ConfirmDialog({
  title,
  message,
  confirmLabel,
  cancelLabel,
  onCancel,
  onConfirm,
  busy,
}: {
  title: string
  message: string
  confirmLabel: string
  cancelLabel: string
  onCancel: () => void
  onConfirm: () => void
  busy: boolean
}) {
  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label={title}
      className="fixed inset-0 z-40 flex items-center justify-center bg-slate-900/40 px-4"
    >
      <Card className="w-full max-w-md p-6">
        <h2 className="text-base font-semibold text-slate-900">{title}</h2>
        <p className="mt-3 text-sm leading-6 text-slate-600">{message}</p>
        <div className="mt-5 flex justify-end gap-2">
          <Button variant="outline" onClick={onCancel} disabled={busy}>
            {cancelLabel}
          </Button>
          <Button onClick={onConfirm} disabled={busy} className="bg-rose-600 hover:bg-rose-700">
            {confirmLabel}
          </Button>
        </div>
      </Card>
    </div>
  )
}
