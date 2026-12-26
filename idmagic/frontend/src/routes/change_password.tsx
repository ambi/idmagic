import { createFileRoute } from '@tanstack/react-router'
import { BrowserFlowRoute, loadBrowserFlowData } from './-authFlow'

export const Route = createFileRoute('/change_password')({
  loader: ({ location }) => loadBrowserFlowData('/change_password', location.searchStr),
  component: RequiredPasswordChangeRoute,
})

function RequiredPasswordChangeRoute() {
  return <BrowserFlowRoute data={Route.useLoaderData()} />
}
