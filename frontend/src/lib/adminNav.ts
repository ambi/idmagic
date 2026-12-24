import {
  IconActivity,
  IconApps,
  IconArrowsExchange,
  IconCertificate,
  IconCheckupList,
  IconCloudUpload,
  IconForms,
  IconKey,
  IconLayoutDashboard,
  IconListCheck,
  IconNetwork,
  IconPlugConnected,
  IconRobot,
  IconRoute,
  IconServer,
  IconSettings,
  IconShieldLock,
  IconUserCheck,
  IconUsers,
  IconUsersGroup,
  IconUserShield,
} from '@tabler/icons-react'
import { tenantURL } from '../api'
import type { Locale } from './i18n'
import { shellDictionary } from '../components/shell.i18n'

export type AdminNavKey =
  | 'dashboard'
  | 'users'
  | 'groups'
  | 'agents'
  | 'workflows'
  | 'access-reviews'
  | 'roles'
  | 'applications'
  | 'provisioning'
  | 'directory-connectors'
  | 'sign-in-policy'
  | 'identity-providers'
  | 'mcp-resource-servers'
  | 'mcp-gateways'
  | 'cross-app-access'
  | 'workload-identity'
  | 'consents'
  | 'upstream-oauth'
  | 'audit-events'
  | 'jobs'
  | 'keys'
  | 'tenant-attributes'
  | 'tenant-group-attributes'
  | 'settings'
  | 'api-tokens'

export type AdminNavItem = {
  key: AdminNavKey
  label: string
  icon: typeof IconUsers
  href: string
  active: boolean
}

type AdminNavGroupKey =
  | 'overview'
  | 'directory'
  | 'applications'
  | 'security'
  | 'governance'
  | 'operations'

type ShellText = (typeof shellDictionary)[Locale]

type AdminNavEntry = {
  key: AdminNavKey
  group: AdminNavGroupKey
  label: (t: ShellText) => string
  icon: typeof IconUsers
  path: string
  /** 移る画面の PageMarker の kind。省略時は admin-<key>。 */
  pageKind?: string
}

// 管理対象と業務の領域ごとに、サイドバーの表示順で並べる。項目名は移る画面のタイトルに揃える
// (REQ-FRONTEND-010、docs/modules/frontend/features/admin-console.md のサイドバー)。
const entries: readonly AdminNavEntry[] = [
  {
    key: 'dashboard',
    group: 'overview',
    label: (t) => t.dashboard,
    icon: IconLayoutDashboard,
    path: '/admin',
  },
  {
    key: 'users',
    group: 'directory',
    label: (t) => t.users,
    icon: IconUsers,
    path: '/admin/users',
  },
  {
    key: 'groups',
    group: 'directory',
    label: (t) => t.groups,
    icon: IconUsersGroup,
    path: '/admin/groups',
  },
  // Agent は自分の ID で動く非人間のアイデンティティなので、ユーザーとグループに並べる。
  {
    key: 'agents',
    group: 'directory',
    label: (t) => t.agentList,
    icon: IconRobot,
    path: '/admin/agents',
  },
  // ワークロード ID 連携は Agent の資格情報だけが使う信頼設定なので、Agent の直後に置く。
  {
    key: 'workload-identity',
    group: 'directory',
    label: (t) => t.workloadIdentity,
    icon: IconCertificate,
    path: '/admin/workload-identity',
  },
  {
    key: 'tenant-attributes',
    group: 'directory',
    label: (t) => t.userAttributes,
    icon: IconForms,
    path: '/admin/tenant/attributes',
  },
  {
    key: 'tenant-group-attributes',
    group: 'directory',
    label: (t) => t.groupAttributes,
    icon: IconForms,
    path: '/admin/tenant/group_attributes',
  },
  {
    key: 'directory-connectors',
    group: 'directory',
    label: (t) => t.directoryConnectors,
    icon: IconServer,
    path: '/admin/directory-connectors',
  },
  // OAuth2 クライアント / WS-Federation RP の設定は「アプリケーション」に一本化した。
  {
    key: 'applications',
    group: 'applications',
    label: (t) => t.applications,
    icon: IconApps,
    path: '/admin/applications',
  },
  {
    key: 'cross-app-access',
    group: 'applications',
    label: (t) => t.crossAppAccess,
    icon: IconArrowsExchange,
    path: '/admin/cross-app-access',
  },
  {
    key: 'mcp-resource-servers',
    group: 'applications',
    label: (t) => t.mcpResourceServers,
    icon: IconPlugConnected,
    path: '/admin/mcp-resource-servers',
  },
  {
    key: 'mcp-gateways',
    group: 'applications',
    label: (t) => t.mcpGateways,
    icon: IconRoute,
    path: '/admin/mcp-gateways',
  },
  {
    key: 'upstream-oauth',
    group: 'applications',
    label: (t) => t.externalServiceOAuthSettings,
    icon: IconKey,
    path: '/admin/upstream-oauth',
  },
  {
    key: 'provisioning',
    group: 'applications',
    label: (t) => t.provisioning,
    icon: IconCloudUpload,
    path: '/admin/provisioning',
  },
  {
    key: 'sign-in-policy',
    group: 'security',
    label: (t) => t.signInPolicy,
    icon: IconShieldLock,
    path: '/admin/sign-in-policy',
  },
  // 外部 IdP は、利用者の認証の信頼設定としてセキュリティに置く。
  {
    key: 'identity-providers',
    group: 'security',
    label: (t) => t.identityProviders,
    icon: IconNetwork,
    path: '/admin/identity-providers',
  },
  {
    key: 'roles',
    group: 'security',
    label: (t) => t.roles,
    icon: IconUserShield,
    path: '/admin/roles',
  },
  {
    key: 'workflows',
    group: 'governance',
    label: (t) => t.workflows,
    icon: IconRoute,
    path: '/admin/lifecycle-workflows',
    pageKind: 'admin-lifecycle-workflows',
  },
  {
    key: 'access-reviews',
    group: 'governance',
    label: (t) => t.accessReviews,
    icon: IconUserCheck,
    path: '/admin/access-reviews',
  },
  {
    key: 'consents',
    group: 'governance',
    label: (t) => t.consentsAndDelegations,
    icon: IconCheckupList,
    path: '/admin/consents',
  },
  {
    key: 'audit-events',
    group: 'operations',
    label: (t) => t.auditEvents,
    icon: IconActivity,
    path: '/admin/audit_events',
  },
  {
    key: 'jobs',
    group: 'operations',
    label: (t) => t.jobs,
    icon: IconListCheck,
    path: '/admin/jobs',
  },
  {
    key: 'keys',
    group: 'operations',
    label: (t) => t.signingKeys,
    icon: IconShieldLock,
    path: '/admin/keys',
  },
  // 管理 API を自動化に使う管理者本人のトークンなので、認証の方針ではなく運用に置く。
  {
    key: 'api-tokens',
    group: 'operations',
    label: (t) => t.apiTokens,
    icon: IconShieldLock,
    path: '/admin/api-tokens',
  },
  {
    key: 'settings',
    group: 'operations',
    label: (t) => t.settings,
    icon: IconSettings,
    path: '/admin/settings',
  },
]

export function adminNavItems(active: AdminNavKey, locale: Locale = 'ja'): AdminNavItem[] {
  const t = shellDictionary[locale]
  return entries.map((entry) => ({
    key: entry.key,
    label: entry.label(t),
    icon: entry.icon,
    href: tenantURL(entry.path),
    active: active === entry.key,
  }))
}

// adminNavPageLabels はメニューの各項目が移る画面の kind と、その項目名の対応である。
// タブの題名をメニューの項目名から作り、メニュー、パンくず、題名の名前を一か所で決める。
export function adminNavPageLabels(locale: Locale): Record<string, string> {
  const t = shellDictionary[locale]
  return Object.fromEntries(
    entries.map((entry) => [entry.pageKind ?? `admin-${entry.key}`, entry.label(t)]),
  )
}

export function adminNavGroups(active: AdminNavKey, locale: Locale = 'ja') {
  const t = shellDictionary[locale]
  const items = adminNavItems(active, locale)
  const labels: Record<AdminNavGroupKey, string> = {
    overview: t.navOverview,
    directory: t.navDirectory,
    applications: t.navApplications,
    security: t.navSecurity,
    governance: t.navGovernance,
    operations: t.navOperations,
  }
  return (Object.keys(labels) as AdminNavGroupKey[]).map((key) => ({
    key,
    label: labels[key],
    items: items.filter((_, index) => entries[index]?.group === key),
  }))
}
