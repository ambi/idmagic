import { IconChevronDown, IconLogout, IconUserCircle } from '@tabler/icons-react'
import { Link } from '@tanstack/react-router'
import type { ReactNode } from 'react'
import { logout } from '../api'
import { useDictionary } from '../lib/i18n'
import { Brand } from './Brand'
import { useAdminBranding } from './AdminTheme'
import { LanguageSwitcher } from './LanguageSwitcher'
import { shellDictionary } from './shell.i18n'
import { ResourceListToolbar, type ResourceListOptions } from './ResourceListToolbar'

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from './ui/dropdown-menu'

// TenantConsolePageProps は、どのコンソールでも各画面が渡す値である。
export type TenantConsolePageProps = {
  actorUsername?: string
  title: string
  description?: string
  actions?: ReactNode
  list?: ResourceListOptions
  children: ReactNode
}

type TenantConsoleShellProps = TenantConsolePageProps & {
  consoleName: string
  // home はブランドとパンくずの起点が移る画面で、atHome はその画面自身を表す。
  home: '/admin' | '/gateway/servers'
  atHome?: boolean
  // section はパンくずに示す現在のメニューの項目名である。
  section?: string
  navigation: ReactNode
  mobileNavigation: ReactNode
}

// TenantConsoleShell は、テナントの管理者が使うコンソール（管理コンソールとゲートウェイ コンソール）の共通の枠である。
export function TenantConsoleShell({
  consoleName,
  home,
  atHome = false,
  section,
  navigation,
  mobileNavigation,
  actorUsername,
  title,
  description,
  actions,
  list,
  children,
}: TenantConsoleShellProps) {
  const branding = useAdminBranding()
  const t = useDictionary(shellDictionary)
  return (
    <div className="app-surface">
      <header className="app-header">
        <div className="flex h-16 items-center justify-between px-5 lg:px-7">
          <div className="flex items-center gap-5">
            {mobileNavigation}
            <Link
              to={home}
              aria-current={atHome ? 'page' : undefined}
              aria-label={consoleName}
              className="rounded-md focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/30"
            >
              <Brand compact productName={branding.product_name} logoURL={branding.logo_url} />
            </Link>
            <div className="hidden h-4 w-px bg-slate-200 sm:block" />
            <span className="hidden text-sm font-medium text-slate-500 sm:inline">
              {consoleName}
            </span>
          </div>
          <div className="flex items-center gap-2">
            <LanguageSwitcher />
            <DropdownMenu>
              <DropdownMenuTrigger
                render={
                  <button
                    type="button"
                    className="flex items-center gap-3 rounded-md px-2 py-1.5 text-left transition-colors hover:bg-slate-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/30"
                    aria-label={t.accountMenu}
                  />
                }
              >
                <div className="hidden text-right sm:block">
                  <p className="text-sm font-semibold text-slate-800">
                    {actorUsername ?? 'administrator'}
                  </p>
                  <p className="text-xs text-slate-500">{t.organizationAdministrator}</p>
                </div>
                <span className="flex size-9 items-center justify-center rounded-full bg-primary text-sm font-semibold text-primary-foreground">
                  {(actorUsername ?? 'A').slice(0, 1).toUpperCase()}
                </span>
                <IconChevronDown size={15} className="text-slate-400" aria-hidden="true" />
              </DropdownMenuTrigger>
              <DropdownMenuContent align="end">
                <DropdownMenuLabel>
                  <p className="text-xs font-medium text-slate-500">{t.signedInAs}</p>
                  <p className="mt-0.5 text-sm font-semibold text-slate-900">
                    {actorUsername ?? 'administrator'}
                  </p>
                </DropdownMenuLabel>
                <DropdownMenuSeparator className="my-1 h-px bg-slate-200" />
                {/* 認証オーディエンス境界をまたぐため preload を無効化する。
                  intent preload で /account loader が走ると account セッション未確立時に
                  OIDC ログインへ画面遷移してしまう (hover だけで遷移する不具合)。 */}
                <DropdownMenuItem render={<Link to="/account" preload={false} />}>
                  <IconUserCircle size={17} aria-hidden="true" />
                  {t.accountPortal}
                </DropdownMenuItem>
                <DropdownMenuSeparator className="my-1 h-px bg-slate-200" />
                <DropdownMenuItem
                  nativeButton
                  render={
                    <button
                      type="button"
                      onClick={() => {
                        void logout('admin')
                      }}
                      className="w-full text-left text-red-700"
                    />
                  }
                >
                  <IconLogout size={17} aria-hidden="true" />
                  {t.signOut}
                </DropdownMenuItem>
              </DropdownMenuContent>
            </DropdownMenu>
          </div>
        </div>
      </header>

      <div className="grid min-h-[calc(100vh-4rem)] lg:grid-cols-[264px_minmax(0,1fr)]">
        <aside className="app-sidebar sticky top-16 h-[calc(100dvh-4rem)] overflow-y-auto">
          {navigation}
        </aside>

        <main className="app-main">
          <div className="app-content max-w-[1500px]">
            <div className="flex flex-wrap items-start justify-between gap-4">
              <div>
                <nav aria-label={t.breadcrumb}>
                  <ol className="flex items-center gap-2 text-xs font-semibold text-slate-500">
                    {atHome ? (
                      <li aria-current="page">{consoleName}</li>
                    ) : (
                      <>
                        <li>
                          <Link to={home} className="hover:text-accent-foreground hover:underline">
                            {consoleName}
                          </Link>
                        </li>
                        <li aria-hidden="true">/</li>
                        <li aria-current="page">{section ?? title}</li>
                      </>
                    )}
                  </ol>
                </nav>
                <h1 className="app-page-title mt-2">{title}</h1>
                {description ? (
                  <p className="mt-2 max-w-[70ch] text-sm text-slate-600">{description}</p>
                ) : null}
              </div>
              {actions ? <div className="flex items-center gap-2">{actions}</div> : null}
            </div>
            {list ? <ResourceListToolbar {...list} /> : null}
            {children}
          </div>
        </main>
      </div>
    </div>
  )
}
