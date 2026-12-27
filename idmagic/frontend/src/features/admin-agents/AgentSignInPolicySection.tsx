import type { AgentSignInPolicyResponse, AgentSummaryResponse, SignInRule } from '../../types'
import { useState } from 'react'
import { AuthenticationAPIError, updateAgentSignInPolicy } from '../../api'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { signInRiskRuleDictionary } from '../../components/SignInRiskRuleFields.i18n'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import { useDictionary } from '../../lib/i18n'
import { splitSignInRules } from '../../lib/signInRisk'
import {
  DefaultPolicyFormPresentation,
  summarizeRules,
} from '../admin-sign-in-policy/AdminSignInPolicyPage'
import { adminSignInPolicyDictionary } from '../admin-sign-in-policy/AdminSignInPolicyPage.i18n'
import { agentSignInPolicyDictionary } from './agentSignInPolicy.i18n'

// 内部ルール名。UI には表示しないが、保存契約上ルールには名前が要る。
const OVERRIDE_RULE_NAME = 'agent-override'

// AgentSignInPolicySection は、Agent を使うユーザーに適用するサインインポリシーと、その上書きを扱う
// (REQ-IDMANAGEMENT-121)。上書きがなければテナントのデフォルトを使う。
export function AgentSignInPolicySection({
  agent,
  csrfToken,
  view: initial,
}: {
  agent: AgentSummaryResponse
  csrfToken: string
  view: AgentSignInPolicyResponse
}) {
  const t = useDictionary(agentSignInPolicyDictionary)
  const policyText = useDictionary(adminSignInPolicyDictionary)
  const riskText = useDictionary(signInRiskRuleDictionary)
  const [view, setView] = useState(initial)
  const [editing, setEditing] = useState(false)
  const [resetting, setResetting] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const overridden = view.policy.rules.length > 0
  // 上書きを始めるときは、テナントのデフォルトの値から編集する。
  const start = splitSignInRules(overridden ? view.policy.rules : view.tenant_default.rules)
  const ruleOf = (rule: SignInRule) => (overridden ? rule : { ...rule, rule_id: '' })

  async function save(rules: SignInRule[]) {
    setSaving(true)
    setError('')
    try {
      setView(await updateAgentSignInPolicy(csrfToken, agent.id, rules, view))
      setNotice(t.saved)
      setEditing(false)
      setResetting(false)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.saveFailed)
    } finally {
      setSaving(false)
    }
  }

  return (
    <Card className="mt-6 max-w-3xl space-y-4 p-5">
      <div className="flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="font-semibold">{t.heading}</h2>
          <p className="mt-1 text-sm text-slate-600">{t.help}</p>
        </div>
        {editing || agent.status === 'killed' ? null : (
          <div className="flex gap-2">
            {overridden ? (
              <Button
                type="button"
                variant="outline"
                onClick={() => {
                  setError('')
                  setResetting(true)
                }}
              >
                {t.reset}
              </Button>
            ) : null}
            <Button
              type="button"
              variant="outline"
              onClick={() => {
                setError('')
                setEditing(true)
              }}
            >
              {overridden ? t.edit : t.override}
            </Button>
          </div>
        )}
      </div>
      {view.weaker_than_default ? <Alert variant="destructive">{t.weaker}</Alert> : null}
      <dl className="grid gap-3 text-sm">
        <div>
          <dt className="font-medium">{t.effective}</dt>
          <dd className="mt-1 text-slate-700">
            {summarizeRules(view.effective_rules, policyText, riskText)}
          </dd>
          <dd className="mt-1 text-xs text-slate-500">
            {overridden ? t.sourceOverride : t.sourceDefault}
          </dd>
        </div>
        {overridden ? (
          <div>
            <dt className="font-medium">{t.tenantDefault}</dt>
            <dd className="mt-1 text-slate-700">
              {summarizeRules(view.tenant_default.rules, policyText, riskText)}
            </dd>
          </div>
        ) : null}
      </dl>
      {editing ? (
        <DefaultPolicyFormPresentation
          rule={start.base && ruleOf(start.base)}
          otherRules={start.rest.map(ruleOf)}
          ruleName={OVERRIDE_RULE_NAME}
          withEnrollment={false}
          saving={saving}
          error={error}
          onCancel={() => setEditing(false)}
          onSubmit={save}
        />
      ) : null}
      {resetting ? (
        <ConfirmActionDialog
          title={t.resetTitle}
          target={agent.name}
          description={t.resetDescription}
          confirmLabel={t.reset}
          busy={saving}
          error={error}
          onClose={() => setResetting(false)}
          onConfirm={() => void save([])}
        />
      ) : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />
    </Card>
  )
}
