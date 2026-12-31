import type { AdminUserResponse, UserProvisioningConnection } from '../../types'
import { act, fireEvent, screen, within } from '@testing-library/react'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { useState } from 'react'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { DisableUserDialog } from './AdminUserDialogs'
import { adminUsersDictionary } from './AdminUsersPage.i18n'
import { UserProvisioningSection } from './UserProvisioningSection'
import { userProvisioningDictionary } from './UserProvisioningSection.i18n'

const t = userProvisioningDictionary.en
const tUsers = adminUsersDictionary.en

const connection = (
  name: string,
  overrides: Partial<UserProvisioningConnection> = {},
): UserProvisioningConnection => ({
  application_id: name.toLowerCase(),
  application_name: name,
  disable_effect: 'deactivate',
  downstream: 'active',
  deprovisioning: 'no_record',
  ...overrides,
})

const withTask = (
  name: string,
  deprovisioning: UserProvisioningConnection['deprovisioning'],
  overrides: Partial<UserProvisioningConnection> = {},
) =>
  connection(name, {
    deprovisioning,
    task: {
      id: `task-${name.toLowerCase()}`,
      tenant_id: 'tenant-1',
      connection_id: name.toLowerCase(),
      source_type: 'user',
      source_id: 'user-1',
      source_version: 1,
      operation: 'deactivate',
      status: 'pending',
      created_at: '2026-12-01T00:00:00Z',
      updated_at: '2026-12-01T00:00:00Z',
    },
    ...overrides,
  })

const connections = (...items: UserProvisioningConnection[]) =>
  Response.json({ connections: items })
const problem = (status: number, code: string) =>
  Response.json({ type: `urn:idmagic:error:${code}`, status }, { status })

function stubProvisioning(...answers: (Response | Promise<Response>)[]) {
  const fetcher = mock(() => Promise.resolve(answers.shift() ?? problem(500, 'internal_error')))
  stubGlobal('fetch', fetcher)
  return fetcher
}

const row = (name: string) => within(screen.getByText(name).closest('li')!)

// 詳細画面と同じく、ユーザーの状態が変わったら key を変える。
function DisablingPage() {
  const [status, setStatus] = useState('active')
  return (
    <>
      <button type="button" onClick={() => setStatus('disabled')}>
        disable
      </button>
      <UserProvisioningSection key={status} userID="user-1" />
    </>
  )
}

afterEach(() => restoreGlobals())

describe('UserProvisioningSection', () => {
  //spec:covers REQ-PROVISIONING-023: 待機、実行中、成功、失敗、記録なしを連携先ごとに区別し、タスクがあるものだけ詳細へつなぐ
  it('distinguishes the result of each application and links to its task', async () => {
    stubProvisioning(
      connections(
        withTask('Pending', 'pending', { disable_effect: 'paused' }),
        withTask('Running', 'in_flight'),
        withTask('Done', 'succeeded', { downstream: 'inactive' }),
        withTask('Broken', 'failed'),
        connection('Missing'),
        connection('Excluded', { disable_effect: 'none' }),
      ),
    )
    await renderWithRouter(<UserProvisioningSection userID="user-1" />)
    await screen.findByText('Pending')

    expect(row('Pending').getByText(t.statePending)).toBeInTheDocument()
    expect(row('Pending').getByText(t.pausedHelp)).toBeInTheDocument()
    expect(row('Running').getByText(t.stateInFlight)).toBeInTheDocument()
    expect(row('Running').queryByText(t.pausedHelp)).not.toBeInTheDocument()
    expect(row('Done').getByText(t.stateSucceeded)).toBeInTheDocument()
    expect(row('Done').getByText(t.downstreamInactive)).toBeInTheDocument()
    expect(row('Broken').getByText(t.stateFailed)).toBeInTheDocument()
    expect(row('Missing').getByText(t.stateNoRecord)).toBeInTheDocument()
    expect(row('Missing').getByText(t.noRecordHelp)).toBeInTheDocument()
    expect(row('Excluded').getByText(t.noRecordOutOfScope)).toBeInTheDocument()
    expect(screen.getAllByText(t.stateSucceeded)).toHaveLength(1)

    const link = screen.getByRole('link', { name: t.openTaskAria.replace('{application}', 'Done') })
    expect(link.getAttribute('href')).toEndWith(
      '/admin/applications/done/provisioning?task=task-done',
    )
    expect(row('Missing').queryByRole('link')).not.toBeInTheDocument()
  })

  //spec:covers REQ-PROVISIONING-023: 権限がないときと取得に失敗したときは、確認できないことを示し、連携先がないとは示さない
  it('says that the status is unknown when it cannot be read', async () => {
    stubProvisioning(problem(403, 'access_denied'), problem(500, 'internal_error'), connections())
    await renderWithRouter(<UserProvisioningSection userID="user-1" />)
    expect(await screen.findByText(t.forbidden)).toHaveAttribute('role', 'alert')
    expect(screen.queryByText(t.empty)).not.toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: t.reload }))
    expect(await screen.findByText(t.loadFailed)).toHaveAttribute('role', 'alert')

    fireEvent.click(screen.getByRole('button', { name: t.reload }))
    expect(await screen.findByText(t.empty)).toBeInTheDocument()
  })

  it('drops the answer for the state before the user was disabled', async () => {
    const before = Promise.withResolvers<Response>()
    stubProvisioning(before.promise, connections(withTask('App', 'pending')))
    await renderWithRouter(<DisablingPage />)
    fireEvent.click(screen.getByRole('button', { name: 'disable' }))
    expect(await screen.findByText(t.statePending)).toBeInTheDocument()
    await act(async () => {
      before.resolve(connections(connection('App', { deprovisioning: 'not_stopped' })))
      await before.promise
    })
    expect(screen.getByText(t.statePending)).toBeInTheDocument()
    expect(screen.queryByText(t.stateNotStopped)).not.toBeInTheDocument()
  })
})

describe('DisableUserDialog', () => {
  const user: AdminUserResponse = {
    id: 'user-1',
    status: 'active',
    preferred_username: 'taro',
    email_verified: true,
    mfa_enrolled: false,
    roles: [],
    required_actions: [],
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  }
  const open = async () => {
    const onConfirm = mock()
    await renderWithRouter(
      <DisableUserDialog user={user} busy={false} onClose={() => {}} onConfirm={onConfirm} />,
    )
    return onConfirm
  }

  //spec:covers REQ-PROVISIONING-023: 確定の前に、IdMagic の中で止まるものと連携先ごとに行うことを分けて示す
  it('separates what stops in IdMagic from what each application receives', async () => {
    stubProvisioning(
      connections(
        connection('Sends'),
        connection('Held', { disable_effect: 'paused' }),
        connection('Skipped', { disable_effect: 'none' }),
      ),
    )
    await open()
    expect(screen.getByText(t.disableInternalHeading)).toBeInTheDocument()
    expect(screen.getByText(tUsers.disableConsequenceSessions)).toBeInTheDocument()
    const downstream = within(screen.getByRole('region', { name: t.disableDownstreamHeading }))
    await downstream.findByText('Sends')
    expect(row('Sends').getByText(t.disableDeactivates)).toBeInTheDocument()
    expect(row('Held').getByText(t.disablePaused)).toBeInTheDocument()
    expect(row('Skipped').getByText(t.disableNone)).toBeInTheDocument()
    expect(downstream.queryByText(tUsers.disableConsequenceSessions)).not.toBeInTheDocument()
  })

  //spec:covers REQ-PROVISIONING-023: 連携先を確認できなくても、その旨を示して無効化できる
  it('still allows disabling when the applications cannot be checked', async () => {
    stubProvisioning(problem(500, 'internal_error'))
    const onConfirm = await open()
    expect(await screen.findByText(t.loadFailed)).toBeInTheDocument()
    fireEvent.click(screen.getByRole('button', { name: tUsers.disableConfirm }))
    expect(onConfirm).toHaveBeenCalledTimes(1)
  })
})
