import { type ReactNode, useState } from 'react'
import { discoverWorkloadIssuerMetadata, tenantURL } from '../../api'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import {
  type FieldProblem,
  formSchema,
  requiredText,
  requiredUrl,
  rule,
  useFormValidation,
  when,
} from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import { spiffeTrustDomain } from './SpiffeCredentialFields'
import type { WorkloadCredentialInput, useAllWorkloadTrustBundles } from './workloadCredential'
import { workloadPresetDictionary } from './workloadPreset.i18n'
import {
  githubName,
  type PresetValues,
  positiveID,
  presetTarget,
  resolveTrustBundle,
  subjectPart,
  trustBundleRegistration,
  type WorkloadPreset,
} from './workloadPresets'

type AllTrustBundles = ReturnType<typeof useAllWorkloadTrustBundles>

// useWorkloadPresetForm は発行元のプリセットの入力を検査し、組み立てた主体、使う信頼設定、
// 送信に使う値を返す (REQ-IDMANAGEMENT-118)。同じ発行元の信頼設定が使えなければ input を返さない。
export function useWorkloadPresetForm(
  preset: WorkloadPreset | undefined,
  values: PresetValues,
  trustBundles: AllTrustBundles,
  tenantIssuer: string,
) {
  const t = useDictionary(workloadPresetDictionary)
  const message = (text: string): FieldProblem => ({ kind: 'message', text })
  const part = (allowSlash: boolean) =>
    rule(requiredText(), (value) =>
      subjectPart(value, allowSlash)
        ? undefined
        : message(allowSlash ? t.partInvalid : t.partWithoutSlashInvalid),
    )
  const name = rule(requiredText(), (value) =>
    githubName(value) ? undefined : message(t.githubNameInvalid),
  )
  const id = rule(requiredText(), (value) => (positiveID(value) ? undefined : message(t.idInvalid)))
  const github = preset === 'github'
  const gitlab = preset === 'gitlab'
  const kubernetes = preset === 'kubernetes'
  const spiffe = preset === 'spiffe'
  const spiffeDomain = spiffe ? spiffeTrustDomain(values.spiffeID) : undefined
  // SPIFFE の信頼設定がまだないときだけ、作る信頼設定の鍵の URL を求める。
  const spiffeTarget = spiffe ? presetTarget('spiffe', values, spiffeDomain) : undefined
  const spiffeNeedsJwks =
    spiffeTarget !== undefined &&
    trustBundles.bundles !== undefined &&
    resolveTrustBundle(spiffeTarget, trustBundles.bundles).kind === 'create'
  const form = useFormValidation(
    formSchema({
      githubOwner: when(github, name),
      githubOwnerID: when(github, id),
      githubRepository: when(github, name),
      githubRepositoryID: when(github, id),
      githubBranch: when(github && values.githubCondition === 'branch', part(true)),
      githubEnvironment: when(github && values.githubCondition === 'environment', part(true)),
      gitlabIssuer: when(gitlab, requiredUrl({ https: true })),
      gitlabJwksURI: when(gitlab, requiredUrl({ https: true })),
      gitlabProjectPath: when(gitlab, part(true)),
      gitlabBranch: when(gitlab, part(true)),
      kubernetesIssuer: when(kubernetes, requiredUrl({ https: true })),
      kubernetesJwksURI: when(kubernetes, requiredUrl({ https: true })),
      kubernetesNamespace: when(kubernetes, part(false)),
      kubernetesServiceAccount: when(kubernetes, part(false)),
      spiffeID: when(
        spiffe,
        rule(requiredText(LENGTH.description), (value) =>
          spiffeTrustDomain(value) ? undefined : message(t.spiffeIdInvalid),
        ),
      ),
      spiffeJwksURI: when(spiffeNeedsJwks, requiredUrl({ https: true })),
    }),
    values,
  )
  const target = preset && form.data ? presetTarget(preset, values, spiffeDomain) : undefined
  const subjectTooLong =
    target !== undefined && [...target.subjectPattern].length > LENGTH.description
  const resolution =
    target && trustBundles.bundles ? resolveTrustBundle(target, trustBundles.bundles) : undefined
  let input: WorkloadCredentialInput | undefined
  if (target && resolution && !subjectTooLong && resolution.kind !== 'unusable') {
    input = {
      method: target.profile === 'spiffe' ? 'spiffe_jwt' : 'federated_jwt',
      trustBundle:
        resolution.kind === 'existing'
          ? { id: resolution.bundle.id }
          : { register: trustBundleRegistration(target, tenantIssuer) },
      subjectPattern: target.subjectPattern,
    }
  }
  return { form, target, resolution, input, subjectTooLong }
}

export type WorkloadPresetForm = ReturnType<typeof useWorkloadPresetForm>

// WorkloadPresetFields は発行元のプリセットの入力欄、組み立てた主体、使うワークロード ID 連携先を示す。
export function WorkloadPresetFields({
  csrfToken,
  preset,
  values,
  onChange,
  validation,
  trustBundles,
  disabled,
}: {
  csrfToken: string
  preset: WorkloadPreset
  values: PresetValues
  onChange: (next: PresetValues) => void
  validation: WorkloadPresetForm
  trustBundles: AllTrustBundles
  disabled: boolean
}) {
  const t = useDictionary(workloadPresetDictionary)
  const { form } = validation
  const set = (patch: Partial<PresetValues>) => onChange({ ...values, ...patch })
  const field = (
    key: keyof PresetValues & keyof NonNullable<typeof form.data>,
    label: string,
    help?: string,
    placeholder?: string,
  ) => (
    <div className="grid gap-1.5">
      <Label htmlFor={`agent-preset-${key}`} required>
        {label}
      </Label>
      <Input
        id={`agent-preset-${key}`}
        value={String(values[key])}
        disabled={disabled}
        placeholder={placeholder}
        onChange={(event) => set({ [key]: event.target.value })}
        {...form.fieldProps(key)}
      />
      <FieldError form={form} name={key} />
      {help ? <p className="text-xs text-slate-500">{help}</p> : null}
    </div>
  )
  return (
    <div className="grid gap-3">
      <p className="text-sm text-slate-600">{t.presetDescription}</p>
      {preset === 'github' ? (
        <>
          <div className="grid items-start gap-3 md:grid-cols-2">
            {field('githubOwner', t.githubOwnerLabel, undefined, 'octo-org')}
            {field('githubOwnerID', t.githubOwnerIDLabel, undefined, '123456')}
            {field('githubRepository', t.githubRepositoryLabel, undefined, 'octo-repo')}
            {field('githubRepositoryID', t.githubRepositoryIDLabel, undefined, '456789')}
          </div>
          <p className="text-xs text-slate-500">{t.githubIDHelp}</p>
          <p className="text-xs text-slate-500">{t.githubSubjectFormatHelp}</p>
          <fieldset className="grid gap-1.5">
            <legend className="text-sm font-medium">{t.githubConditionLabel}</legend>
            <div className="flex gap-4 text-sm">
              {(
                [
                  ['branch', t.githubConditionBranch],
                  ['environment', t.githubConditionEnvironment],
                ] as const
              ).map(([value, label]) => (
                <label key={value} className="flex items-center gap-2">
                  <input
                    type="radio"
                    name="agent-preset-github-condition"
                    value={value}
                    checked={values.githubCondition === value}
                    disabled={disabled}
                    onChange={() => set({ githubCondition: value })}
                  />
                  {label}
                </label>
              ))}
            </div>
          </fieldset>
          {values.githubCondition === 'branch'
            ? field('githubBranch', t.githubBranchLabel, t.githubBranchHelp, 'main')
            : field('githubEnvironment', t.githubEnvironmentLabel, undefined, 'production')}
        </>
      ) : null}
      {preset === 'gitlab' ? (
        <>
          {field('gitlabIssuer', t.issuerLabel)}
          <JwksField
            csrfToken={csrfToken}
            issuer={values.gitlabIssuer}
            field={field('gitlabJwksURI', t.jwksURILabel)}
            onApply={(gitlabJwksURI) => set({ gitlabJwksURI })}
            disabled={disabled}
          />
          {field('gitlabProjectPath', t.gitlabProjectPathLabel, undefined, 'my-group/my-project')}
          {field('gitlabBranch', t.gitlabBranchLabel, t.gitlabTimeoutHelp, 'main')}
        </>
      ) : null}
      {preset === 'kubernetes' ? (
        <>
          {field('kubernetesIssuer', t.issuerLabel, undefined, 'https://oidc.example.com/cluster')}
          <JwksField
            csrfToken={csrfToken}
            issuer={values.kubernetesIssuer}
            field={field('kubernetesJwksURI', t.jwksURILabel)}
            onApply={(kubernetesJwksURI) => set({ kubernetesJwksURI })}
            disabled={disabled}
          />
          <div className="grid items-start gap-3 md:grid-cols-2">
            {field('kubernetesNamespace', t.kubernetesNamespaceLabel, undefined, 'prod')}
            {field('kubernetesServiceAccount', t.kubernetesServiceAccountLabel, undefined, 'agent')}
          </div>
        </>
      ) : null}
      {preset === 'spiffe' ? (
        <>
          {field('spiffeID', t.spiffeIdLabel, undefined, 'spiffe://example.org/ns/prod/sa/agent')}
          {validation.resolution?.kind === 'create'
            ? field('spiffeJwksURI', t.jwksURILabel, t.spiffeJwksHelp)
            : null}
        </>
      ) : null}
      <PresetStatus validation={validation} trustBundles={trustBundles} />
    </div>
  )
}

// JwksField は JWKS の URL の欄と、発行者の Discovery 文書から URL を読み込む操作である。
function JwksField({
  csrfToken,
  issuer,
  field,
  onApply,
  disabled,
}: {
  csrfToken: string
  issuer: string
  field: ReactNode
  onApply: (jwksURI: string) => void
  disabled: boolean
}) {
  const t = useDictionary(workloadPresetDictionary)
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)
  async function discover() {
    setBusy(true)
    setFailed(false)
    try {
      onApply((await discoverWorkloadIssuerMetadata(csrfToken, issuer.trim())).jwks_uri)
    } catch {
      setFailed(true)
    } finally {
      setBusy(false)
    }
  }
  return (
    <div className="grid gap-1.5">
      {field}
      <div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={busy || disabled || !issuer.trim().startsWith('https://')}
          onClick={() => void discover()}
        >
          {busy ? t.discoveringJwks : t.discoverJwks}
        </Button>
      </div>
      {failed ? <Alert variant="destructive">{t.discoverFailed}</Alert> : null}
    </div>
  )
}

// PresetStatus は組み立てた主体と、検証に使うワークロード ID 連携先の判定を示す。
function PresetStatus({
  validation,
  trustBundles,
}: {
  validation: WorkloadPresetForm
  trustBundles: AllTrustBundles
}) {
  const t = useDictionary(workloadPresetDictionary)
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
  const { target, resolution, subjectTooLong } = validation
  if (!target || !resolution) return null
  const providerURL = (id: string) =>
    tenantURL(`/admin/workload-identity/${encodeURIComponent(id)}`)
  return (
    <div className="grid gap-2 rounded-md bg-slate-50 p-3 text-sm">
      <div>
        <p className="font-medium">{t.subjectLabel}</p>
        <code id="agent-preset-subject" className="break-all text-xs">
          {target.subjectPattern}
        </code>
        {subjectTooLong ? (
          <p className="text-xs text-red-700">
            {t.subjectTooLong.replace('{max}', String(LENGTH.description))}
          </p>
        ) : null}
      </div>
      {resolution.kind === 'existing' ? (
        <p role="status" id="agent-preset-provider">
          {t.providerExisting.replace('{name}', resolution.bundle.name)}
        </p>
      ) : resolution.kind === 'create' ? (
        <p role="status" id="agent-preset-provider">
          {t.providerCreate.replace('{name}', target.providerName)}
        </p>
      ) : (
        <div role="alert" id="agent-preset-provider" className="text-amber-800">
          <span>
            {(resolution.reason === 'disabled' ? t.providerDisabled : t.providerProfile).replace(
              '{name}',
              resolution.bundle.name,
            )}
          </span>{' '}
          <a
            className="underline"
            href={providerURL(resolution.bundle.id)}
            target="_blank"
            rel="noreferrer"
          >
            {t.openProvider}
          </a>{' '}
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={() => void trustBundles.reload()}
          >
            {t.providersRetry}
          </Button>
        </div>
      )}
    </div>
  )
}
