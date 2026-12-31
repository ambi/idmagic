import type { AdminJobResponse, ExecutionLane, JobStatus } from '../../types'
import { Select } from '@/components/ui/select'
import { IconRefresh, IconSearch, IconX } from '@tabler/icons-react'
import { type FormEvent, useId, useState } from 'react'
import { ResourceListToolbar } from '../../components/ResourceListToolbar'
import { RowSelectButton } from '../../components/RowSelectButton'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { StepUpCancelledError } from '../../components/StepUpDialog'
import { type AdminJobPage, type AdminJobQuery, AuthenticationAPIError } from '../../api'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Label } from '../../components/ui/label'
import { Toast } from '../../components/ui/toast'
import { createFormatters, useLocale } from '../../lib/i18n'
import type { AdminJobsDictionary } from './AdminJobsPage.i18n'

// JobsBrowser はジョブの一覧、詳細、取り消しの表示と操作を持つ。
//
// 権限判断はここに無い。どのテナントを扱うかは呼び出し側が渡す listJobs と cancelJob が
// 決め、この部品は結果を描くだけである。テナント側とシステム側で同じ表と同じ状態遷移を
// 使いながら、範囲の決定を経路の側に残すための境界である。
export type JobsBrowserProps = {
  jobs: AdminJobResponse[]
  nextCursor?: string
  // kinds は登録済みの JobKind 一覧。UI で固定せず、読み込んだジョブから導く。
  kinds: string[]
  t: AdminJobsDictionary
  listJobs: (query: AdminJobQuery) => Promise<AdminJobPage>
  cancelJob: (job: AdminJobResponse) => Promise<AdminJobResponse>
  // confirmCancel は取り消し前の確認。対象テナントを再掲するかどうかは呼び出し側が決める。
  confirmCancel?: (job: AdminJobResponse) => boolean
  // tenantColumn は一覧に対象テナントの列を常時出すかどうか。横断一覧では必須である。
  tenantColumn?: boolean
  initialError?: string
}

const STATUSES: JobStatus[] = ['queued', 'running', 'succeeded', 'failed', 'canceled']
const LANES: ExecutionLane[] = ['latency_sensitive', 'default', 'bulk']

// 終端に達したジョブは取り消せない。UI で隠すのは認可判定ではないので、
// サーバー側も同じ条件を fail-closed で確かめる。
function isCancelable(job: AdminJobResponse): boolean {
  return job.status === 'queued' || job.status === 'running'
}

export function statusLabel(status: JobStatus, t: AdminJobsDictionary): string {
  return {
    queued: t.statusQueued,
    running: t.statusRunning,
    succeeded: t.statusSucceeded,
    failed: t.statusFailed,
    canceled: t.statusCanceled,
  }[status]
}

export function laneLabel(lane: ExecutionLane, t: AdminJobsDictionary): string {
  return {
    latency_sensitive: t.laneLatencySensitive,
    default: t.laneDefault,
    bulk: t.laneBulk,
  }[lane]
}

// 状態は運用者が一覧を走査して異常を拾うための最初の手がかりなので、色で区別する。
const STATUS_BADGE: Record<JobStatus, string> = {
  queued: 'bg-slate-100 text-slate-700',
  running: 'bg-blue-50 text-blue-700',
  succeeded: 'bg-emerald-50 text-emerald-700',
  failed: 'bg-rose-50 text-rose-700',
  canceled: 'bg-amber-50 text-amber-700',
}

export function JobsBrowser({
  jobs: initial,
  nextCursor: initialNextCursor,
  kinds,
  t,
  listJobs,
  cancelJob,
  confirmCancel,
  tenantColumn = false,
  initialError,
}: JobsBrowserProps) {
  const [jobs, setJobs] = useState(initial)
  const [nextCursor, setNextCursor] = useState(initialNextCursor)
  const rowID = useId()
  const [selected, setSelected] = useState<AdminJobResponse | null>(initial[0] ?? null)
  const [status, setStatus] = useState<JobStatus | ''>('')
  const [kind, setKind] = useState('')
  const [lane, setLane] = useState<ExecutionLane | ''>('')
  const [busy, setBusy] = useState(false)
  const [cancelTarget, setCancelTarget] = useState<AdminJobResponse | null>(null)
  const [error, setError] = useState(initialError ?? '')
  const [notice, setNotice] = useState('')
  const { locale } = useLocale()

  function buildQuery(cursor?: string): AdminJobQuery {
    return {
      status: status ? [status] : undefined,
      kind: kind ? [kind] : undefined,
      lane: lane || undefined,
      cursor,
    }
  }

  async function handleQuery(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setBusy(true)
    setError('')
    try {
      const page = await listJobs(buildQuery())
      setJobs(page.jobs)
      setNextCursor(page.nextCursor ?? undefined)
      setSelected(page.jobs[0] ?? null)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.jobsFetchFailedError)
    } finally {
      setBusy(false)
    }
  }

  async function handleLoadMore() {
    if (!nextCursor) return
    setBusy(true)
    setError('')
    try {
      const page = await listJobs(buildQuery(nextCursor))
      setJobs((current) => [...current, ...page.jobs])
      setNextCursor(page.nextCursor ?? undefined)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.jobsFetchFailedError)
    } finally {
      setBusy(false)
    }
  }

  async function handleCancel(job: AdminJobResponse) {
    if (confirmCancel && !confirmCancel(job)) return
    setBusy(true)
    setError('')
    try {
      const canceled = await cancelJob(job)
      setJobs((current) => current.map((j) => (j.id === canceled.id ? canceled : j)))
      setSelected(canceled)
      setNotice(t.cancelSucceededNotice)
      setCancelTarget(null)
    } catch (cause) {
      // 利用者が再認証を取り消した場合は、失敗として表示しない。
      if (cause instanceof StepUpCancelledError) return
      // 409 は「すでに終わっていた」ことの通知であり、失敗ではなく事実として伝える。
      if (cause instanceof AuthenticationAPIError && cause.code === 'job_not_cancelable') {
        setError(t.cancelNotAllowedError)
      } else {
        setError(cause instanceof AuthenticationAPIError ? cause.message : t.cancelFailedError)
      }
    } finally {
      setBusy(false)
    }
  }

  const columnCount = tenantColumn ? 6 : 5

  return (
    <>
      <ResourceListToolbar
        displayed={jobs.length}
        busy={busy}
        onRefresh={async () => {
          const page = await listJobs(buildQuery())
          setJobs(page.jobs)
          setNextCursor(page.nextCursor ?? undefined)
          setSelected(page.jobs[0] ?? null)
        }}
      />
      {cancelTarget ? (
        <ConfirmActionDialog
          title={t.cancelAction}
          target={`${cancelTarget.tenant_id} / ${cancelTarget.kind} / ${cancelTarget.id}`}
          description={t.cancelConfirm}
          confirmLabel={t.cancelAction}
          busy={busy}
          onClose={() => setCancelTarget(null)}
          onConfirm={() => void handleCancel(cancelTarget)}
        />
      ) : null}
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />

      <Card className="p-5">
        <form onSubmit={handleQuery} className="grid gap-4 lg:grid-cols-4">
          <Field label={t.statusFieldLabel}>
            <Select
              aria-label={t.statusFieldLabel}
              value={status}
              onValueChange={(next) => setStatus(next as JobStatus | '')}
              options={[
                { value: '', label: t.anyOption },
                ...STATUSES.map((value) => ({ value: value, label: statusLabel(value, t) })),
              ]}
            />
          </Field>
          <Field label={t.kindFieldLabel}>
            <Select
              aria-label={t.kindFieldLabel}
              value={kind}
              onValueChange={(next) => setKind(next)}
              options={[
                { value: '', label: t.anyOption },
                ...kinds.map((value) => ({ value: value, label: value })),
              ]}
            />
          </Field>
          <Field label={t.laneFieldLabel}>
            <Select
              aria-label={t.laneFieldLabel}
              value={lane}
              onValueChange={(next) => setLane(next as ExecutionLane | '')}
              options={[
                { value: '', label: t.anyOption },
                ...LANES.map((value) => ({ value: value, label: laneLabel(value, t) })),
              ]}
            />
          </Field>
          <div className="flex items-end">
            <Button type="submit" disabled={busy}>
              <IconSearch size={16} aria-hidden="true" />
              {t.filterAction}
            </Button>
          </div>
        </form>
      </Card>

      <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_420px]">
        <Card className="overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-sm">
              <thead className="bg-slate-50 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
                <tr>
                  {tenantColumn ? <th className="px-4 py-3">{t.tableHeaderTenant}</th> : null}
                  <th className="px-4 py-3">{t.tableHeaderKind}</th>
                  <th className="px-4 py-3">{t.tableHeaderStatus}</th>
                  <th className="px-4 py-3">{t.tableHeaderLane}</th>
                  <th className="px-4 py-3">{t.tableHeaderAttempts}</th>
                  <th className="px-4 py-3">{t.tableHeaderCreatedAt}</th>
                </tr>
              </thead>
              <tbody>
                {jobs.length === 0 ? (
                  <tr>
                    <td
                      colSpan={columnCount}
                      className="px-4 py-12 text-center text-sm text-slate-500"
                    >
                      {t.noMatchingJobsNotice}
                    </td>
                  </tr>
                ) : null}
                {jobs.map((job, index) => (
                  <tr
                    key={job.id}
                    onClick={() => setSelected(job)}
                    className={`cursor-pointer border-t border-slate-100 hover:bg-slate-50 ${
                      selected?.id === job.id ? 'bg-accent' : ''
                    }`}
                  >
                    {tenantColumn ? (
                      <td
                        className="break-all px-4 py-3 font-mono text-xs"
                        id={`${rowID}-tenant-${index}`}
                      >
                        {job.tenant_id}
                      </td>
                    ) : null}
                    <td className="px-4 py-3 font-mono text-xs">
                      {/* 同じ種類のジョブが並ぶので、名前に作成日時と、列があればテナントも含める。 */}
                      <RowSelectButton
                        id={`${rowID}-kind-${index}`}
                        aria-labelledby={[
                          `${rowID}-kind-${index}`,
                          ...(tenantColumn ? [`${rowID}-tenant-${index}`] : []),
                          `${rowID}-created-${index}`,
                        ].join(' ')}
                        selected={selected?.id === job.id}
                        onSelect={() => setSelected(job)}
                      >
                        {job.kind}
                      </RowSelectButton>
                    </td>
                    <td className="px-4 py-3">
                      <span
                        className={`rounded px-2 py-0.5 text-xs font-medium ${STATUS_BADGE[job.status]}`}
                      >
                        {statusLabel(job.status, t)}
                      </span>
                    </td>
                    <td className="px-4 py-3">{laneLabel(job.lane, t)}</td>
                    <td className="px-4 py-3 font-mono text-xs">
                      {job.attempts}/{job.max_attempts}
                    </td>
                    <td className="px-4 py-3 font-mono text-xs" id={`${rowID}-created-${index}`}>
                      {formatDate(job.created_at, locale)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {nextCursor ? (
            <div className="border-t border-slate-100 p-3 text-center">
              <Button type="button" variant="ghost" onClick={handleLoadMore} disabled={busy}>
                <IconRefresh size={14} aria-hidden="true" />
                {t.loadMore}
              </Button>
            </div>
          ) : null}
        </Card>

        <Card className="p-5">
          <div className="flex items-center justify-between">
            <h2 className="text-sm font-semibold text-slate-700">{t.detailHeading}</h2>
            {selected && isCancelable(selected) ? (
              <Button
                variant="destructive"
                onClick={() => setCancelTarget(selected)}
                disabled={busy}
                className="text-rose-700"
              >
                <IconX size={14} aria-hidden="true" />
                {t.cancelAction}
              </Button>
            ) : null}
          </div>
          {selected ? (
            <>
              <dl className="mt-4 grid grid-cols-[130px_minmax(0,1fr)] gap-y-2 text-xs">
                <dt className="text-slate-500">{t.idLabel}</dt>
                <dd className="break-all font-mono">{selected.id}</dd>
                <dt className="text-slate-500">{t.tableHeaderKind}</dt>
                <dd className="font-mono">{selected.kind}</dd>
                <dt className="text-slate-500">{t.tableHeaderStatus}</dt>
                <dd>{statusLabel(selected.status, t)}</dd>
                <dt className="text-slate-500">{t.tableHeaderLane}</dt>
                <dd>{laneLabel(selected.lane, t)}</dd>
                <dt className="text-slate-500">{t.tableHeaderTenant}</dt>
                <dd className="break-all font-mono">{selected.tenant_id}</dd>
                <dt className="text-slate-500">{t.attemptsLabel}</dt>
                <dd className="font-mono">
                  {selected.attempts}/{selected.max_attempts}
                </dd>
                <dt className="text-slate-500">{t.createdAtLabel}</dt>
                <dd>{formatDate(selected.created_at, locale)}</dd>
                <dt className="text-slate-500">{t.runAtLabel}</dt>
                <dd>{formatDate(selected.run_at, locale)}</dd>
                <dt className="text-slate-500">{t.updatedAtLabel}</dt>
                <dd>{formatDate(selected.updated_at, locale)}</dd>
                {selected.lease_owner ? (
                  <>
                    <dt className="text-slate-500">{t.leaseOwnerLabel}</dt>
                    <dd className="break-all font-mono">{selected.lease_owner}</dd>
                  </>
                ) : null}
                {selected.lease_expires_at ? (
                  <>
                    <dt className="text-slate-500">{t.leaseExpiresAtLabel}</dt>
                    <dd>{formatDate(selected.lease_expires_at, locale)}</dd>
                  </>
                ) : null}
                {selected.progress ? (
                  <>
                    <dt className="text-slate-500">{t.progressLabel}</dt>
                    <dd>
                      {selected.progress.percent !== undefined
                        ? `${selected.progress.percent}%`
                        : null}
                      {selected.progress.message ? ` ${selected.progress.message}` : null}
                    </dd>
                  </>
                ) : null}
              </dl>
              {selected.error ? (
                <div className="mt-4">
                  <Label className="text-xs font-semibold uppercase tracking-wide text-slate-500">
                    {t.errorLabel}
                  </Label>
                  <pre className="mt-1 max-h-48 overflow-auto whitespace-pre-wrap rounded-md bg-rose-50 p-3 text-xs text-rose-900">
                    {selected.error}
                  </pre>
                </div>
              ) : null}
              <p className="mt-4 text-xs text-slate-500">{t.payloadOmittedNotice}</p>
            </>
          ) : (
            <p className="mt-4 text-sm text-slate-500">{t.selectJobPrompt}</p>
          )}
        </Card>
      </div>
    </>
  )
}

function Field({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div className="grid gap-1.5">
      <Label className="text-xs font-semibold uppercase tracking-wide text-slate-500">
        {label}
      </Label>
      {children}
    </div>
  )
}

export function formatDate(value: string, locale: 'ja' | 'en'): string {
  try {
    return createFormatters(locale).formatDateTimeWithSeconds(value)
  } catch {
    return value
  }
}
