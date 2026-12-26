import { IconRefresh, IconShieldCheck } from '@tabler/icons-react'
import { type ReactNode, useState } from 'react'
import { AuthenticationAPIError } from '../api'
import type { SystemNavKey } from '../lib/systemNav'
import { SystemShell } from './SystemShell'
import { Alert } from './ui/alert'
import { Button } from './ui/button'
import { Card } from './ui/card'

/** 全テナントの状態を一覧にし、再読み込みできるシステムコンソールの画面。 */
export function TenantHealthPage<T>({
  active,
  actorUsername,
  tenants: initial,
  load,
  t,
  children,
}: {
  active: SystemNavKey
  actorUsername?: string
  tenants: T[]
  load: () => Promise<T[]>
  t: {
    fetchFailedError: string
    pageTitle: string
    pageDescription: string
    reloadAriaLabel: string
  }
  children: (tenants: T[]) => ReactNode
}) {
  const [tenants, setTenants] = useState(initial)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  async function refresh() {
    setBusy(true)
    setError('')
    try {
      setTenants(await load())
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.fetchFailedError)
    } finally {
      setBusy(false)
    }
  }

  return (
    <SystemShell
      active={active}
      actorUsername={actorUsername}
      title={t.pageTitle}
      description={t.pageDescription}
      actions={
        <Button
          variant="outline"
          className="size-9 px-0"
          aria-label={t.reloadAriaLabel}
          onClick={refresh}
          disabled={busy}
        >
          <IconRefresh size={16} aria-hidden="true" />
        </Button>
      }
    >
      {error ? <Alert variant="destructive">{error}</Alert> : null}

      {children(tenants)}
    </SystemShell>
  )
}

export type TenantHealthColumn<T> = {
  header: string
  className: string
  cell: (tenant: T) => ReactNode
}

export function TenantHealthTable<T extends { tenant_id: string }>({
  tenants,
  columns,
  emptyNotice,
}: {
  tenants: T[]
  columns: TenantHealthColumn<T>[]
  emptyNotice: string
}) {
  return (
    <Card className="overflow-hidden">
      <table className="w-full text-sm">
        <thead className="bg-slate-50 text-left text-xs font-semibold uppercase tracking-wide text-slate-500">
          <tr>
            {columns.map((column) => (
              <th key={column.header} className="px-4 py-3">
                {column.header}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {tenants.map((tenant) => (
            <tr key={tenant.tenant_id} className="border-t border-slate-100">
              {columns.map((column) => (
                <td key={column.header} className={`px-4 py-3 ${column.className}`}>
                  {column.cell(tenant)}
                </td>
              ))}
            </tr>
          ))}
          {tenants.length === 0 ? (
            <tr>
              <td colSpan={columns.length} className="px-4 py-6 text-center text-sm text-slate-500">
                {emptyNotice}
              </td>
            </tr>
          ) : null}
        </tbody>
      </table>
    </Card>
  )
}

export function ProviderStatusBadge({
  healthy,
  t,
}: {
  healthy: boolean
  t: { healthy: string; unreachable: string }
}) {
  return healthy ? (
    <span className="inline-flex items-center gap-1 rounded-md bg-emerald-50 px-2 py-0.5 text-xs font-semibold text-emerald-700">
      <IconShieldCheck size={13} aria-hidden="true" />
      {t.healthy}
    </span>
  ) : (
    <span className="rounded-md bg-red-50 px-2 py-0.5 text-xs font-semibold text-red-700">
      {t.unreachable}
    </span>
  )
}
