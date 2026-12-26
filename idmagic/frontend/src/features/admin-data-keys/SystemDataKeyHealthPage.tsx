import { listTenantDataKeyHealth } from '../../api'
import {
  ProviderStatusBadge,
  TenantHealthPage,
  TenantHealthTable,
} from '../../components/TenantHealthPage'
import { useDictionary, useFormatters } from '../../lib/i18n'
import type { TenantDataKeyHealth } from '../../types'
import { systemDataKeyHealthDictionary } from './SystemDataKeyHealthPage.i18n'

export function SystemDataKeyHealthPage({
  actorUsername,
  tenants,
}: {
  actorUsername?: string
  tenants: TenantDataKeyHealth[]
}) {
  return (
    <TenantHealthPage
      active="data-key-health"
      actorUsername={actorUsername}
      tenants={tenants}
      load={listTenantDataKeyHealth}
      t={useDictionary(systemDataKeyHealthDictionary)}
    >
      {(current) => <DataKeyHealthTable tenants={current} />}
    </TenantHealthPage>
  )
}

const statusLabelKeys = {
  active: 'statusActive',
  retiring: 'statusRetiring',
  disabled: 'statusDisabled',
  destroyed: 'statusDestroyed',
} as const

export function DataKeyHealthTable({ tenants }: { tenants: TenantDataKeyHealth[] }) {
  const t = useDictionary(systemDataKeyHealthDictionary)
  const { formatDateTime } = useFormatters()
  return (
    <TenantHealthTable
      tenants={tenants}
      emptyNotice={t.noTenantsNotice}
      columns={[
        {
          header: t.tableHeaderTenant,
          className: 'font-medium text-slate-800',
          cell: (tenant) => tenant.tenant_id,
        },
        {
          header: t.tableHeaderActiveVersion,
          className: 'font-mono text-xs',
          cell: (tenant) => tenant.active_version,
        },
        {
          header: t.tableHeaderStatus,
          className: 'text-xs',
          cell: (tenant) =>
            t[statusLabelKeys[tenant.status as keyof typeof statusLabelKeys] ?? 'statusActive'],
        },
        {
          header: t.tableHeaderProvider,
          className: 'text-xs',
          cell: (tenant) => tenant.provider,
        },
        {
          header: t.tableHeaderProviderStatus,
          className: '',
          cell: (tenant) => <ProviderStatusBadge healthy={tenant.provider_reachable} t={t} />,
        },
        {
          header: t.tableHeaderRotatedAt,
          className: 'text-slate-600',
          cell: (tenant) => (tenant.rotated_at ? formatDateTime(tenant.rotated_at) : '—'),
        },
      ]}
    />
  )
}
