import { adminNavItems, type AdminNavKey } from '../lib/adminNav'
import { useDictionary, useLocale } from '../lib/i18n'
import { AdminNavigation } from './AdminNavigation'
import { shellDictionary } from '../lib/i18n/shell.i18n'
import { TenantConsoleShell, type TenantConsolePageProps } from './TenantConsoleShell'

export function AdminShell({ active, ...page }: TenantConsolePageProps & { active: AdminNavKey }) {
  const t = useDictionary(shellDictionary)
  const { locale } = useLocale()
  return (
    <TenantConsoleShell
      {...page}
      consoleName={t.adminConsole}
      home="/admin"
      atHome={active === 'dashboard'}
      section={adminNavItems(active, locale).find((item) => item.active)?.label}
      navigation={<AdminNavigation active={active} />}
      mobileNavigation={<AdminNavigation active={active} mobile />}
    />
  )
}
