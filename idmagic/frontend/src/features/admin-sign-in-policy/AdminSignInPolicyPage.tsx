import type {
  AdminApplicationResponse,
  AppSignInPolicyResponse,
  SignInRule,
  TenantDefaultSignInPolicy,
  TenantDefaultSignInPolicyResponse,
} from '../../types'
import { IconPencil } from '@tabler/icons-react'
import { useState } from 'react'
import { AuthenticationAPIError, tenantURL, updateTenantDefaultSignInPolicy } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import {
  DefaultPolicyFormPresentation,
  strengthLabel,
  summarizeRules,
} from '../../components/SignInPolicyForm'
import { signInPolicyFormDictionary } from '../../components/SignInPolicyForm.i18n'
import { signInRiskRuleDictionary } from '../../components/SignInRiskRuleFields.i18n'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { useDictionary } from '../../lib/i18n'
import { splitSignInRules } from '../../lib/signInRisk'
import { adminSignInPolicyDictionary } from './AdminSignInPolicyPage.i18n'

// アプリ単位のサインインポリシー一覧行。上書きの有無・警告・実効ポリシーを総合表示する。
export type SignInPolicyAppRow = {
  application: AdminApplicationResponse
  view: AppSignInPolicyResponse
}

// AdminSignInPolicyPage はテナントのサインインポリシーを総合的に扱う画面。
// 上段で全アプリ共通のデフォルトポリシーを詳細表示/編集し、下段で各アプリの上書き・実効ポリシーを一覧する。
export function AdminSignInPolicyPage({
  csrfToken,
  actorUsername,
  policy,
  apps,
  unenrolledUserCount,
}: {
  csrfToken: string
  actorUsername?: string
  policy: TenantDefaultSignInPolicy
  apps: SignInPolicyAppRow[]
  unenrolledUserCount: number
}) {
  const t = useDictionary(adminSignInPolicyDictionary)
  return (
    <AdminShell
      active="sign-in-policy"
      actorUsername={actorUsername}
      title={t.pageTitle}
      description={t.pageDescription}
    >
      <div className="grid gap-6">
        <DefaultPolicyCard
          csrfToken={csrfToken}
          policy={policy}
          unenrolledUserCount={unenrolledUserCount}
        />
        <ApplicationPolicyList apps={apps} />
      </div>
    </AdminShell>
  )
}

function DefaultPolicyCard({
  csrfToken,
  policy: initial,
  unenrolledUserCount,
}: {
  csrfToken: string
  policy: TenantDefaultSignInPolicy
  unenrolledUserCount: number
}) {
  const [rules, setRules] = useState(splitSignInRules(initial.rules))
  const rule = rules.base
  const [snapshot, setSnapshot] = useState(initial)
  const [currentUnenrolledCount, setCurrentUnenrolledCount] = useState(unenrolledUserCount)
  const [editing, setEditing] = useState(false)
  const t = useDictionary(adminSignInPolicyDictionary)
  const formText = useDictionary(signInPolicyFormDictionary)
  const riskText = useDictionary(signInRiskRuleDictionary)

  const strength = rule?.required_authn.strength ?? 'password'
  const reauth = rule?.condition.reauth_max_age_seconds
  const cidrs = rule?.condition.network_allow_cidrs ?? []

  return (
    <Card className="p-6">
      <header className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h2 className="text-base font-semibold text-slate-900">{t.defaultPolicyHeading}</h2>
          <p className="mt-1 text-sm text-slate-600">{t.defaultPolicyDescription}</p>
        </div>
        {!editing ? (
          <Button type="button" variant="outline" onClick={() => setEditing(true)}>
            <IconPencil size={16} aria-hidden="true" />
            {t.edit}
          </Button>
        ) : null}
      </header>
      <div className="mt-5">
        {currentUnenrolledCount > 0 ? (
          <Alert variant="destructive" className="mb-4">
            {t.unenrolledWarning.replace('{count}', String(currentUnenrolledCount))}
          </Alert>
        ) : null}
        {!editing ? (
          <dl className="grid gap-3 sm:grid-cols-3">
            <ReadField
              label={t.requiredAuthnStrengthFieldLabel}
              value={strengthLabel(strength, formText)}
            />
            <ReadField
              label={t.reauthTimeFieldLabel}
              value={
                reauth
                  ? t.reauthSecondsValue.replace('{seconds}', String(reauth))
                  : t.unlimitedNoReauthNotice
              }
            />
            <ReadField
              label={t.allowedNetworksFieldLabel}
              value={cidrs.length > 0 ? cidrs.join(', ') : t.noRestrictionNotice}
            />
            <ReadField
              label={t.riskRulesFieldLabel}
              value={
                rules.rest.some((rule) => rule.enabled)
                  ? summarizeRules(rules.rest, formText, riskText)
                  : riskText.actionOff
              }
            />
          </dl>
        ) : (
          <DefaultPolicyForm
            snapshot={snapshot}
            csrfToken={csrfToken}
            rule={rule}
            otherRules={rules.rest}
            onCancel={() => setEditing(false)}
            onSaved={(next) => {
              setSnapshot(next.policy)
              setRules(splitSignInRules(next.policy.rules))
              setCurrentUnenrolledCount(next.unenrolled_user_count)
              setEditing(false)
            }}
          />
        )}
      </div>
    </Card>
  )
}

function DefaultPolicyForm({
  csrfToken,
  snapshot,
  rule,
  otherRules = [],
  onCancel,
  onSaved,
}: {
  csrfToken: string
  snapshot: TenantDefaultSignInPolicy
  rule?: SignInRule
  // rule 以外の規則。リスクの規則は編集欄に写し、編集欄で表せないものは保存のときに残す。
  otherRules?: SignInRule[]
  onCancel: () => void
  onSaved: (next: TenantDefaultSignInPolicyResponse) => void
}) {
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const t = useDictionary(adminSignInPolicyDictionary)

  async function handleSubmit(rules: SignInRule[]) {
    setSaving(true)
    setError('')
    try {
      const next = await updateTenantDefaultSignInPolicy(csrfToken, rules, snapshot)
      onSaved(next)
    } catch (cause) {
      setError(
        cause instanceof AuthenticationAPIError ? cause.message : t.defaultPolicyUpdateFailedError,
      )
      setSaving(false)
    }
  }

  return (
    <DefaultPolicyFormPresentation
      rule={rule}
      otherRules={otherRules}
      onCancel={onCancel}
      onSubmit={handleSubmit}
      saving={saving}
      error={error}
    />
  )
}

function ReadField({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-lg border border-slate-200/80 bg-white/70 px-3 py-2.5">
      <dt className="text-xs text-slate-500">{label}</dt>
      <dd className="mt-0.5 text-sm font-medium text-slate-900">{value}</dd>
    </div>
  )
}

function ApplicationPolicyList({ apps }: { apps: SignInPolicyAppRow[] }) {
  const t = useDictionary(adminSignInPolicyDictionary)
  const formText = useDictionary(signInPolicyFormDictionary)
  const riskText = useDictionary(signInRiskRuleDictionary)
  return (
    <Card className="p-6">
      <header>
        <h2 className="text-base font-semibold text-slate-900">{t.applicationPolicyHeading}</h2>
        <p className="mt-1 text-sm text-slate-600">{t.applicationPolicyDescription}</p>
      </header>
      <div className="mt-5">
        {apps.length === 0 ? (
          <p className="text-sm text-slate-500">{t.noAppsNotice}</p>
        ) : (
          <div className="overflow-x-auto rounded-lg border border-slate-200">
            <table className="min-w-full divide-y divide-slate-200 text-left text-sm text-slate-700">
              <thead className="bg-slate-50 font-semibold text-slate-900">
                <tr>
                  <th className="px-4 py-2">{t.tableHeaderApplication}</th>
                  <th className="px-4 py-2">{t.tableHeaderOverride}</th>
                  <th className="px-4 py-2">{t.tableHeaderEffectivePolicy}</th>
                  <th className="px-4 py-2" />
                </tr>
              </thead>
              <tbody className="divide-y divide-slate-200">
                {apps.map(({ application, view }) => {
                  const hasOverride = (view.policy.rules ?? []).some((rule) => rule.enabled)
                  return (
                    <tr key={application.id}>
                      <td className="px-4 py-3 font-medium text-slate-900">{application.name}</td>
                      <td className="px-4 py-3">
                        {hasOverride ? (
                          <span className="inline-flex items-center gap-1.5">
                            <span className="rounded-md bg-blue-50 px-2 py-0.5 text-xs font-medium text-blue-700">
                              {t.overrideBadge}
                            </span>
                            {view.weaker_than_default ? (
                              <span className="rounded-md bg-amber-50 px-2 py-0.5 text-xs font-medium text-amber-700">
                                {t.weakerThanDefaultBadge}
                              </span>
                            ) : null}
                          </span>
                        ) : (
                          <span className="text-xs text-slate-400">{t.defaultAppliedBadge}</span>
                        )}
                      </td>
                      <td className="px-4 py-3 text-xs text-slate-600">
                        {summarizeRules(view.effective_rules ?? [], formText, riskText)}
                      </td>
                      <td className="px-4 py-3 text-right">
                        <a
                          href={tenantURL(
                            `/admin/applications/${encodeURIComponent(application.id)}/edit`,
                          )}
                          className="inline-flex items-center gap-1 text-xs font-medium text-accent-foreground hover:underline"
                        >
                          <IconPencil size={14} aria-hidden="true" />
                          {t.edit}
                        </a>
                      </td>
                    </tr>
                  )
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>
    </Card>
  )
}
