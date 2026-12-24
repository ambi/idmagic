import { createFileRoute, Outlet } from '@tanstack/react-router'
import { AdminTheme } from '../../components/AdminTheme'

export const Route = createFileRoute('/gateway')({
  component: GatewayLayout,
})

function GatewayLayout() {
  return (
    <AdminTheme>
      <Outlet />
    </AdminTheme>
  )
}
