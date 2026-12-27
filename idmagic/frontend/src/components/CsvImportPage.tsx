import {
  IconArrowLeft,
  IconCheck,
  IconClock,
  IconDownload,
  IconFileImport,
} from '@tabler/icons-react'
import { type ChangeEvent, type ReactNode, useState } from 'react'
import { AuthenticationAPIError } from '../api'
import type { AdminNavKey } from '../lib/adminNav'
import { AdminShell } from './AdminShell'
import {
  ApplyCsvImportConfirmDialog,
  type CsvImportConfirmation,
  type CsvImportCounts,
  CsvImportResultSummary,
  type CsvImportResultText,
  type CsvImportResultView,
  type CsvImportRowError,
} from './CsvImportResult'
import { Alert } from './ui/alert'
import { Button } from './ui/button'
import { Card } from './ui/card'
import { Label } from './ui/label'

const POLL_INTERVAL_MS = 1000
const POLL_MAX_ATTEMPTS = 30

class ImportTimeoutError extends Error {}
class ImportJobFailedError extends Error {}

type CsvImportJobPage<R> = {
  body: { status: string; result?: R; errors?: CsvImportRowError[] }
  previousCursor: string | null
  nextCursor: string | null
  currentPage: number
  totalPages: number
}

/** 取り込みの対象が違っても同じ鍵で引く文言。各画面の辞書をそのまま渡す。 */
export type CsvImportText = CsvImportResultText & {
  applyImport: string
  applyResultTitle: string
  applyRunning: string
  cancel: string
  chooseCsvFile: string
  downloadTemplate: string
  genericActionError: string
  importJobFailedError: string
  importTimeoutError: string
  previewResultTitle: string
  previewRunning: string
  runPreview: string
  selectCsvFile: string
  selectedFileLabel: string
  startOver: string
}

export type CsvImportTarget<R extends CsvImportCounts> = {
  active: AdminNavKey
  title: string
  description: string
  instructions: ReactNode
  back: { href: string; ariaLabel: string; label: string }
  fileInputId: string
  template: { fileName: string; content: string }
  preview: (file: File) => Promise<{ id: string }>
  apply: (previewJobId: string) => Promise<{ id: string }>
  load: (jobId: string, cursor?: string) => Promise<CsvImportJobPage<R>>
  emptyResult: R
  /** 適用で意味を持つ行の数。0 なら適用できない。 */
  applicableRows: (result: R) => number
  counts: (result: R) => { label: string; value: number }[]
  /** 取り消せない変更の件数を、ほかの件数と混ぜずに見せる。 */
  irreversible?: (result: R) => ReactNode
  successNotice: (result: R) => ReactNode
  confirmation: (result: R) => CsvImportConfirmation
  errorMessage: (code: string) => string
  columnLabel: (column: string | undefined) => string
}

type Step = 'select' | 'preview_running' | 'preview_result' | 'apply_running' | 'apply_result'

// CSV は preview へ一度だけ送信し、apply は成功済み preview ID のみを参照する。
export function CsvImportPage<R extends CsvImportCounts>({
  actorUsername,
  target,
  t,
}: {
  actorUsername?: string
  target: CsvImportTarget<R>
  t: CsvImportText
}) {
  const [step, setStep] = useState<Step>('select')
  const [selectedFile, setSelectedFile] = useState<File | null>(null)
  const [previewJobId, setPreviewJobId] = useState('')
  const [previewResult, setPreviewResult] = useState<CsvImportResultView<R> | null>(null)
  const [applyResult, setApplyResult] = useState<CsvImportResultView<R> | null>(null)
  const [showApplyConfirm, setShowApplyConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function poll(jobId: string): Promise<CsvImportResultView<R>> {
    for (let attempt = 0; attempt < POLL_MAX_ATTEMPTS; attempt++) {
      const { body, ...page } = await target.load(jobId)
      if (body.status === 'succeeded') {
        return {
          ...page,
          counts: body.result ?? target.emptyResult,
          errors: body.errors ?? [],
          jobId,
        }
      }
      if (body.status === 'failed' || body.status === 'canceled') throw new ImportJobFailedError()
      await new Promise((resolve) => setTimeout(resolve, POLL_INTERVAL_MS))
    }
    throw new ImportTimeoutError()
  }

  function submitErrorMessage(cause: unknown): string {
    if (cause instanceof ImportTimeoutError) return t.importTimeoutError
    if (cause instanceof ImportJobFailedError) return t.importJobFailedError
    if (cause instanceof AuthenticationAPIError) {
      if (cause.code) {
        const mapped = target.errorMessage(cause.code)
        if (mapped !== cause.code) return mapped
      }
      return cause.message
    }
    return t.genericActionError
  }

  function downloadTemplate() {
    const blob = new Blob([target.template.content], { type: 'text/csv;charset=utf-8' })
    const url = URL.createObjectURL(blob)
    const anchor = document.createElement('a')
    anchor.href = url
    anchor.download = target.template.fileName
    anchor.click()
    URL.revokeObjectURL(url)
  }

  function handleFileChange(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (!file) return
    setError('')
    setPreviewResult(null)
    setApplyResult(null)
    setStep('select')
    setSelectedFile(file)
  }

  async function runPreview() {
    if (!selectedFile) return
    setBusy(true)
    setError('')
    setStep('preview_running')
    try {
      const job = await target.preview(selectedFile)
      setPreviewJobId(job.id)
      setPreviewResult(await poll(job.id))
      setStep('preview_result')
    } catch (cause) {
      setError(submitErrorMessage(cause))
      setStep('select')
    } finally {
      setBusy(false)
    }
  }

  async function runApply() {
    if (!previewJobId) return
    setBusy(true)
    setError('')
    setShowApplyConfirm(false)
    setStep('apply_running')
    try {
      const job = await target.apply(previewJobId)
      setApplyResult(await poll(job.id))
      setStep('apply_result')
    } catch (cause) {
      setError(submitErrorMessage(cause))
      setStep('preview_result')
    } finally {
      setBusy(false)
    }
  }

  function reset() {
    setStep('select')
    setSelectedFile(null)
    setPreviewJobId('')
    setPreviewResult(null)
    setApplyResult(null)
    setError('')
  }

  async function loadErrorPage(result: CsvImportResultView<R>, cursor: string) {
    setBusy(true)
    setError('')
    try {
      const { body, ...page } = await target.load(result.jobId, cursor)
      const next = { ...result, ...page, errors: body.errors ?? [] }
      if (result.jobId === previewJobId) setPreviewResult(next)
      else setApplyResult(next)
    } catch (cause) {
      setError(submitErrorMessage(cause))
    } finally {
      setBusy(false)
    }
  }

  const canRunPreview = Boolean(selectedFile) && step === 'select' && !busy
  const canApply = previewResult !== null && target.applicableRows(previewResult.counts) > 0

  return (
    <AdminShell
      active={target.active}
      actorUsername={actorUsername}
      title={target.title}
      description={target.description}
    >
      <div className="flex items-center gap-3">
        <a
          href={target.back.href}
          className="inline-flex size-9 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-700 transition hover:bg-slate-50 hover:text-slate-900"
          aria-label={target.back.ariaLabel}
        >
          <IconArrowLeft size={18} aria-hidden="true" />
        </a>
        <h1 className="text-2xl font-bold tracking-tight text-slate-900">{target.title}</h1>
      </div>

      <div className="mt-6 max-w-3xl">
        {error && (
          <Alert variant="destructive" className="mb-4">
            {error}
          </Alert>
        )}

        <Card className="shadow-[0_1px_2px_rgb(15_23_42/4%)]">
          <div className="grid gap-6 p-6">
            <div className="rounded-xl border border-slate-200 bg-slate-50 p-4 text-sm leading-6 text-slate-700">
              {target.instructions}
              <Button type="button" variant="outline" className="mt-3" onClick={downloadTemplate}>
                <IconDownload size={16} aria-hidden="true" />
                {t.downloadTemplate}
              </Button>
            </div>

            <div className="grid gap-2">
              <Label htmlFor={target.fileInputId}>{t.selectCsvFile}</Label>
              <input
                id={target.fileInputId}
                type="file"
                accept=".csv,text/csv"
                onChange={handleFileChange}
                disabled={busy}
                aria-label={t.selectCsvFile}
                className="sr-only"
              />
              <label
                htmlFor={target.fileInputId}
                className="inline-flex h-9 w-fit cursor-pointer items-center justify-center rounded-md bg-slate-950 px-3 text-sm font-semibold text-white hover:bg-slate-800"
              >
                {t.chooseCsvFile}
              </label>
              {selectedFile && (
                <p className="text-xs text-slate-500">
                  {t.selectedFileLabel.replace('{name}', selectedFile.name)}
                </p>
              )}
            </div>

            {(step === 'preview_running' || step === 'apply_running') && (
              <p className="flex items-center gap-2 text-sm text-slate-600">
                <IconClock size={16} className="animate-pulse" aria-hidden="true" />
                {step === 'preview_running' ? t.previewRunning : t.applyRunning}
              </p>
            )}

            {previewResult && step !== 'apply_running' && step !== 'apply_result' && (
              <CsvImportResultSummary
                t={t}
                target={target}
                title={t.previewResultTitle}
                result={previewResult}
                busy={busy}
                onErrorPage={(cursor) => void loadErrorPage(previewResult, cursor)}
              />
            )}

            {applyResult && step === 'apply_result' && (
              <CsvImportResultSummary
                t={t}
                target={target}
                title={t.applyResultTitle}
                result={applyResult}
                success
                busy={busy}
                onErrorPage={(cursor) => void loadErrorPage(applyResult, cursor)}
              />
            )}
          </div>

          <div className="flex justify-end gap-2 border-t border-slate-200 bg-slate-50 px-6 py-4">
            <a
              href={target.back.href}
              className="inline-flex h-9 items-center justify-center rounded-lg border border-slate-200 bg-white px-4 text-sm font-medium text-slate-700 shadow-sm transition hover:bg-slate-50 hover:text-slate-900"
            >
              {step === 'apply_result' ? target.back.label : t.cancel}
            </a>
            {step === 'select' && (
              <Button type="button" disabled={!canRunPreview} onClick={() => void runPreview()}>
                <IconFileImport size={16} aria-hidden="true" />
                {t.runPreview}
              </Button>
            )}
            {step === 'preview_result' && (
              <>
                <Button type="button" variant="outline" onClick={reset} disabled={busy}>
                  {t.startOver}
                </Button>
                <Button
                  type="button"
                  disabled={!canApply || busy}
                  onClick={() => setShowApplyConfirm(true)}
                >
                  <IconCheck size={16} aria-hidden="true" />
                  {t.applyImport}
                </Button>
              </>
            )}
          </div>
        </Card>
      </div>

      {showApplyConfirm && previewResult && (
        <ApplyCsvImportConfirmDialog
          t={t}
          confirmation={target.confirmation(previewResult.counts)}
          busy={busy}
          onClose={() => setShowApplyConfirm(false)}
          onConfirm={() => void runApply()}
        />
      )}
    </AdminShell>
  )
}
