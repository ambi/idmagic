import type { TenantSigningKey } from '../../types'
import { listTenantKeyHealth } from '../../api'
import {
  ProviderStatusBadge,
  TenantHealthPage,
  TenantHealthTable,
} from '../../components/TenantHealthPage'
import { useDictionary } from '../../lib/i18n'
import { systemKeyHealthDictionary } from './SystemKeyHealthPage.i18n'

export function SystemKeyHealthPage({
  actorUsername,
  tenants,
}: {
  actorUsername?: string
  tenants: TenantSigningKey[]
}) {
  return (
    <TenantHealthPage
      active="key-health"
      actorUsername={actorUsername}
      tenants={tenants}
      load={listTenantKeyHealth}
      t={useDictionary(systemKeyHealthDictionary)}
    >
      {(current) => <KeyHealthTable tenants={current} />}
    </TenantHealthPage>
  )
}

export function KeyHealthTable({ tenants }: { tenants: TenantSigningKey[] }) {
  const t = useDictionary(systemKeyHealthDictionary)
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
          header: t.tableHeaderProvider,
          className: 'text-xs',
          cell: (tenant) => tenant.provider,
        },
        {
          header: t.tableHeaderActiveKid,
          className: 'font-mono text-xs',
          cell: (tenant) => tenant.active_kid || '—',
        },
        {
          header: t.tableHeaderKeyCount,
          className: 'text-slate-600',
          cell: (tenant) => tenant.jwks_key_count,
        },
        {
          header: t.tableHeaderProviderStatus,
          className: '',
          cell: (tenant) => <ProviderStatusBadge healthy={tenant.provider_healthy} t={t} />,
        },
      ]}
    />
  )
}
