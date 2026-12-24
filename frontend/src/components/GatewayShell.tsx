import { IconArrowLeft, IconMenu2 } from '@tabler/icons-react'
import { Link } from '@tanstack/react-router'
import { tenantRouterPath } from '../api'
import { gatewayNavItems, type GatewayNavKey } from '../lib/gatewayNav'
import { useDictionary, useLocale } from '../lib/i18n'
import { cn } from '../lib/utils'
import { shellDictionary } from './shell.i18n'
import { TenantConsoleShell, type TenantConsolePageProps } from './TenantConsoleShell'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from './ui/dropdown-menu'

// GatewayShell はゲートウェイ コンソールの枠である。管理コンソールへ戻るリンクを常に示す (REQ-FRONTEND-011)。
export function GatewayShell({
  active,
  ...page
}: TenantConsolePageProps & { active: GatewayNavKey }) {
  const t = useDictionary(shellDictionary)
  const { locale } = useLocale()
  const items = gatewayNavItems(active, locale)
  return (
    <TenantConsoleShell
      {...page}
      consoleName={t.gatewayConsole}
      home="/gateway/servers"
      section={items.find((item) => item.active)?.label}
      mobileNavigation={
        <DropdownMenu>
          <DropdownMenuTrigger
            aria-label={t.gatewayNavigation}
            className="flex size-9 items-center justify-center rounded-md hover:bg-slate-100 lg:hidden"
          >
            <IconMenu2 size={20} aria-hidden="true" />
          </DropdownMenuTrigger>
          <DropdownMenuContent className="w-72" align="start">
            <DropdownMenuItem render={<Link to="/admin" />} className="min-h-9 gap-3 px-3">
              <IconArrowLeft size={18} aria-hidden="true" />
              {t.returnToAdminConsole}
            </DropdownMenuItem>
            {items.map((item) => (
              <DropdownMenuItem
                key={item.key}
                render={
                  <Link
                    to={tenantRouterPath(item.href)}
                    aria-current={item.active ? 'page' : undefined}
                  />
                }
                className="min-h-9 gap-3 px-3"
              >
                <item.icon size={18} stroke={1.8} aria-hidden="true" />
                {item.label}
              </DropdownMenuItem>
            ))}
          </DropdownMenuContent>
        </DropdownMenu>
      }
      navigation={
        <nav className="flex flex-col gap-1.5 p-4" aria-label={t.gatewayNavigation}>
          <Link
            to="/admin"
            className="mb-2 flex min-h-9 items-center gap-3 rounded-md px-3 py-2 text-sm font-medium text-slate-500 hover:text-slate-950"
          >
            <IconArrowLeft size={18} stroke={1.8} aria-hidden="true" />
            {t.returnToAdminConsole}
          </Link>
          {items.map((item) => (
            <Link
              key={item.key}
              to={tenantRouterPath(item.href)}
              aria-current={item.active ? 'page' : undefined}
              className={cn(
                'flex min-h-9 items-center gap-3 rounded-md px-3 py-2 text-sm transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/30',
                item.active
                  ? 'bg-accent font-semibold text-accent-foreground'
                  : 'font-medium text-slate-600 hover:bg-slate-100 hover:text-slate-950',
              )}
            >
              <item.icon size={18} stroke={1.8} className="shrink-0" aria-hidden="true" />
              {item.label}
            </Link>
          ))}
        </nav>
      }
    />
  )
}
