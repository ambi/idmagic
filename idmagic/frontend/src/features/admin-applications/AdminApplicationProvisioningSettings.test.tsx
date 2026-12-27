import type { GroupSummaryResponse, ProvisioningConnection } from '../../types'
import { afterEach, describe, expect, it, mock } from 'bun:test'
import { fireEvent, screen, waitFor } from '@testing-library/react'
import { restoreGlobals, stubGlobal } from '../../test/globals'
import { renderWithRouter } from '../../test/renderWithRouter'
import { ConnectionSettingsForm } from './AdminApplicationProvisioningSettings'
import { provisioningDictionary } from './AdminApplicationProvisioning.i18n'

const t = provisioningDictionary.en

const response = (status: number, body: unknown = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  json: mock().mockResolvedValue(body),
})

const connection: ProvisioningConnection = {
  application_id: 'app-1',
  tenant_id: 'tenant-1',
  status: 'active',
  base_url: 'https://example.com/scim/v2',
  credential: {
    credential_id: 'cred-1',
    auth_method: 'bearer_token',
    created_at: '2026-01-01T00:00:00Z',
  },
  feature_flags: {
    create_users: true,
    update_users: true,
    deactivate_users: true,
    delete_users: false,
    push_groups: false,
  },
  scope: 'assigned_only',
  attribute_mappings: [],
  matching: { conflict_match_attribute: 'externalId' },
  deprovision_policy: {
    on_unassign: 'deactivate',
    on_delete: 'deactivate',
    on_group_deleted_or_unassigned: 'none',
    grace_period_days: 0,
  },
  rate_limit_per_minute: 60,
  max_attempts: 5,
  quarantine_after_consecutive_failures: 5,
  health: 'ok',
  consecutive_failure_count: 0,
  created_at: '2026-01-01T00:00:00Z',
  updated_at: '2026-01-01T00:00:00Z',
}

const group: GroupSummaryResponse = {
  id: 'group-1',
  member_type: 'user',
  membership_type: 'manual',
  tenant_id: 'tenant-1',
  name: 'Engineering',
  roles: [],
  member_count: 4,
  created_at: '2026-01-01T00:00:00Z',
}

describe('ConnectionSettingsForm group push consolidation', () => {
  afterEach(() => restoreGlobals())

  it('has a single group-push control that also drives the push_groups feature flag', async () => {
    stubGlobal('fetch', mock().mockResolvedValue(response(200, connection)))
    await renderWithRouter(
      <ConnectionSettingsForm
        csrfToken="csrf"
        applicationID="app-1"
        connection={connection}
        onSaved={() => {}}
      />,
    )

    expect(screen.getAllByRole('checkbox', { name: /push groups/i })).toHaveLength(1)

    fireEvent.click(screen.getByLabelText(t.groupPushEnableLabel))
    fireEvent.click(screen.getByRole('button', { name: t.saveButton }))

    await waitFor(() => expect(fetch).toHaveBeenCalled())
    const call = (fetch as unknown as { mock: { calls: unknown[][] } }).mock.calls[0]
    const init = call[1] as RequestInit
    const body = JSON.parse(init.body as string) as { feature_flags: { push_groups: boolean } }
    expect(body.feature_flags.push_groups).toBe(true)
  })

  it('sends an empty notification email to clear the saved one', async () => {
    const notified = { ...connection, notification_email: 'alerts@example.com' }
    stubGlobal('fetch', mock().mockResolvedValue(response(200, connection)))
    await renderWithRouter(
      <ConnectionSettingsForm
        csrfToken="csrf"
        applicationID="app-1"
        connection={notified}
        onSaved={() => {}}
      />,
    )

    fireEvent.change(screen.getByDisplayValue('alerts@example.com'), { target: { value: '' } })
    fireEvent.click(screen.getByRole('button', { name: t.saveButton }))

    await waitFor(() => expect(fetch).toHaveBeenCalled())
    const init = (fetch as unknown as { mock: { calls: unknown[][] } }).mock
      .calls[0]?.[1] as RequestInit
    expect(JSON.parse(init.body as string)).toHaveProperty('notification_email', '')
  })

  it('explains the display-name source and selects explicit groups by name', async () => {
    const explicitConnection: ProvisioningConnection = {
      ...connection,
      feature_flags: { ...connection.feature_flags, push_groups: true },
      group_push: {
        selection: 'explicit',
        explicit_group_ids: [],
        display_name_source: 'email',
      },
    }
    // 候補はグループ一覧の検索から来る。先頭のページ (groups) には含めない。
    stubGlobal(
      'fetch',
      mock((url: string) =>
        Promise.resolve(
          url.startsWith('/api/admin/v1/groups')
            ? response(200, { groups: [group] })
            : response(200, explicitConnection),
        ),
      ),
    )
    await renderWithRouter(
      <ConnectionSettingsForm
        csrfToken="csrf"
        applicationID="app-1"
        connection={explicitConnection}
        groups={[]}
        onSaved={() => {}}
      />,
    )

    expect(screen.getByText(t.displayNameSourceHelp)).toBeInTheDocument()
    // 取得元は自由入力ではなく選択である。保存された値が選択肢の表示名で出ている。
    expect(screen.getByText(t.displayNameSourceEmailLabel)).toBeInTheDocument()
    const picker = screen.getByRole('combobox', { name: 'Select a group…' })
    fireEvent.mouseDown(picker)
    fireEvent.click(await screen.findByRole('option', { name: group.name }))
    expect(
      await screen.findByRole('button', {
        name: t.removeExplicitGroup.replace('{name}', group.name),
      }),
    ).toBeInTheDocument()

    fireEvent.click(screen.getByRole('button', { name: t.saveButton }))
    const calls = () => (fetch as unknown as { mock: { calls: unknown[][] } }).mock.calls
    await waitFor(() => expect(calls().some((c) => (c[1] as RequestInit)?.method)).toBe(true))
    const call = calls().find((c) => (c[1] as RequestInit | undefined)?.method)!
    const init = call[1] as RequestInit
    const body = JSON.parse(init.body as string) as {
      group_push: { explicit_group_ids: string[] }
    }
    expect(body.group_push.explicit_group_ids).toEqual([group.id])
  })
})
