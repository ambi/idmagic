import { useCallback, useEffect, useState } from 'react'
import { listWorkloadTrustBundles, tenantURL } from '../../api'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { formSchema, requiredText, rule, useFormValidation } from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import type { WorkloadTrustBundle } from '../../types'
import type { SpiffeCredentialInput } from './spiffeCredential'
import { spiffeCredentialDictionary } from './spiffeCredential.i18n'

// spiffeTrustDomain は SPIFFE ID（またはそのパターン）のトラストドメインを返す。読めなければ undefined。
// トラストドメインにパターンは使えないので、* を含むものは受け付けない。
export function spiffeTrustDomain(value: string): string | undefined {
  const match = /^spiffe:\/\/([^/]+)(\/.*)?$/i.exec(value.trim())
  if (!match || match[1]!.includes('*')) return undefined
  return match[1]!.toLowerCase()
}

// useSpiffeTrustBundles は有効な spiffe の信頼設定を読む。無効な信頼設定は JWT-SVID を
// 検証しないので、対応先に使わない。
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

// useSpiffeCredentialForm は SPIFFE ID を検査し、トラストドメインの ワークロード ID 連携先が見つかれば
// 送信に使う値を返す。
export function useSpiffeCredentialForm(
  spiffeID: string,
  trustBundles: ReturnType<typeof useSpiffeTrustBundles>,
) {
  const t = useDictionary(spiffeCredentialDictionary)
  const form = useFormValidation(
    formSchema({
      spiffeID: rule(requiredText(LENGTH.description), (value) =>
        spiffeTrustDomain(value) ? undefined : { kind: 'message', text: t.spiffeIdInvalid },
      ),
    }),
    { spiffeID },
  )
  const trustDomain = form.data ? spiffeTrustDomain(form.data.spiffeID) : undefined
  const bundle = trustDomain
    ? trustBundles.bundles?.find((item) => item.trust_domain.toLowerCase() === trustDomain)
    : undefined
  const input: SpiffeCredentialInput | undefined =
    form.data && bundle
      ? { trustBundleID: bundle.id, subjectPattern: form.data.spiffeID }
      : undefined
  return { form, input, trustDomain, bundle }
}

// SpiffeCredentialFields は SPIFFE ID の入力と、そのトラストドメインを検証する ワークロード ID 連携先の表示である。
// ワークロード ID 連携先はこの画面では作らず、「ワークロード ID 連携」で登録する。
export function SpiffeCredentialFields({
  spiffeID,
  onChange,
  validation,
  trustBundles,
  disabled,
}: {
  spiffeID: string
  onChange: (spiffeID: string) => void
  validation: ReturnType<typeof useSpiffeCredentialForm>
  trustBundles: ReturnType<typeof useSpiffeTrustBundles>
  disabled: boolean
}) {
  const t = useDictionary(spiffeCredentialDictionary)
  const { trustDomain, bundle } = validation
  const registerURL = tenantURL('/admin/workload-identity/new')
  return (
    <div className="grid gap-3">
      <p className="text-sm text-slate-600">{t.description}</p>
      <div className="grid gap-1.5">
        <Label htmlFor="agent-spiffe-id" required>
          {t.spiffeIdLabel}
        </Label>
        <Input
          id="agent-spiffe-id"
          value={spiffeID}
          disabled={disabled}
          placeholder={t.spiffeIdPlaceholder}
          onChange={(event) => onChange(event.target.value)}
          {...validation.form.fieldProps('spiffeID')}
        />
        <FieldError form={validation.form} name="spiffeID" />
        <p className="text-xs text-slate-500">{t.spiffeIdHelp}</p>
      </div>
      {trustBundles.failed ? (
        <div className="space-y-2">
          <Alert variant="destructive">{t.providersLoadFailed}</Alert>
          <Button type="button" variant="outline" onClick={() => void trustBundles.reload()}>
            {t.providersRetry}
          </Button>
        </div>
      ) : trustBundles.bundles === undefined ? (
        <p role="status" className="text-sm text-slate-600">
          {t.providersLoading}
        </p>
      ) : trustDomain && bundle ? (
        <p role="status" className="text-sm text-slate-600">
          {t.trustDomainMatched
            .replace('{trustDomain}', trustDomain)
            .replace('{name}', bundle.name)}
        </p>
      ) : trustDomain ? (
        // 登録は別のタブで行い、戻ったら読み直せるようにする（入力中の内容を失わせない）。
        <div role="status" className="flex flex-wrap items-center gap-2 text-sm text-amber-800">
          <span>{t.trustDomainUnregistered.replace('{trustDomain}', trustDomain)}</span>
          <a className="underline" href={registerURL} target="_blank" rel="noreferrer">
            {t.registerProvider}
          </a>
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void trustBundles.reload()}
          >
            {t.providersRetry}
          </Button>
        </div>
      ) : null}
    </div>
  )
}
