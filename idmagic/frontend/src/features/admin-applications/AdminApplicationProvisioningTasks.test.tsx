import { act, fireEvent, screen, within } from '@testing-library/react'
import { afterEach, expect, it, mock } from 'bun:test'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import type { ProvisioningTask } from '../../types'
import { provisioningDictionary } from './AdminApplicationProvisioning.i18n'
import { TasksPanel } from './AdminApplicationProvisioningTasks'

const t = provisioningDictionary.en

afterEach(() => restoreGlobals())

const task = (id: string, overrides: Partial<ProvisioningTask> = {}): ProvisioningTask => ({
  id,
  tenant_id: 'tenant-1',
  connection_id: 'connection-1',
  source_type: 'user',
  source_id: 'user-1',
  source_version: 1,
  operation: 'create',
  status: 'succeeded',
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
  ...overrides,
})

const created = task('task-create')
const updated = task('task-update', { operation: 'update' })

// 詳細の応答は、行ごとに与えた Promise が決まるまで返さない。
async function renderTasks(details: Record<string, Promise<Response>>, initialTaskID?: string) {
  stubGlobal(
    'fetch',
    mock((input: RequestInfo | URL) => {
      const path = new URL(input instanceof Request ? input.url : input, window.location.href)
        .pathname
      if (path.endsWith('/provisioning/tasks')) {
        return Promise.resolve(Response.json({ tasks: [created, updated] }))
      }
      const detail = details[path.split('/').at(-1) ?? '']
      if (detail) return detail
      return Promise.resolve(Response.json({}))
    }),
  )
  await renderWithRouter(
    <TasksPanel csrfToken="csrf" applicationID="application-1" initialTaskID={initialTaskID} />,
  )
  await screen.findByText(t.operationUpdate)
  const table = within(screen.getByRole('table'))
  return {
    first: table.getByRole('button', { name: new RegExp(`2026.*user-1.*${t.operationCreate}`) }),
    second: table.getByRole('button', { name: new RegExp(`2026.*user-1.*${t.operationUpdate}`) }),
  }
}

//spec:covers WCAG22-KEYBOARD: 同じ対象のタスクを、更新日時、対象、操作を名前に持つボタンから選び分けられ、選択状態と詳細が選んだ行に一致する。
it('selects a task through a named button in the table', async () => {
  const { first, second } = await renderTasks({
    'task-update': Promise.resolve(Response.json({ ...updated, last_error: 'timed out' })),
  })
  expect(first).toHaveAttribute('aria-pressed', 'false')

  fireEvent.click(second)

  expect(await screen.findByText('timed out')).toBeInTheDocument()
  expect(first).toHaveAttribute('aria-pressed', 'false')
  expect(second).toHaveAttribute('aria-pressed', 'true')
  expect(screen.getByText(updated.id)).toBeInTheDocument()
})

it('ignores the details of a task that arrive after another task is selected', async () => {
  const slow = Promise.withResolvers<Response>()
  const { first, second } = await renderTasks({
    'task-create': slow.promise,
    'task-update': Promise.resolve(Response.json({ ...updated, last_error: 'timed out' })),
  })
  fireEvent.click(first)
  fireEvent.click(second)
  await screen.findByText('timed out')

  await act(async () => {
    slow.resolve(Response.json({ ...created, last_error: 'stale' }))
  })

  expect(screen.queryByText('stale')).not.toBeInTheDocument()
  expect(first).toHaveAttribute('aria-pressed', 'false')
  expect(second).toHaveAttribute('aria-pressed', 'true')
  expect(screen.getByText('timed out')).toBeInTheDocument()
})

//spec:covers REQ-PROVISIONING-023: リンクで指定されたタスクは、一覧に現れなくても詳細を示す
it('shows the task named by the link even when the list does not contain it', async () => {
  const linked = task('task-linked', { operation: 'deactivate', last_error: 'refused downstream' })
  await renderTasks({ 'task-linked': Promise.resolve(Response.json(linked)) }, 'task-linked')
  expect(await screen.findByText('refused downstream')).toBeInTheDocument()
  expect(screen.getByText('task-linked')).toBeInTheDocument()
})
