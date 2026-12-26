import { tenantURL } from '../../api'
import { useDictionary } from '../../lib/i18n'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'

// AgentsTabs は、エージェントの一覧と、エージェントの認証だけが使うワークロード ID 発行元を並べる
// (REQ-WORKLOADIDENTITY-026)。
export function AgentsTabs({ current }: { current: 'agents' | 'issuers' }) {
  const t = useDictionary(adminAgentsDictionary)
  const tabs = [
    { key: 'agents', label: t.pageTitle, href: tenantURL('/admin/agents') },
    { key: 'issuers', label: t.issuersTab, href: tenantURL('/admin/workload-identity') },
  ]
  return (
    <nav aria-label={t.tabsLabel} className="mb-6 flex gap-6 border-b border-slate-200">
      {tabs.map((tab) => (
        <a
          key={tab.key}
          href={tab.href}
          aria-current={tab.key === current ? 'page' : undefined}
          className={`-mb-px border-b-2 px-1 pb-2 text-sm font-semibold ${
            tab.key === current
              ? 'border-primary text-slate-950'
              : 'border-transparent text-slate-600 hover:text-slate-950'
          }`}
        >
          {tab.label}
        </a>
      ))}
    </nav>
  )
}
