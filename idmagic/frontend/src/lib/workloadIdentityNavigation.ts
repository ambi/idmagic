import { tenantURL } from '../api'

export function workloadIdentityListURL(): string {
  return tenantURL('/admin/workload-identity')
}

export function workloadIdentityCreateURL(): string {
  return tenantURL('/admin/workload-identity/new')
}

export function workloadIdentityDetailURL(trustBundleID: string): string {
  return tenantURL(`/admin/workload-identity/${encodeURIComponent(trustBundleID)}`)
}

export function wagProviderDetailURL(providerID: string): string {
  return tenantURL(`/admin/workload-identity/wag-providers/${encodeURIComponent(providerID)}`)
}
