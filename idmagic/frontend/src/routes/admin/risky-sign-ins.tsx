import { createFileRoute } from '@tanstack/react-router'
import { useEffect } from 'react'
import {
  AuthenticationAPIError,
  isRiskySignInState,
  listIPDataSources,
  listRiskySignInsPage,
  type RiskySignInPage,
} from '../../api'
import { AdminRiskySignInsPage } from '../../features/admin-risky-sign-ins/AdminRiskySignInsPage'
import { requirePortalAccount } from '../-guards'
import { PageMarker } from '../-page'

export const Route = createFileRoute('/admin/risky-sign-ins')({
  validateSearch: (search: Record<string, unknown>) => ({
    ...(isRiskySignInState(search.state) ? { state: search.state } : {}),
    ...(typeof search.cursor === 'string' && search.cursor ? { cursor: search.cursor } : {}),
  }),
  loaderDeps: ({ search }) => search,
  loader: async ({ deps, location }) => {
    const account = await requirePortalAccount('admin', location.pathname, location.searchStr)
    let cursorReset = false
    let page: RiskySignInPage
    try {
      page = await listRiskySignInsPage(deps)
    } catch (cause) {
      if (
        !deps.cursor ||
        !(cause instanceof AuthenticationAPIError) ||
        cause.code !== 'invalid_request'
      )
        throw cause
      cursorReset = true
      page = await listRiskySignInsPage({ state: deps.state })
    }
    // 提供元を読めなくても、サインインの確認は続けられるようにする。
    const ipDataSources = await listIPDataSources().catch(() => [])
    return {
      csrfToken: account.csrf_token,
      actorUsername: account.preferred_username,
      ipDataSources,
      page,
      cursorReset,
    }
  },
  component: AdminRiskySignInsRoute,
})

function AdminRiskySignInsRoute() {
  const data = Route.useLoaderData()
  const navigate = Route.useNavigate()
  const { state, cursor } = Route.useSearch()
  useEffect(() => {
    if (data.cursorReset && cursor) void navigate({ replace: true, search: state ? { state } : {} })
  }, [data.cursorReset, navigate, state, cursor])
  return (
    <PageMarker kind="admin-risky-sign-ins">
      <AdminRiskySignInsPage
        csrfToken={data.csrfToken}
        actorUsername={data.actorUsername}
        initial={data.page}
        ipDataSources={data.ipDataSources}
        state={state}
        cursor={cursor}
        cursorReset={data.cursorReset}
        key={`${state ?? ''}:${cursor ?? ''}`}
        onNavigate={(search) => void navigate({ search })}
      />
    </PageMarker>
  )
}
