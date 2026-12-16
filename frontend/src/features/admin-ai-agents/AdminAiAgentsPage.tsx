import { IconArrowRight } from '@tabler/icons-react'
import { Link } from '@tanstack/react-router'
import { tenantRouterPath, tenantURL } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { Card } from '../../components/ui/card'
import { useDictionary } from '../../lib/i18n'
import { adminAiAgentsDictionary } from './AdminAiAgentsPage.i18n'

type Dictionary = (typeof adminAiAgentsDictionary)['ja']

type UseCase = {
  key: string
  title: string
  description: string
  role: string
  action: string
  path: string
}

// useCases は、使い方ごとに最初に触れる既存の画面を定める (REQ-FRONTEND-009)。
function useCases(t: Dictionary): UseCase[] {
  return [
    {
      key: 'employee-ai-apps',
      title: t.employeeAiAppsTitle,
      description: t.employeeAiAppsDescription,
      role: t.employeeAiAppsRole,
      action: t.employeeAiAppsAction,
      path: '/admin/mcp-resource-servers',
    },
    {
      key: 'cross-app',
      title: t.crossAppTitle,
      description: t.crossAppDescription,
      role: t.crossAppRole,
      action: t.crossAppAction,
      path: '/admin/cross-app-access',
    },
    {
      key: 'autonomous',
      title: t.autonomousTitle,
      description: t.autonomousDescription,
      role: t.autonomousRole,
      action: t.autonomousAction,
      path: '/admin/agents/new',
    },
    {
      key: 'external-saas',
      title: t.externalSaasTitle,
      description: t.externalSaasDescription,
      role: t.externalSaasRole,
      action: t.externalSaasAction,
      path: '/admin/token-vault',
    },
  ]
}

function operations(t: Dictionary) {
  return [
    {
      key: 'approvals',
      title: t.operationsApprovals,
      description: t.operationsApprovalsDescription,
      path: '/admin/consents',
    },
    {
      key: 'inventory',
      title: t.operationsInventory,
      description: t.operationsInventoryDescription,
      path: '/admin/agents/inventory',
    },
    {
      key: 'stop',
      title: t.operationsStop,
      description: t.operationsStopDescription,
      path: '/admin/agents',
    },
    {
      key: 'audit',
      title: t.operationsAudit,
      description: t.operationsAuditDescription,
      path: '/admin/audit_events',
    },
  ]
}

// AdminAiAgentsPage は AI エージェントの入口であり、管理者に機能ではなく使い方を
// 先に選ばせる (ADR-ARCH-008)。
export function AdminAiAgentsPage({ actorUsername }: { actorUsername?: string }) {
  const t = useDictionary(adminAiAgentsDictionary)
  return (
    <AdminShell
      active="ai-agents"
      actorUsername={actorUsername}
      title={t.pageTitle}
      description={t.pageDescription}
    >
      <section aria-labelledby="ai-agent-use-cases" className="space-y-3">
        <h2 id="ai-agent-use-cases" className="text-base font-semibold text-slate-950">
          {t.useCasesHeading}
        </h2>
        <ul className="grid gap-4 md:grid-cols-2">
          {useCases(t).map((useCase) => (
            <li key={useCase.key}>
              <Card className="flex h-full flex-col gap-3 p-5">
                <h3 className="text-sm font-semibold text-slate-950">{useCase.title}</h3>
                <p className="text-sm text-slate-600">{useCase.description}</p>
                <dl className="text-xs text-slate-500">
                  <dt className="font-medium">{t.roleLabel}</dt>
                  <dd>{useCase.role}</dd>
                </dl>
                <Link
                  to={tenantRouterPath(tenantURL(useCase.path))}
                  className="mt-auto inline-flex items-center gap-1.5 self-start text-sm font-medium text-accent hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/30"
                >
                  {useCase.action}
                  <IconArrowRight size={16} aria-hidden="true" />
                </Link>
              </Card>
            </li>
          ))}
        </ul>
      </section>
      <section aria-labelledby="ai-agent-operations" className="mt-8 space-y-3">
        <h2 id="ai-agent-operations" className="text-base font-semibold text-slate-950">
          {t.operationsHeading}
        </h2>
        <Card className="divide-y divide-slate-100">
          {operations(t).map((operation) => (
            <Link
              key={operation.key}
              to={tenantRouterPath(tenantURL(operation.path))}
              className="flex items-center justify-between gap-4 px-5 py-3 hover:bg-slate-50 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/30"
            >
              <span>
                <span className="block text-sm font-medium text-slate-950">{operation.title}</span>
                <span className="block text-sm text-slate-600">{operation.description}</span>
              </span>
              <IconArrowRight size={16} className="shrink-0 text-slate-400" aria-hidden="true" />
            </Link>
          ))}
        </Card>
      </section>
    </AdminShell>
  )
}
