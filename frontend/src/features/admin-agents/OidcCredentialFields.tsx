import { tenantURL } from '../../api'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { formSchema, requiredText, rule, useFormValidation } from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import { oidcCredentialDictionary } from './oidcCredential.i18n'
import type { WorkloadCredentialInput, WorkloadTrustBundles } from './workloadCredential'

// useOidcCredentialForm は、選んだワークロード ID 連携先と主体のパターンを検査し、送信に使う値を
// 返す。連携先が一つだけなら、選ばなくてもそれを使う。
export function useOidcCredentialForm(
  value: { trustBundleID: string; subject: string },
  trustBundles: WorkloadTrustBundles,
) {
  const t = useDictionary(oidcCredentialDictionary)
  const only = trustBundles.bundles?.length === 1 ? trustBundles.bundles[0]!.id : ''
  const trustBundleID = value.trustBundleID || only
  const form = useFormValidation(
    formSchema({
      trustBundleID: rule(requiredText(), (id) =>
        trustBundles.bundles?.some((bundle) => bundle.id === id)
          ? undefined
          : { kind: 'message', text: t.providerRequired },
      ),
      subject: requiredText(LENGTH.description),
    }),
    { trustBundleID, subject: value.subject },
  )
  const bundle = trustBundles.bundles?.find((item) => item.id === trustBundleID)
  const input: WorkloadCredentialInput | undefined =
    form.data && bundle
      ? {
          method: 'federated_jwt',
          trustBundle: { id: bundle.id },
          subjectPattern: form.data.subject,
        }
      : undefined
  return { form, input, trustBundleID, bundle }
}

// OidcCredentialFields は、有効な oidc のワークロード ID 連携先の選択と、その発行者のトークンの
// sub に一致させるパターンの入力である。連携先はこの画面では作らず、「ワークロード ID 連携」で登録する。
export function OidcCredentialFields({
  subject,
  onSubjectChange,
  onTrustBundleChange,
  validation,
  trustBundles,
  disabled,
}: {
  subject: string
  onSubjectChange: (subject: string) => void
  onTrustBundleChange: (trustBundleID: string) => void
  validation: ReturnType<typeof useOidcCredentialForm>
  trustBundles: WorkloadTrustBundles
  disabled: boolean
}) {
  const t = useDictionary(oidcCredentialDictionary)
  const registerURL = tenantURL('/admin/workload-identity/new')
  if (trustBundles.failed) {
    return (
      <div className="space-y-2">
        <Alert variant="destructive">{t.providersLoadFailed}</Alert>
        <Button type="button" variant="outline" onClick={() => void trustBundles.reload()}>
          {t.providersRetry}
        </Button>
      </div>
    )
  }
  if (trustBundles.bundles === undefined) {
    return (
      <p role="status" className="text-sm text-slate-600">
        {t.providersLoading}
      </p>
    )
  }
  if (trustBundles.bundles.length === 0) {
    // 登録は別のタブで行い、戻ったら読み直せるようにする（入力中の内容を失わせない）。
    return (
      <div role="status" className="flex flex-wrap items-center gap-2 text-sm text-amber-800">
        <span>{t.providersUnregistered}</span>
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
    )
  }
  const { form, bundle, trustBundleID } = validation
  return (
    <div className="grid gap-3">
      <p className="text-sm text-slate-600">{t.description}</p>
      <div className="grid gap-1.5">
        <Label htmlFor="agent-oidc-provider" required>
          {t.providerLabel}
        </Label>
        <Select
          id="agent-oidc-provider"
          value={trustBundleID}
          onValueChange={onTrustBundleChange}
          disabled={disabled}
          placeholder={t.providerPlaceholder}
          options={trustBundles.bundles.map((item) => ({ value: item.id, label: item.name }))}
          {...form.fieldProps('trustBundleID')}
        />
        <FieldError form={form} name="trustBundleID" />
        {bundle?.issuer ? (
          <p className="text-xs text-slate-500">
            {t.providerIssuer.replace('{issuer}', bundle.issuer)}
          </p>
        ) : null}
      </div>
      <div className="grid gap-1.5">
        <Label htmlFor="agent-oidc-subject" required>
          {t.subjectLabel}
        </Label>
        <Input
          id="agent-oidc-subject"
          value={subject}
          disabled={disabled}
          placeholder={t.subjectPlaceholder}
          onChange={(event) => onSubjectChange(event.target.value)}
          {...form.fieldProps('subject')}
        />
        <FieldError form={form} name="subject" />
        <p className="text-xs text-slate-500">{t.subjectHelp}</p>
      </div>
    </div>
  )
}
