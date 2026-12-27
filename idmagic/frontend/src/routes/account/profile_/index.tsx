import type { AccountProfileResponse } from '../../../types'
import { createFileRoute } from '@tanstack/react-router'
import { request } from '../../../api/core'
import { AccountProfilePage } from '../../../features/account/AccountProfilePage'
import { hasAdminRole, requirePortalAccount } from '../../-guards'
import { PageMarker } from '../../-page'

export const Route = createFileRoute('/account/profile_/')({
  loader: async ({ location }) => {
    const account = await requirePortalAccount('account', location.pathname, location.searchStr)
    const profile = await request<AccountProfileResponse>('/api/account/v1/profile')
    return {
      csrfToken: account.csrf_token,
      profile,
      isAdmin: hasAdminRole(account.roles),
    }
  },
  component: AccountProfileRoute,
})

function AccountProfileRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="account-profile">
      <AccountProfilePage {...data} />
    </PageMarker>
  )
}
