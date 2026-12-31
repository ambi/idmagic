import type {
  AdminApplicationDetailResponse,
  AdminApplicationResponse,
  AdminApplicationUpdateRequest,
} from '../../types'
import { PICKER_LIST_LIMIT, type PaginationPageMetadata } from '../../api/admin'
import { callOperation, callPagedOperation } from '../../api/operations'

export async function listAdminApplications(): Promise<AdminApplicationResponse[]> {
  const { applications } = await callOperation('GET /api/admin/v1/applications', {
    query: { limit: PICKER_LIST_LIMIT },
  })
  return applications
}

export type AdminApplicationPage = PaginationPageMetadata & {
  applications: AdminApplicationResponse[]
}

// listAdminApplicationsPage は、URL のカーソルで開けるアプリケーション一覧の一ページを返す。
export async function listAdminApplicationsPage(query?: {
  cursor?: string
  limit?: number
}): Promise<AdminApplicationPage> {
  const { body, ...page } = await callPagedOperation('GET /api/admin/v1/applications', { query })
  return { applications: body.applications, ...page }
}

export function getAdminApplication(id: string): Promise<AdminApplicationDetailResponse> {
  return callOperation('GET /api/admin/v1/applications/{id}', { params: { id } })
}

export function updateAdminApplication(
  csrfToken: string,
  id: string,
  body: AdminApplicationUpdateRequest,
  snapshot?: object,
): Promise<AdminApplicationResponse> {
  return callOperation('PATCH /api/admin/v1/applications/{id}', {
    params: { id },
    body,
    csrfToken,
    snapshot,
  })
}
