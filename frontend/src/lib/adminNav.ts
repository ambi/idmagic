import {
  IconActivity,
  IconApps,
  IconCertificate,
  IconCheckupList,
  IconCloudUpload,
  IconForms,
  IconKey,
  IconLayoutDashboard,
  IconListCheck,
  IconNetwork,
  IconRobot,
  IconRoute,
  IconServer,
  IconSettings,
  IconSitemap,
  IconArrowsExchange,
  IconPlugConnected,
  IconShieldLock,
  IconUsersGroup,
  IconUserShield,
  IconUsers,
} from '@tabler/icons-react'
import { tenantURL } from '../api'
import type { Locale } from './i18n'
import { shellDictionary } from '../components/shell.i18n'

export type AdminNavKey =
  | 'dashboard'
  | 'users'
  | 'groups'
  | 'ai-agents'
  | 'agents'
  | 'workflows'
  | 'access-reviews'
  | 'roles'
  | 'applications'
  | 'provisioning'
  | 'directory-connectors'
  | 'sign-in-policy'
  | 'identity-providers'
  | 'authorization'
  | 'authz-detail-types'
  | 'mcp-resource-servers'
  | 'cross-app-access'
  | 'workload-identity'
  | 'consents'
  | 'token-vault'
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

export function adminNavItems(active: AdminNavKey, locale: Locale = 'ja'): AdminNavItem[] {
  const t = shellDictionary[locale]
  const items: AdminNavItem[] = [
    {
      key: 'dashboard',
      label: t.dashboard,
      icon: IconLayoutDashboard,
      href: tenantURL('/admin'),
      active: active === 'dashboard',
    },
    {
      key: 'users',
      label: t.users,
      icon: IconUsers,
      href: tenantURL('/admin/users'),
      active: active === 'users',
    },
    {
      key: 'groups',
      label: t.groups,
      icon: IconUsersGroup,
      href: tenantURL('/admin/groups'),
      active: active === 'groups',
    },
    // AI エージェントのまとまりは、入口、四つの名詞、共通の運用、廃止までの項目の順に並べる
    // (ADR-ARCH-008、docs/modules/frontend/features/admin-console.md のサイドバー)。
    {
      key: 'ai-agents',
      label: t.aiAgentUseCases,
      icon: IconRoute,
      href: tenantURL('/admin/ai-agents'),
      active: active === 'ai-agents',
    },
    {
      key: 'mcp-resource-servers',
      label: t.connections,
      icon: IconPlugConnected,
      href: tenantURL('/admin/mcp-resource-servers'),
      active: active === 'mcp-resource-servers',
    },
    {
      key: 'cross-app-access',
      label: t.aiApps,
      icon: IconArrowsExchange,
      href: tenantURL('/admin/cross-app-access'),
      active: active === 'cross-app-access',
    },
    {
      key: 'agents',
      label: t.agentList,
      icon: IconRobot,
      href: tenantURL('/admin/agents'),
      active: active === 'agents',
    },
    // ワークロード ID 連携は Agent の資格情報が使う信頼設定なので、Agent の直後に置く。
    {
      key: 'workload-identity',
      label: t.workloadIdentity,
      icon: IconCertificate,
      href: tenantURL('/admin/workload-identity'),
      active: active === 'workload-identity',
    },
    {
      key: 'token-vault',
      label: t.externalServiceConnections,
      icon: IconKey,
      href: tenantURL('/admin/token-vault'),
      active: active === 'token-vault',
    },
    {
      key: 'consents',
      label: t.approvalsAndRecords,
      icon: IconCheckupList,
      href: tenantURL('/admin/consents'),
      active: active === 'consents',
    },
    {
      key: 'authorization',
      label: t.authorization,
      icon: IconSitemap,
      href: tenantURL('/admin/authorization/access'),
      active: active === 'authorization',
    },
    {
      key: 'authz-detail-types',
      label: t.authorizationDetailTypes,
      icon: IconForms,
      href: tenantURL('/admin/authorization-detail-types'),
      active: active === 'authz-detail-types',
    },
    {
      key: 'workflows',
      label: t.workflows,
      icon: IconActivity,
      href: tenantURL('/admin/lifecycle-workflows'),
      active: active === 'workflows',
    },
    {
      key: 'access-reviews',
      label: t.accessReviews,
      icon: IconActivity,
      href: tenantURL('/admin/access-reviews'),
      active: active === 'access-reviews',
    },
    {
      key: 'roles',
      label: t.roles,
      icon: IconUserShield,
      href: tenantURL('/admin/roles'),
      active: active === 'roles',
    },
    {
      key: 'applications',
      label: t.applications,
      icon: IconApps,
      href: tenantURL('/admin/applications'),
      active: active === 'applications',
    },
    {
      key: 'provisioning',
      label: t.provisioning,
      icon: IconCloudUpload,
      href: tenantURL('/admin/provisioning'),
      active: active === 'provisioning',
    },
    {
      key: 'directory-connectors',
      label: t.directoryConnectors,
      icon: IconServer,
      href: tenantURL('/admin/directory-connectors'),
      active: active === 'directory-connectors',
    },
    {
      key: 'sign-in-policy',
      label: t.signInPolicy,
      icon: IconShieldLock,
      href: tenantURL('/admin/sign-in-policy'),
      active: active === 'sign-in-policy',
    },
    {
      key: 'audit-events',
      label: t.auditEvents,
      icon: IconActivity,
      href: tenantURL('/admin/audit_events'),
      active: active === 'audit-events',
    },
    {
      key: 'jobs',
      label: t.jobs,
      icon: IconListCheck,
      href: tenantURL('/admin/jobs'),
      active: active === 'jobs',
    },
    {
      key: 'keys',
      label: t.signingKeys,
      icon: IconShieldLock,
      href: tenantURL('/admin/keys'),
      active: active === 'keys',
    },
    // OAuth2 クライアント / WS-Federation RP の設定は「アプリケーション」に一本化した。
    // 高度な OIDC 設定 (grant / response 種別・PAR・DPoP、作成時の認証方式) もアプリ編集画面に
    // 畳んだため、専用の低レベル client 画面は撤去した。
  ]
  items.push({
    key: 'tenant-attributes',
    label: t.userAttributes,
    icon: IconForms,
    href: tenantURL('/admin/tenant/attributes'),
    active: active === 'tenant-attributes',
  })
  items.push({
    key: 'tenant-group-attributes',
    label: t.groupAttributes,
    icon: IconForms,
    href: tenantURL('/admin/tenant/group_attributes'),
    active: active === 'tenant-group-attributes',
  })
  items.push({
    key: 'identity-providers',
    label: t.identityProviders,
    icon: IconNetwork,
    href: tenantURL('/admin/identity-providers'),
    active: active === 'identity-providers',
  })
  items.push({
    key: 'settings',
    label: t.settings,
    icon: IconSettings,
    href: tenantURL('/admin/settings'),
    active: active === 'settings',
  })
  items.push({
    key: 'api-tokens',
    label: t.apiTokens,
    icon: IconShieldLock,
    href: tenantURL('/admin/api-tokens'),
    active: active === 'api-tokens',
  })
  return items
}

type AdminNavGroupKey =
  | 'overview'
  | 'directory'
  | 'agents'
  | 'integrations'
  | 'access'
  | 'operations'

const navGroup: Record<AdminNavKey, AdminNavGroupKey> = {
  dashboard: 'overview',
  users: 'directory',
  groups: 'directory',
  'ai-agents': 'agents',
  agents: 'agents',
  workflows: 'directory',
  'access-reviews': 'directory',
  'tenant-attributes': 'directory',
  'tenant-group-attributes': 'directory',
  applications: 'integrations',
  provisioning: 'integrations',
  'directory-connectors': 'integrations',
  'token-vault': 'agents',
  'identity-providers': 'integrations',
  roles: 'access',
  'sign-in-policy': 'access',
  authorization: 'agents',
  'authz-detail-types': 'agents',
  'mcp-resource-servers': 'agents',
  'cross-app-access': 'agents',
  'workload-identity': 'agents',
  consents: 'agents',
  'api-tokens': 'access',
  'audit-events': 'operations',
  jobs: 'operations',
  keys: 'operations',
  settings: 'operations',
}

export function adminNavGroups(active: AdminNavKey, locale: Locale = 'ja') {
  const t = shellDictionary[locale]
  const items = adminNavItems(active, locale)
  const labels: Record<AdminNavGroupKey, string> = {
    overview: t.navOverview,
    directory: t.navDirectory,
    agents: t.navAgents,
    integrations: t.navIntegrations,
    access: t.navAccess,
    operations: t.navOperations,
  }
  return (Object.keys(labels) as AdminNavGroupKey[]).map((key) => ({
    key,
    label: labels[key],
    items: items.filter((item) => navGroup[item.key] === key),
  }))
}
