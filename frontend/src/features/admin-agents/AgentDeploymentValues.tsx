import { CopyableValue } from '../../components/CopyableValue'
import { useDictionary } from '../../lib/i18n'
import { tenantTokenEndpoint } from '../../lib/tenantIssuer'
import { agentDeploymentValuesDictionary } from './agentDeploymentValues.i18n'

// AgentDeploymentValues は、エージェントを動かす環境に設定する値を一か所にまとめて示す
// (REQ-IDMANAGEMENT-105)。登録の完了と詳細で同じ見せ方にする。
export function AgentDeploymentValues({
  clientIDs,
  authMethod,
  resources = [],
}: {
  clientIDs: string[]
  authMethod?: string
  resources?: string[]
}) {
  const t = useDictionary(agentDeploymentValuesDictionary)
  const rows: [string, string, string[]][] = [
    ['client-id', t.clientId, clientIDs],
    ['token-endpoint', t.tokenEndpoint, [tenantTokenEndpoint()]],
    ['auth-method', t.authMethod, authMethod ? [authMethod] : []],
    ['resources', t.resources, resources],
  ]
  return (
    <section aria-labelledby="agent-deployment-heading">
      <h3 id="agent-deployment-heading" className="text-sm font-semibold">
        {t.heading}
      </h3>
      <p className="mt-1 text-xs text-slate-500">{t.help}</p>
      <dl id="agent-deployment-values" className="mt-3 grid gap-3 text-sm">
        {rows
          .filter(([, , values]) => values.length > 0)
          .map(([key, label, values]) => (
            <div key={key}>
              <dt className="font-medium">{label}</dt>
              {values.map((value) => (
                <dd key={value} className="mt-1" data-value={key}>
                  <CopyableValue value={value} copyLabel={t.copy.replace('{label}', label)} />
                </dd>
              ))}
            </div>
          ))}
      </dl>
    </section>
  )
}
