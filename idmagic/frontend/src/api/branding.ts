import type {
  TenantBrandingAssetKind,
  TenantBrandingResponse,
  TenantBrandingUpdateRequest,
  TenantBrandingUploadResponse,
} from '../types'
import {
  AuthenticationAPIError,
  adminRequest,
  conditionalAdminRequest,
  refreshSavedResource,
  request,
} from './core'
import { commonDictionary } from '../lib/i18n/common.i18n'
import { getCurrentLocale } from '../lib/i18n/currentLocale'

const uiFallback = () => commonDictionary[getCurrentLocale()].networkError

// GetTenantBranding は解決済みテナントの hosted UI branding を返す公開 endpoint。
// 未認証の login / consent / device 画面からも呼ぶため認証を要求しない。
export async function getBranding(): Promise<TenantBrandingResponse> {
  return request<TenantBrandingResponse>('/api/branding')
}

export async function updateBranding(
  csrfToken: string,
  input: TenantBrandingUpdateRequest,
  snapshot?: object,
): Promise<TenantBrandingResponse> {
  return request(
    '/api/admin/v1/tenant/branding',
    conditionalAdminRequest(csrfToken, 'PATCH', input, snapshot),
  )
}

export async function uploadTenantBrandingAsset(
  csrfToken: string,
  kind: TenantBrandingAssetKind,
  file: File,
): Promise<TenantBrandingResponse> {
  const form = new FormData()
  form.set('file', file)
  // 本文は multipart なので Content-Type をブラウザーに任せ、Bearer は共通の処理が付ける。
  const body = await request<TenantBrandingUploadResponse>(
    `/api/admin/v1/tenant/branding/assets/${kind}`,
    { method: 'POST', headers: { 'X-CSRF-Token': csrfToken }, body: form },
  )
  if (!body?.branding) {
    throw new AuthenticationAPIError(uiFallback())
  }
  return refreshSavedResource<TenantBrandingResponse>('/api/branding')
}

export async function deleteTenantBrandingAsset(
  csrfToken: string,
  kind: TenantBrandingAssetKind,
): Promise<TenantBrandingResponse> {
  await request<TenantBrandingUploadResponse>(
    `/api/admin/v1/tenant/branding/assets/${kind}`,
    adminRequest(csrfToken, 'DELETE'),
  )
  return refreshSavedResource<TenantBrandingResponse>('/api/branding')
}
