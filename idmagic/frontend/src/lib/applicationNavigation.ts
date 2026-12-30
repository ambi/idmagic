import { tenantURL } from '../api'

export function applicationCreateURL(): string {
  return tenantURL('/admin/applications/new')
}

export function applicationProvisioningURL(applicationID: string): string {
  return tenantURL(`/admin/applications/${encodeURIComponent(applicationID)}/provisioning`)
}
