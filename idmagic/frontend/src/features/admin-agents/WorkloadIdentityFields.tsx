import { type ReactNode, useState } from 'react'
import { findGitHubRepository, tenantURL } from '../../api'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import {
  type FieldProblem,
  formSchema,
  requiredText,
  rule,
  useFormValidation,
  when,
} from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import { spiffeTrustDomain } from './SpiffeCredentialFields'
import type { WorkloadCredentialInput, WorkloadTrustBundles } from './workloadCredential'
import { workloadIdentityFieldsDictionary } from './workloadIdentityFields.i18n'
import {
  defaultSubjectFormat,
  emptySubjectValues,
  githubRepository,
  isGitHubCom,
  positiveID,
  type SubjectFormat,
  type SubjectValues,
  subjectPart,
  subjectPattern,
} from './workloadSubject'

// useWorkloadIdentityForm は、選んだワークロード ID 発行元と、その発行元の形式で組み立てる主体を
// 検査し、送信に使う値を返す (REQ-IDMANAGEMENT-119)。発行元が一つだけなら、選ばなくてもそれを使う。
export function useWorkloadIdentityForm(trustBundles: WorkloadTrustBundles) {
  const t = useDictionary(workloadIdentityFieldsDictionary)
  const [chosenID, setChosenID] = useState('')
  const [chosenFormat, setChosenFormat] = useState<SubjectFormat>()
  const [values, setValues] = useState<SubjectValues>(emptySubjectValues)
  const { bundles } = trustBundles
  const trustBundleID = chosenID || (bundles?.length === 1 ? bundles[0]!.id : '')
  const bundle = bundles?.find((item) => item.id === trustBundleID)
  const format = bundle ? (chosenFormat ?? defaultSubjectFormat(bundle)) : undefined

  const message = (text: string): FieldProblem => ({ kind: 'message', text })
  const part = (allowSlash: boolean) =>
    rule(requiredText(), (value) =>
      subjectPart(value, allowSlash)
        ? undefined
        : message(allowSlash ? t.partInvalid : t.partWithoutSlashInvalid),
    )
  const repository = rule(requiredText(), (value) =>
    githubRepository(value) ? undefined : message(t.githubRepositoryInvalid),
  )
  const id = rule(requiredText(), (value) => (positiveID(value) ? undefined : message(t.idInvalid)))
  const github = format === 'github'
  const form = useFormValidation(
    formSchema({
      trustBundleID: rule(requiredText(), () => (bundle ? undefined : message(t.providerRequired))),
      githubOwnerID: when(github, id),
      githubRepository: when(github, repository),
      githubRepositoryID: when(github, id),
      githubBranch: when(github && values.githubCondition === 'branch', part(true)),
      githubEnvironment: when(github && values.githubCondition === 'environment', part(true)),
      gitlabProjectPath: when(format === 'gitlab', part(true)),
      gitlabBranch: when(format === 'gitlab', part(true)),
      kubernetesNamespace: when(format === 'kubernetes', part(false)),
      kubernetesServiceAccount: when(format === 'kubernetes', part(false)),
      spiffeID: when(
        format === 'spiffe',
        rule(requiredText(LENGTH.description), (value) => {
          const domain = spiffeTrustDomain(value)
          if (!domain) return message(t.spiffeIdInvalid)
          return domain === bundle?.trust_domain.toLowerCase()
            ? undefined
            : message(t.spiffeDomainMismatch.replace('{trustDomain}', bundle?.trust_domain ?? ''))
        }),
      ),
      custom: when(format === 'custom', requiredText(LENGTH.description)),
    }),
    { ...values, trustBundleID },
  )
  const subject = form.data && format ? subjectPattern(format, values) : undefined
  const subjectTooLong = subject !== undefined && [...subject].length > LENGTH.description
  const input: WorkloadCredentialInput | undefined =
    bundle && subject !== undefined && !subjectTooLong
      ? {
          method: bundle.profile === 'spiffe' ? 'spiffe_jwt' : 'federated_jwt',
          trustBundleID: bundle.id,
          subjectPattern: subject,
        }
      : undefined
  return {
    form,
    input,
    bundle,
    trustBundleID,
    format,
    values,
    subject,
    subjectTooLong,
    setValues,
    setFormat: setChosenFormat,
    // 形式は発行元で決まるので、発行元を選び直したら初期値へ戻す。
    chooseTrustBundle: (next: string) => {
      setChosenID(next)
      setChosenFormat(undefined)
    },
  }
}

// WorkloadIdentityFields は、ワークロード ID 発行元の選択と、発行元の形式に合わせた主体の入力である。
// 発行元はほかのエージェントと共有するので、この画面では作らず、「ワークロード ID 発行元」のタブで登録する。
export function WorkloadIdentityFields({
  csrfToken,
  workload,
  trustBundles,
  disabled,
  locked,
}: {
  csrfToken: string
  workload: ReturnType<typeof useWorkloadIdentityForm>
  trustBundles: WorkloadTrustBundles
  disabled: boolean
  // locked は、発行元の種別に合わせたクライアントを作った後で、発行元を変えさせない状態である。
  locked: boolean
}) {
  const t = useDictionary(workloadIdentityFieldsDictionary)
  const { form, bundle, format, values } = workload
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
  // 登録は別のタブで行い、戻ったら読み直せるようにする（入力中の内容を失わせない）。
  const register = (
    <div className="flex flex-wrap items-center gap-2 text-sm">
      <a
        className="underline"
        href={tenantURL('/admin/workload-identity/new')}
        target="_blank"
        rel="noreferrer"
      >
        {t.registerProvider}
      </a>
      <Button type="button" variant="outline" size="sm" onClick={() => void trustBundles.reload()}>
        {t.providersRetry}
      </Button>
    </div>
  )
  if (trustBundles.bundles.length === 0) {
    return (
      <div role="status" className="grid gap-2 text-sm text-amber-800">
        <span>{t.providersUnregistered}</span>
        {register}
      </div>
    )
  }
  const set = (patch: Partial<SubjectValues>) => workload.setValues({ ...values, ...patch })
  const field = (
    key: Exclude<keyof SubjectValues, 'githubCondition'>,
    label: string,
    help?: string,
    placeholder?: string,
  ) => (
    <div className="grid gap-1.5">
      <Label htmlFor={`agent-subject-${key}`} required>
        {label}
      </Label>
      <Input
        id={`agent-subject-${key}`}
        value={values[key]}
        disabled={disabled}
        placeholder={placeholder}
        onChange={(event) =>
          set({
            [key]: event.target.value,
            // 前のリポジトリの ID を残すと、発行されない主体になる。
            ...(key === 'githubRepository' ? { githubOwnerID: '', githubRepositoryID: '' } : {}),
          })
        }
        {...form.fieldProps(key)}
      />
      <FieldError form={form} name={key} />
      {help ? <p className="text-xs text-slate-500">{help}</p> : null}
    </div>
  )
  return (
    <div className="grid gap-3">
      <p className="text-sm text-slate-600">{t.description}</p>
      <div className="grid gap-1.5">
        <Label htmlFor="agent-workload-provider" required>
          {t.providerLabel}
        </Label>
        <Select
          id="agent-workload-provider"
          value={workload.trustBundleID}
          onValueChange={workload.chooseTrustBundle}
          disabled={disabled || locked}
          placeholder={t.providerPlaceholder}
          options={trustBundles.bundles.map((item) => ({ value: item.id, label: item.name }))}
          {...form.fieldProps('trustBundleID')}
        />
        <FieldError form={form} name="trustBundleID" />
        {bundle ? (
          <p className="text-xs text-slate-500">
            {bundle.profile === 'spiffe'
              ? t.providerTrustDomain.replace('{trustDomain}', bundle.trust_domain)
              : t.providerIssuer.replace('{issuer}', bundle.issuer ?? '')}
          </p>
        ) : null}
        {register}
      </div>
      {bundle?.profile === 'oidc' ? (
        <fieldset className="grid gap-1.5">
          <legend className="text-sm font-medium">{t.formatLabel}</legend>
          <div className="flex flex-wrap gap-4 text-sm">
            {(
              [
                ['github', 'GitHub Actions'],
                ['gitlab', 'GitLab CI'],
                ['kubernetes', 'Kubernetes'],
                ['custom', t.formatCustom],
              ] as const
            ).map(([value, label]) => (
              <label key={value} className="flex items-center gap-2">
                <input
                  type="radio"
                  name="agent-subject-format"
                  value={value}
                  checked={format === value}
                  disabled={disabled}
                  onChange={() => workload.setFormat(value)}
                />
                {label}
              </label>
            ))}
          </div>
        </fieldset>
      ) : null}
      {format === 'github' ? (
        <>
          <GitHubRepositoryFields
            csrfToken={csrfToken}
            workload={workload}
            disabled={disabled}
            repositoryField={field(
              'githubRepository',
              t.githubRepositoryLabel,
              undefined,
              'octo-org/octo-repo',
            )}
            idFields={
              <div className="grid items-start gap-3 md:grid-cols-2">
                {field('githubOwnerID', t.githubOwnerIDLabel, undefined, '123456')}
                {field('githubRepositoryID', t.githubRepositoryIDLabel, undefined, '456789')}
              </div>
            }
          />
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
                    name="agent-subject-github-condition"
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
      {format === 'gitlab' ? (
        <div className="grid items-start gap-3 md:grid-cols-2">
          {field('gitlabProjectPath', t.gitlabProjectPathLabel, undefined, 'my-group/my-project')}
          {field('gitlabBranch', t.gitlabBranchLabel, t.gitlabTimeoutHelp, 'main')}
        </div>
      ) : null}
      {format === 'kubernetes' ? (
        <div className="grid items-start gap-3 md:grid-cols-2">
          {field('kubernetesNamespace', t.kubernetesNamespaceLabel, undefined, 'prod')}
          {field('kubernetesServiceAccount', t.kubernetesServiceAccountLabel, undefined, 'agent')}
        </div>
      ) : null}
      {format === 'spiffe'
        ? field('spiffeID', t.spiffeIdLabel, t.spiffeIdHelp, 'spiffe://example.org/agent')
        : null}
      {format === 'custom'
        ? field('custom', t.subjectLabel, t.customHelp, 'system:serviceaccount:prod:doc-agent')
        : null}
      {workload.subject !== undefined && format !== 'custom' && format !== 'spiffe' ? (
        <div className="rounded-md bg-slate-50 p-3 text-sm">
          <p className="font-medium">{t.subjectLabel}</p>
          <code id="agent-subject" className="break-all text-xs">
            {workload.subject}
          </code>
          {workload.subjectTooLong ? (
            <p className="text-xs text-red-700">
              {t.subjectTooLong.replace('{max}', String(LENGTH.description))}
            </p>
          ) : null}
        </div>
      ) : null}
    </div>
  )
}

// GitHubRepositoryFields は、リポジトリと、その所有者 ID とリポジトリ ID を入力させる。github.com の発行元では、
// 公開リポジトリの ID を GitHub から読んで入れる (REQ-IDMANAGEMENT-119)。
function GitHubRepositoryFields({
  csrfToken,
  workload,
  disabled,
  repositoryField,
  idFields,
}: {
  csrfToken: string
  workload: ReturnType<typeof useWorkloadIdentityForm>
  disabled: boolean
  repositoryField: ReactNode
  idFields: ReactNode
}) {
  const t = useDictionary(workloadIdentityFieldsDictionary)
  const [busy, setBusy] = useState(false)
  const [result, setResult] = useState<{ repository: string; found: boolean }>()
  const repository = workload.values.githubRepository.trim()
  const readable = workload.bundle !== undefined && isGitHubCom(workload.bundle)
  const current = result?.repository === repository ? result : undefined

  async function findIDs() {
    setBusy(true)
    setResult(undefined)
    try {
      const found = await findGitHubRepository(csrfToken, repository)
      // 取得の間にリポジトリを変えていたら、その ID を入れない。
      workload.setValues((values) =>
        values.githubRepository.trim() === repository
          ? {
              ...values,
              githubRepository: found.repository,
              githubOwnerID: String(found.owner_id),
              githubRepositoryID: String(found.repository_id),
            }
          : values,
      )
      setResult({ repository: found.repository, found: true })
    } catch {
      setResult({ repository, found: false })
    } finally {
      setBusy(false)
    }
  }

  return (
    <>
      {repositoryField}
      {readable ? (
        <div className="flex flex-wrap items-center gap-2">
          <Button
            type="button"
            variant="outline"
            size="sm"
            disabled={disabled || busy || !githubRepository(repository)}
            onClick={() => void findIDs()}
          >
            {busy ? t.githubFindingIDs : t.githubFindIDs}
          </Button>
          {current ? (
            <p role="status" className="text-xs text-slate-700">
              {current.found ? t.githubIDsFound : t.githubIDsUnavailable}
            </p>
          ) : null}
        </div>
      ) : null}
      {idFields}
      {!readable || current?.found === false ? (
        <p className="text-xs text-slate-500">
          {t.githubIDHelp.replace(
            '{repository}',
            githubRepository(repository) ? repository : 'octo-org/octo-repo',
          )}
        </p>
      ) : null}
    </>
  )
}
