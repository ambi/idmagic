import type { BrowserCsrfContext } from '../types'
import { createFileRoute } from '@tanstack/react-router'
import { request } from '../api/core'
import { ResetPasswordPage } from '../features/auth-flow/ResetPasswordPage'
import { PageMarker } from './-page'

export const Route = createFileRoute('/reset_password')({
  loader: async ({ location }) => {
    const data = await request<BrowserCsrfContext>('/api/auth/password-reset-context')
    return {
      csrfToken: data.csrf_token,
      token: new URLSearchParams(location.searchStr).get('token') ?? '',
    }
  },
  component: ResetPasswordRoute,
})

function ResetPasswordRoute() {
  const data = Route.useLoaderData()
  return (
    <PageMarker kind="reset-password">
      <ResetPasswordPage {...data} />
    </PageMarker>
  )
}
