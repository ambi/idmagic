import { useCallback, useEffect, useState } from 'react'
import { listWorkloadTrustBundles } from '../../api'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { formSchema, requiredText, useFormValidation, when } from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import type { WorkloadTrustBundle } from '../../types'
import { adminWorkloadIdentityDictionary } from '../admin-workload-identity/AdminWorkloadIdentityPage.i18n'
import {
  type BundleFormState,
  emptyBundleForm,
  TrustBundleFormFields,
  useTrustBundleValidation,
} from '../admin-workload-identity/AdminWorkloadIdentityShared'
import { parseInlineJwks } from '../admin-workload-identity/presentation'
import type { WorkloadCredentialInput } from './workloadCredential'
import { workloadCredentialDictionary } from './workloadCredential.i18n'

export type WorkloadCredentialState = {
  source: 'existing' | 'new'
  bundleID: string
  bundle: BundleFormState
  pattern: string
}

// ワークロードの証明だけで認証できるのは spiffe の信頼設定なので、新しく作る信頼設定の種別は固定する。
export const emptyWorkloadCredential: WorkloadCredentialState = {
  source: 'existing',
  bundleID: '',
  bundle: { ...emptyBundleForm, profile: 'spiffe' },
  pattern: '',
}

// useSpiffeTrustBundles は選べる信頼設定として、有効な spiffe の信頼設定を読む。
// 無効な信頼設定は JWT-SVID を検証しないので、選択肢に出さない。
export function useSpiffeTrustBundles(enabled: boolean) {
  const [bundles, setBundles] = useState<WorkloadTrustBundle[]>()
  const [failed, setFailed] = useState(false)
  const reload = useCallback(async () => {
    setFailed(false)
    try {
      const all = await listWorkloadTrustBundles()
      setBundles(all.filter((bundle) => bundle.profile === 'spiffe' && bundle.status === 'enabled'))
    } catch {
      setFailed(true)
    }
  }, [])
  useEffect(() => {
    if (enabled && bundles === undefined) void reload()
  }, [enabled, bundles, reload])
  return { bundles, failed, reload }
}

// useWorkloadCredentialForm は入力を検査し、揃っていれば送信に使う値を返す。
export function useWorkloadCredentialForm(state: WorkloadCredentialState) {
  const wt = useDictionary(adminWorkloadIdentityDictionary)
  const existing = state.source === 'existing'
  const bundleValidation = useTrustBundleValidation(state.bundle, wt, true)
  const form = useFormValidation(
    formSchema({
      bundleID: when(existing, requiredText()),
      pattern: requiredText(LENGTH.description),
    }),
    { bundleID: state.bundleID, pattern: state.pattern },
  )
  let input: WorkloadCredentialInput | undefined
  if (form.data && existing && form.data.bundleID) {
    input = { trustBundle: { id: form.data.bundleID }, subjectPattern: form.data.pattern }
  } else if (form.data && !existing && bundleValidation.data) {
    const data = bundleValidation.data
    const jwks = parseInlineJwks(data.jwks)
    input = {
      trustBundle: {
        create: {
          name: data.name,
          profile: 'spiffe',
          trust_domain: data.trustDomain ?? '',
          ...(data.issuer ? { issuer: data.issuer } : {}),
          ...(data.jwksUri ? { jwks_uri: data.jwksUri } : {}),
          ...(jwks.ok && jwks.value ? { jwks: jwks.value } : {}),
          accepted_audiences: data.acceptedAudiences,
          max_subject_token_ttl_seconds: data.maxTtlSeconds,
        },
      },
      subjectPattern: form.data.pattern,
    }
  }
  return {
    input,
    form,
    bundleValidation,
    revealAll() {
      form.revealAll()
      if (!existing) bundleValidation.revealAll()
    },
  }
}

// WorkloadCredentialFields は信頼する発行者の選択または新規登録と、SPIFFE ID のパターンの入力である。
// disabled は送信中や緊急停止の間に立てる。bundleDone は信頼設定の段階が完了した後に立て、発行者を変えさせない。
export function WorkloadCredentialFields({
  state,
  onChange,
  validation,
  trustBundles,
  disabled,
  bundleDone,
}: {
  state: WorkloadCredentialState
  onChange: (next: WorkloadCredentialState) => void
  validation: ReturnType<typeof useWorkloadCredentialForm>
  trustBundles: ReturnType<typeof useSpiffeTrustBundles>
  disabled: boolean
  bundleDone: boolean
}) {
  const t = useDictionary(workloadCredentialDictionary)
  const wt = useDictionary(adminWorkloadIdentityDictionary)
  const { bundles, failed, reload } = trustBundles
  const noneEnabled = bundles !== undefined && bundles.length === 0

  // 選べる信頼設定がなければ、新規登録を選んだ状態にする。
  useEffect(() => {
    if (noneEnabled && state.source === 'existing' && !bundleDone) {
      onChange({ ...state, source: 'new' })
    }
  }, [noneEnabled, state, bundleDone, onChange])

  return (
    <div className="grid gap-4">
      <div className="space-y-2">
        <h2 className="text-base font-semibold">{t.heading}</h2>
        <p className="text-sm text-slate-600">{t.description}</p>
        <p className="text-sm text-slate-600">{t.requirements}</p>
      </div>
      <fieldset className="grid gap-2">
        <legend className="text-sm font-medium">{t.sourceLabel}</legend>
        <div className="flex flex-wrap gap-4 text-sm">
          {(
            [
              ['existing', t.sourceExisting],
              ['new', t.sourceNew],
            ] as const
          ).map(([value, label]) => (
            <label key={value} className="flex items-center gap-2">
              <input
                type="radio"
                name="workload-bundle-source"
                value={value}
                checked={state.source === value}
                disabled={disabled || bundleDone || (value === 'existing' && noneEnabled)}
                onChange={() => onChange({ ...state, source: value })}
              />
              {label}
            </label>
          ))}
        </div>
        {noneEnabled ? <p className="text-xs text-slate-500">{t.sourceNoneEnabled}</p> : null}
        {failed ? (
          <div className="space-y-2">
            <Alert variant="destructive">{t.bundlesLoadFailed}</Alert>
            <Button type="button" variant="outline" onClick={() => void reload()}>
              {t.bundlesRetry}
            </Button>
          </div>
        ) : null}
      </fieldset>
      {state.source === 'existing' ? (
        bundles === undefined && !failed ? (
          <p role="status" className="text-sm text-slate-600">
            {t.bundlesLoading}
          </p>
        ) : (
          <div className="grid max-w-lg gap-1.5">
            <Label htmlFor="workload-credential-bundle" required>
              {t.bundleLabel}
            </Label>
            <Select
              id="workload-credential-bundle"
              value={state.bundleID}
              disabled={disabled || bundleDone}
              onValueChange={(bundleID) => onChange({ ...state, bundleID })}
              options={[
                { value: '', label: t.bundleSelect },
                ...(bundles ?? []).map((bundle) => ({
                  value: bundle.id,
                  label: `${bundle.name}（${bundle.trust_domain}）`,
                })),
              ]}
            />
          </div>
        )
      ) : bundleDone ? null : (
        <div className="grid gap-4 md:grid-cols-2">
          <p className="text-xs text-slate-500 md:col-span-2">{t.newBundleHelp}</p>
          <TrustBundleFormFields
            form={state.bundle}
            validation={validation.bundleValidation}
            onChange={(bundle) => onChange({ ...state, bundle })}
            locked={disabled}
            profileLocked
            t={wt}
          />
        </div>
      )}
      <div className="grid gap-1.5">
        <Label htmlFor="workload-credential-pattern" required>
          {t.patternLabel}
        </Label>
        <Input
          id="workload-credential-pattern"
          value={state.pattern}
          disabled={disabled}
          placeholder={wt.subjectPatternPlaceholder}
          onChange={(event) => onChange({ ...state, pattern: event.target.value })}
          {...validation.form.fieldProps('pattern')}
        />
        <FieldError form={validation.form} name="pattern" />
        <p className="text-xs text-slate-500">{t.patternHelp}</p>
      </div>
    </div>
  )
}
