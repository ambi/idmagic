import type { WagProviderResponse, WorkloadTrustBundleProfile } from '../../types'
import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useState } from 'react'
import { AuthenticationAPIError, registerWorkloadTrustBundle } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { workloadIdentityListURL } from '../../lib/workloadIdentityNavigation'
import { useDictionary } from '../../lib/i18n'
import { adminWorkloadIdentityDictionary } from './AdminWorkloadIdentityPage.i18n'
import { TrustBundleFormFields, useTrustBundleValidation } from './AdminWorkloadIdentityShared'
import { WagProviderForm } from './AdminWagProviders'
import { wagDictionary } from './Wag.i18n'
import { parseInlineJwks } from './presentation'
import { tenantIssuer } from '../../lib/tenantIssuer'
import { templateForm, type TrustBundleTemplate } from './trustBundleTemplates'
import { IssuerMetadataAssistance } from './IssuerMetadataAssistance'

// 登録では四つの種類を一つの欄で選ばせ、種類に要る入力欄だけを示す (REQ-WORKLOADIDENTITY-024)。
export function AdminWorkloadTrustBundleCreatePage({
  csrfToken,
  actorUsername,
}: {
  csrfToken: string
  actorUsername?: string
}) {
  const [form, setForm] = useState(() => templateForm('none', ''))
  // wagProfile は WAG の種類を選んでいる間だけ値を持つ。ほかの種類は form.profile が持つ。
  const [wagProfile, setWagProfile] = useState<WagProviderResponse['profile']>()
  const [template, setTemplate] = useState<TrustBundleTemplate | 'none'>('none')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const t = useDictionary(adminWorkloadIdentityDictionary)
  const wag = useDictionary(wagDictionary)
  const spiffe = form.profile === 'spiffe'
  const validation = useTrustBundleValidation(form, t, true)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setError('')
    const data = validation.data
    if (!data) {
      validation.revealAll()
      return
    }
    const jwks = parseInlineJwks(data.jwks ?? '')
    setSaving(true)
    try {
      await registerWorkloadTrustBundle(csrfToken, {
        name: data.name,
        profile: form.profile,
        trust_domain: data.trustDomain ?? '',
        ...(data.issuer ? { issuer: data.issuer } : {}),
        ...(data.jwksUri ? { jwks_uri: data.jwksUri } : {}),
        ...(jwks.ok && jwks.value ? { jwks: jwks.value } : {}),
        accepted_audiences: data.acceptedAudiences,
        max_subject_token_ttl_seconds: data.maxTtlSeconds,
        include_subject_in_tokens: form.includeSubjectInTokens,
      })
      window.location.assign(workloadIdentityListURL())
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.saveFailedError)
      setSaving(false)
    }
  }

  return (
    <AdminShell
      active="agents"
      actorUsername={actorUsername}
      title={t.registerTrustBundleTitle}
      description={t.pageDescription}
      actions={
        <Button
          variant="outline"
          nativeButton={false}
          render={<a href={workloadIdentityListURL()} />}
        >
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.backToList}
        </Button>
      }
    >
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Card className="w-full admin-form space-y-4 p-4">
        <div className="flex flex-col gap-1.5">
          <Label htmlFor="profile" required>
            {t.profileLabel}
          </Label>
          <Select
            id="profile"
            value={wagProfile ?? form.profile}
            disabled={saving}
            aria-label={t.profileLabel}
            options={[
              { value: 'oidc', label: t.profileOidc },
              { value: 'spiffe', label: t.profileSpiffe },
              { value: 'wag', label: wag.generic },
              { value: 'claude_managed_agents', label: wag.claude },
            ]}
            onValueChange={(value) => {
              if (value === 'wag' || value === 'claude_managed_agents') {
                setWagProfile(value)
                return
              }
              setWagProfile(undefined)
              setForm({ ...form, profile: value as WorkloadTrustBundleProfile })
            }}
          />
          {wagProfile ? null : (
            <p className="text-xs leading-5 text-slate-500">
              {spiffe ? t.profileSpiffeHelp : t.profileOidcHelp}
            </p>
          )}
        </div>
        {wagProfile ? (
          <WagProviderForm csrfToken={csrfToken} profile={wagProfile} />
        ) : (
          <form className="grid items-start gap-4 md:grid-cols-2" onSubmit={handleSubmit}>
            <fieldset className="grid gap-2 md:col-span-2">
              <legend className="mb-1 text-sm font-medium">{t.templateLabel}</legend>
              <p className="text-xs leading-5 text-slate-500">{t.templateHelp}</p>
              <div className="flex flex-wrap gap-4 text-sm">
                {(
                  [
                    ['none', t.templateNone],
                    ['github', 'GitHub Actions'],
                    ['gitlab', 'GitLab CI'],
                    ['kubernetes', 'Kubernetes'],
                    ['spiffe', 'SPIFFE'],
                  ] as const
                ).map(([value, label]) => (
                  <label key={value} className="flex items-center gap-2">
                    <input
                      type="radio"
                      name="trust-bundle-template"
                      value={value}
                      checked={template === value}
                      disabled={saving}
                      onChange={() => {
                        setTemplate(value)
                        setForm(templateForm(value, tenantIssuer()))
                      }}
                    />
                    {label}
                  </label>
                ))}
              </div>
            </fieldset>
            <TrustBundleFormFields
              form={form}
              validation={validation}
              onChange={setForm}
              locked={false}
              t={t}
            />
            <IssuerMetadataAssistance
              csrfToken={csrfToken}
              issuer={form.issuer}
              disabled={saving}
              onApply={(jwksUri) =>
                setForm((previous) => ({ ...previous, jwksSource: 'uri', jwksUri }))
              }
            />
            <div className="flex gap-2.5 md:col-span-2">
              <Button type="submit" disabled={saving || !validation.data}>
                {t.register}
              </Button>
              <Button
                variant="outline"
                nativeButton={false}
                render={<a href={workloadIdentityListURL()} />}
              >
                {t.cancel}
              </Button>
            </div>
          </form>
        )}
      </Card>
    </AdminShell>
  )
}
