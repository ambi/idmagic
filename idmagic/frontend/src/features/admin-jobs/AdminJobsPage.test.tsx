import type { AdminJobResponse } from '../../types'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { AdminJobsPage } from './AdminJobsPage'
import { SystemJobsPage } from './SystemJobsPage'
import { adminJobsDictionary } from './AdminJobsPage.i18n'

const t = adminJobsDictionary.en

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
  headers: new Headers(),
})

function job(overrides: Partial<AdminJobResponse> = {}): AdminJobResponse {
  return {
    id: 'job-1',
    tenant_id: 'acme',
    kind: 'user_import_apply',
    lane: 'bulk',
    status: 'queued',
    attempts: 0,
    max_attempts: 3,
    run_at: '2026-03-01T00:00:00Z',
    created_at: '2026-03-01T00:00:00Z',
    updated_at: '2026-03-01T00:00:00Z',
    ...overrides,
  }
}

function renderPage(jobs: AdminJobResponse[]) {
  return renderWithRouter(
    <AdminJobsPage
      actorUsername="admin"
      jobs={jobs}
      kinds={[...new Set(jobs.map((j) => j.kind))]}
      csrfToken="csrf"
    />,
  )
}

describe('AdminJobsPage', () => {
  afterEach(() => restoreGlobals())

  it('lists jobs with status, lane, and attempts', async () => {
    await renderPage([
      job(),
      job({ id: 'job-2', status: 'failed', kind: 'noop_echo', attempts: 3 }),
    ])

    // 状態と レーンの語は絞り込みの選択肢にも現れるので、表の中だけを見る。
    const rows = screen.getAllByRole('row').slice(1)
    expect(rows).toHaveLength(2)
    expect(rows[0]).toHaveTextContent('user_import_apply')
    expect(rows[0]).toHaveTextContent(t.statusQueued)
    expect(rows[0]).toHaveTextContent(t.laneBulk)
    expect(rows[0]).toHaveTextContent('0/3')
    expect(rows[1]).toHaveTextContent(t.statusFailed)
    expect(rows[1]).toHaveTextContent('3/3')
  })

  //spec:covers WCAG22-KEYBOARD: 同じ種類のジョブを、作成日時も名前に持つボタンから選び分けられ、選択状態と詳細が選んだ行に一致する。
  it('selects a job through a button named by its kind and creation time', async () => {
    await renderPage([job(), job({ id: 'job-2', created_at: '2025-03-01T00:00:00Z' })])
    const table = within(screen.getByRole('table'))
    const first = table.getByRole('button', { name: /user_import_apply.*2026/ })
    const second = table.getByRole('button', { name: /user_import_apply.*2025/ })
    expect(first).toHaveAttribute('aria-pressed', 'true')
    expect(second).toHaveAttribute('aria-pressed', 'false')

    fireEvent.click(second)

    expect(first).toHaveAttribute('aria-pressed', 'false')
    expect(second).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByText('job-2')).toBeInTheDocument()
    expect(screen.queryByText('job-1')).not.toBeInTheDocument()
  })

  //spec:covers WCAG22-KEYBOARD: テナントを横断する一覧では、同じ時刻の同じ種類のジョブを、テナントも名前に持つボタンから選び分けられる。
  it('includes the tenant in the button name on the system page', async () => {
    const jobs = [job(), job({ id: 'job-2', tenant_id: 'globex' })]
    await renderWithRouter(
      <SystemJobsPage
        actorUsername="root"
        jobs={jobs}
        kinds={['user_import_apply']}
        csrfToken="csrf"
      />,
    )
    const table = within(screen.getByRole('table'))
    expect(table.getByRole('button', { name: /acme/ })).toHaveAttribute('aria-pressed', 'true')

    fireEvent.click(table.getByRole('button', { name: /globex/ }))

    expect(table.getByRole('button', { name: /globex/ })).toHaveAttribute('aria-pressed', 'true')
    expect(screen.getByText('job-2')).toBeInTheDocument()
  })

  it('shows an empty state when nothing matches', async () => {
    await renderPage([])
    expect(screen.getByText(t.noMatchingJobsNotice)).toBeInTheDocument()
    expect(screen.getByText(t.selectJobPrompt)).toBeInTheDocument()
  })

  //spec:covers REQ-JOBS-014: ハンドラーの入出力は表示せず、その旨を運用者へ明示する。
  it('states that the handler payload is deliberately not shown', async () => {
    await renderPage([job()])
    expect(screen.getByText(t.payloadOmittedNotice)).toBeInTheDocument()
  })

  it('shows the failure reason of a dead-lettered job', async () => {
    await renderPage([job({ status: 'failed', attempts: 3, error: 'destination unreachable' })])
    expect(screen.getByText('destination unreachable')).toBeInTheDocument()
  })

  //spec:covers REQ-JOBS-013: 終端に達していないジョブには取り消しを出す。
  it('offers cancel while the job is still running', async () => {
    await renderPage([job({ status: 'running' })])
    expect(screen.getByRole('button', { name: t.cancelAction })).toBeInTheDocument()
  })

  //spec:covers REQ-JOBS-013: 終端に達したジョブには取り消しを出さない。
  it('does not offer cancel once the job has finished', async () => {
    await renderPage([job({ id: 'job-done', status: 'succeeded' })])
    expect(screen.queryByRole('button', { name: t.cancelAction })).not.toBeInTheDocument()
  })

  it('cancels a job and reflects the new status', async () => {
    stubGlobal(
      'confirm',
      mock(() => true),
    )
    stubGlobal(
      'fetch',
      mock(() => Promise.resolve(response(200, job({ status: 'canceled' })))),
    )
    await renderPage([job()])

    fireEvent.click(screen.getByRole('button', { name: t.cancelAction }))
    fireEvent.click(
      within(await screen.findByRole('dialog')).getByRole('button', { name: t.cancelAction }),
    )
    expect(await screen.findByText(t.cancelSucceededNotice)).toBeInTheDocument()
    expect(screen.getAllByText(t.statusCanceled).length).toBeGreaterThan(0)
  })

  it('does not cancel when the operator declines the confirmation', async () => {
    stubGlobal(
      'confirm',
      mock(() => false),
    )
    const fetchMock = mock(() => Promise.resolve(response(200, job())))
    stubGlobal('fetch', fetchMock)
    await renderPage([job()])

    fireEvent.click(screen.getByRole('button', { name: t.cancelAction }))

    expect(fetchMock).not.toHaveBeenCalled()
  })

  //spec:covers EX-SYSTEM-020-01: テナント管理コンソールに横断の入口を置かない。ページは操作者の
  // ロールも realm も受け取らないので、どの操作者に対しても切替が現れることはない。
  // 横断はシステムコンソールが持つ (REQ-SYSTEM-020)。
  it('does not offer a cross-tenant toggle to a control-plane operator', async () => {
    await renderPage([job()])

    expect(screen.queryByRole('checkbox')).not.toBeInTheDocument()
    // 「全テナント」を名乗る文言そのものが画面に無いことも確かめる。ラベルの付け替えで
    // 切替が生き残っていれば、checkbox の有無だけでは気づけない。
    for (const wording of ['Across all tenants', '全テナント']) {
      expect(screen.queryByText(new RegExp(wording))).not.toBeInTheDocument()
    }
  })

  // テナント側の一覧は API へも横断を求めない。
  it('asks the tenant-scoped listing for no cross-tenant parameter', async () => {
    const fetchMock = mock(() => Promise.resolve(response(200, { jobs: [job()] })))
    stubGlobal('fetch', fetchMock)
    await renderPage([job()])

    fireEvent.click(screen.getByRole('button', { name: t.filterAction }))
    await waitFor(() => expect(fetchMock).toHaveBeenCalled())

    const url = String(fetchMock.mock.calls.at(0)?.at(0))
    expect(url).toContain('/api/admin/v1/jobs')
    expect(url).not.toContain('/system/')
    expect(url).not.toContain('all_tenants')
  })
})
