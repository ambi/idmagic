import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useMemo, useRef, useState } from 'react'
import {
  AuthenticationAPIError,
  bindAdminAgentCredential,
  createAdminAgentKeyClient,
  registerAdminAgent,
  tenantURL,
} from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { CharacterCount } from '../../components/CharacterCount'
import { CopyableValue } from '../../components/CopyableValue'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import {
  formSchema,
  optionalText,
  requiredText,
  requiredUrl,
  useFormValidation,
  when,
} from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import type { McpResourceServer } from '../../types'
import { agentCreateFlowDictionary } from './agentCreateFlow.i18n'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { OwnerSelect } from './AdminAgentsShared'
import { parsePublicKey } from './publicKey'
import { type KeySource, PublicKeyFields } from './PublicKeyFields'
import {
  prepareWorkloadCredential,
  useAllWorkloadTrustBundles,
  useWorkloadTrustBundles,
  type WorkloadProgress,
} from './workloadCredential'
import { OidcCredentialFields, useOidcCredentialForm } from './OidcCredentialFields'
import { oidcCredentialDictionary } from './oidcCredential.i18n'
import { useWorkloadPresetForm, WorkloadPresetFields } from './WorkloadPresetFields'
import { workloadPresetDictionary } from './workloadPreset.i18n'
import {
  emptyPresetValues,
  type PresetValues,
  presetExample,
  PRESET_MAX_TTL_SECONDS,
  type WorkloadPreset,
} from './workloadPresets'

// CIBA の承認の依頼に要るスコープ。資格情報の画面のデフォルトと揃える。
const APPROVAL_SCOPES = ['openid', 'profile']

// X.509-SVID に対応したら、spiffe の中で SVID の種類を選ばせる (issue #142)。
type AuthMethod = WorkloadPreset | 'key' | 'oidc' | 'later'

const PRESETS: readonly WorkloadPreset[] = ['github', 'gitlab', 'kubernetes', 'spiffe']

function isPreset(method: AuthMethod): method is WorkloadPreset {
  return (PRESETS as readonly string[]).includes(method)
}

// 配置先へ渡す token_endpoint_auth_method の値。「後で設定する」ではクライアントを作らないので示さない。
const AUTH_METHOD_VALUES: Record<AuthMethod, string> = {
  github: 'federated_jwt',
  gitlab: 'federated_jwt',
  kubernetes: 'federated_jwt',
  spiffe: 'spiffe_jwt',
  key: 'private_key_jwt',
  oidc: 'federated_jwt',
  later: '',
}

// Progress は完了した段階の結果である。再試行は未完了の段階だけを呼ぶ (REQ-IDMANAGEMENT-105)。
// ワークロードで認証する手段では、信頼設定と関連付けの段階が加わる。
type Progress = WorkloadProgress & { agentID?: string }

// AdminAgentCreatePage はエージェントの登録と認証の準備を一つの送信で行う。選んだ接続先には割当を作らず、
// 完了の画面から各接続先の画面へ案内する (REQ-IDMANAGEMENT-105、REQ-OAUTH2-119)。発行元の
// プリセットは、同じ発行元の信頼設定を使い、なければ登録と同時に作る (REQ-IDMANAGEMENT-118)。
// 登録画面は自律ジョブの準備に絞り、区分は autonomous で登録する。
export function AdminAgentCreatePage({
  csrfToken,
  actorUsername,
  resourceServers = [],
}: {
  csrfToken: string
  actorUsername?: string
  resourceServers?: McpResourceServer[]
}) {
  const listPath = tenantURL('/admin/agents')
  const t = useDictionary(adminAgentsDictionary)
  const flow = useDictionary(agentCreateFlowDictionary)
  const oc = useDictionary(oidcCredentialDictionary)
  const wp = useDictionary(workloadPresetDictionary)
  const activeServers = resourceServers.filter((server) => server.state === 'active')
  // tenantIssuer はテナントの発行者識別子である。トークンエンドポイントと同じく、管理画面を開いた
  // origin とテナントのパスから求める。ワークロードのトークンの aud はこの値だけにする。
  const tenantIssuer = new URL(tenantURL('') || '/', window.location.origin)
    .toString()
    .replace(/\/$/, '')
  const tokenEndpoint = `${tenantIssuer}/token`
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [owner, setOwner] = useState('')
  const [method, setMethod] = useState<AuthMethod>('key')
  const [keySource, setKeySource] = useState<KeySource>('paste')
  const [publicKey, setPublicKey] = useState('')
  const [jwksURI, setJwksURI] = useState('')
  const [presetValues, setPresetValues] = useState<PresetValues>(emptyPresetValues)
  const preset = isPreset(method) ? method : undefined
  const allBundles = useAllWorkloadTrustBundles(preset !== undefined)
  const presetForm = useWorkloadPresetForm(preset, presetValues, allBundles, tenantIssuer)
  const [oidcBundleID, setOidcBundleID] = useState('')
  const [oidcSubject, setOidcSubject] = useState('')
  const oidcBundles = useWorkloadTrustBundles('oidc', method === 'oidc')
  const oidcForm = useOidcCredentialForm(
    { trustBundleID: oidcBundleID, subject: oidcSubject },
    oidcBundles,
  )
  // workloadForm は鍵を持たずワークロードで認証する手段の入力であり、ほかの手段では undefined である。
  const workloadForm = preset ? presetForm : method === 'oidc' ? oidcForm : undefined
  const useJwksURI = method === 'key' && keySource === 'jwks_uri'
  const [selected, setSelected] = useState<Set<string>>(new Set())
  const [progress, setProgress] = useState<Progress>({})
  const [done, setDone] = useState(false)
  const [busy, setBusy] = useState(false)
  const running = useRef(false)
  const [error, setError] = useState('')

  const schema = useMemo(
    () =>
      formSchema({
        name: requiredText(LENGTH.name),
        description: optionalText(LENGTH.description),
        publicKey: when(method === 'key' && !useJwksURI, requiredText()),
        // 配置先の JWKS URI は、サーバーが tokens_jose.ValidateJWKSURI で検証する。
        jwksURI: when(useJwksURI, requiredUrl({ https: true })),
      }),
    [method, useJwksURI],
  )
  const form = useFormValidation(schema, { name, description, publicKey, jwksURI })

  const chosen = activeServers.filter((server) => selected.has(server.id))
  const presetLabels: Record<WorkloadPreset, string> = {
    github: wp.githubLabel,
    gitlab: wp.gitlabLabel,
    kubernetes: wp.kubernetesLabel,
    spiffe: wp.spiffeLabel,
  }
  const summary = flow.summary
    .replace('{name}', name.trim() || '—')
    .replace(
      '{auth}',
      method === 'key'
        ? useJwksURI
          ? flow.summaryAuthJwksUri
          : flow.summaryAuthKey
        : preset
          ? wp.summaryAuth.replace('{preset}', presetLabels[preset])
          : method === 'oidc'
            ? oc.summaryAuth
            : flow.summaryAuthLater,
    )
    .replace(
      '{operations}',
      chosen.length > 0
        ? flow.summaryOperations.replace(
            '{operations}',
            chosen.map((server) => server.name).join('、'),
          )
        : flow.summaryNoOperations,
    )

  // keySource は入力から認証用クライアントの鍵を作る。入力が受け付けられなければ理由を返す。
  // 鍵の解析は Web Crypto を使う非同期の処理なので、欄の規則ではなく送信時に行う。
  async function keyInput(): Promise<
    { jwks: { keys: Record<string, unknown>[] } } | { jwks_uri: string } | string
  > {
    if (form.data?.jwksURI !== undefined) return { jwks_uri: form.data.jwksURI }
    const jwks = await parsePublicKey(publicKey)
    if (jwks === 'private') return t.publicKeyHasPrivateMembers
    if (jwks === 'unsupported') return t.publicKeyUnsupported
    if (jwks === null) return t.publicKeyInvalid
    return { jwks }
  }

  async function handleSubmit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const data = form.data
    const workloadInput = workloadForm?.input
    if (!data || (workloadForm && !workloadInput)) {
      form.revealAll()
      workloadForm?.form.revealAll()
      return
    }
    if (running.current) return
    running.current = true
    setBusy(true)
    setError('')
    let next: Progress = { ...progress }
    const record = (patch: WorkloadProgress) => {
      next = { ...next, ...patch }
      setProgress(next)
    }
    try {
      const key = method === 'key' ? await keyInput() : null
      if (typeof key === 'string') {
        setError(key)
        return
      }
      if (!next.agentID) {
        const created = await registerAdminAgent(csrfToken, {
          name: data.name,
          description: data.description,
          kind: 'autonomous',
          owner_user_id: owner || undefined,
        })
        next.agentID = created.id
        setProgress({ ...next })
      }
      const scope = [
        ...new Set([
          ...APPROVAL_SCOPES,
          ...resourceServers
            .filter((server) => server.state === 'active')
            .flatMap((server) => server.scopes),
        ]),
      ].join(' ')
      if (workloadInput) {
        await prepareWorkloadCredential(
          csrfToken,
          { id: next.agentID, name: data.name },
          scope,
          workloadInput,
          next,
          record,
        )
      }
      if (key && !next.clientID) {
        next.clientID = await createAdminAgentKeyClient(csrfToken, {
          name: data.name,
          scope,
          ...key,
        })
        setProgress({ ...next })
      }
      if (next.clientID && !next.bound) {
        await bindAdminAgentCredential(csrfToken, next.agentID, next.clientID)
        next.bound = true
        setProgress({ ...next })
      }
      // 配置先へ渡す値も割り当てる接続先もなければ、エージェントの詳細へ進む。
      if (!next.clientID && chosen.length === 0) {
        window.location.assign(tenantURL(`/admin/agents/${encodeURIComponent(next.agentID)}`))
        return
      }
      setDone(true)
    } catch (cause) {
      // 信頼設定の登録が失敗したら、同じ発行元の信頼設定がほかの操作で作られた場合に備えて
      // 読み直す。再試行は読み直した信頼設定で、使うか作るかを決め直す。
      if (preset && !next.trustBundleID) void allBundles.reload()
      setError(
        cause instanceof AuthenticationAPIError
          ? cause.code === 'agent_client_auth_method_not_allowed'
            ? t.agentClientAuthMethodNotAllowedError
            : cause.message
          : t.genericActionError,
      )
    } finally {
      running.current = false
      setBusy(false)
    }
  }

  const resources = [...new Set(chosen.map((server) => server.resource))]
  const resolution = presetForm.resolution
  const example =
    preset && progress.clientID
      ? presetExample(preset, presetValues, {
          tenantIssuer,
          tokenEndpoint,
          clientID: progress.clientID,
          resources,
          maxTTLSeconds:
            resolution?.kind === 'existing'
              ? resolution.bundle.max_subject_token_ttl_seconds
              : PRESET_MAX_TTL_SECONDS,
        })
      : ''
  const config = progress.clientID
    ? [
        `token_endpoint: ${tokenEndpoint}`,
        `client_id: ${JSON.stringify(progress.clientID)}`,
        `token_endpoint_auth_method: ${AUTH_METHOD_VALUES[method]}`,
        ...resources.map((resource) => `resource: ${resource}`),
      ].join('\n')
    : ''

  return (
    <AdminShell
      active="agents"
      actorUsername={actorUsername}
      title={t.registerAgentHeading}
      description={t.registerAgentDescription}
    >
      <div className="flex items-center gap-3">
        <a
          href={listPath}
          className="inline-flex size-9 items-center justify-center rounded-lg border border-slate-200 bg-white text-slate-700 transition hover:bg-slate-50 hover:text-slate-900"
          aria-label={t.backToAgentListAria}
        >
          <IconArrowLeft size={18} aria-hidden="true" />
        </a>
      </div>

      {done && progress.agentID ? (
        <Card className="mt-6 p-6" aria-live="polite">
          <h2 className="text-base font-semibold">{flow.resultHeading}</h2>
          {progress.clientID ? (
            <>
              <p className="mt-1 text-sm text-slate-600">{flow.resultIntro}</p>
              <dl className="mt-3 grid gap-2 text-sm">
                <dt className="font-medium">{flow.resultClientId}</dt>
                <dd id="result-agent-client-id">
                  <CopyableValue value={progress.clientID} copyLabel={flow.copy} />
                </dd>
                <dt className="font-medium">{flow.resultTokenEndpoint}</dt>
                <dd>
                  <code>{tokenEndpoint}</code>
                </dd>
                {resources.length > 0 ? (
                  <>
                    <dt className="font-medium">{flow.resultResources}</dt>
                    <dd>
                      {resources.map((resource) => (
                        <code key={resource} className="block">
                          {resource}
                        </code>
                      ))}
                    </dd>
                  </>
                ) : null}
                <dt className="font-medium">{flow.resultConfig}</dt>
                <dd>
                  <pre
                    id="result-agent-config"
                    className="overflow-x-auto rounded-md bg-slate-50 p-3 text-xs"
                  >
                    {config}
                  </pre>
                </dd>
                {example ? (
                  <>
                    <dt className="font-medium">{wp.resultExample}</dt>
                    <dd>
                      <pre
                        id="result-agent-example"
                        className="overflow-x-auto rounded-md bg-slate-50 p-3 text-xs"
                      >
                        {example}
                      </pre>
                    </dd>
                  </>
                ) : null}
              </dl>
            </>
          ) : (
            <p className="mt-1 text-sm text-slate-600">{flow.resultNoClient}</p>
          )}
          {chosen.length > 0 ? (
            <ul className="mt-4 grid gap-2 text-sm">
              {chosen.map((server) => (
                <li key={server.id}>
                  <a
                    className="text-blue-700 underline"
                    href={tenantURL(`/admin/mcp-resource-servers/${encodeURIComponent(server.id)}`)}
                  >
                    {flow.resultAssign}: {server.name}
                  </a>
                </li>
              ))}
            </ul>
          ) : null}
          <div className="mt-4">
            <Button
              nativeButton={false}
              render={
                <a href={tenantURL(`/admin/agents/${encodeURIComponent(progress.agentID)}`)} />
              }
            >
              {flow.resultOpenAgent}
            </Button>
          </div>
        </Card>
      ) : (
        <div className="mt-6 admin-form">
          <Card className="shadow-[0_1px_2px_rgb(15_23_42/4%)]">
            <form onSubmit={handleSubmit}>
              <div className="grid items-start gap-6 p-6 md:grid-cols-2">
                {error && <Alert variant="destructive">{error}</Alert>}
                {progress.agentID ? (
                  <p
                    className="rounded-md bg-amber-50 p-3 text-sm text-amber-900 md:col-span-2"
                    role="status"
                  >
                    {progress.agentID ? `${flow.stageAgent} ` : ''}
                    {progress.trustBundleID && preset ? `${wp.stageTrustBundle} ` : ''}
                    {progress.clientID
                      ? `${flow.stageClient.replace('{clientId}', progress.clientID)} `
                      : ''}
                    {progress.bound ? `${flow.stageBound} ` : ''}
                    {progress.bindingID ? `${flow.stageBinding} ` : ''}
                    {flow.stageRetry}
                  </p>
                ) : null}

                <div className="grid gap-1.5">
                  <Label htmlFor="agent-name" required>
                    {t.agentNameLabel}
                  </Label>
                  <Input
                    id="agent-name"
                    name="name"
                    required
                    placeholder="invoice-bot"
                    value={name}
                    disabled={Boolean(progress.agentID)}
                    onChange={(event) => setName(event.target.value)}
                    {...form.fieldProps('name')}
                  />
                  <FieldError form={form} name="name" />
                  <p className="text-xs text-slate-500">{t.agentNameHelp}</p>
                </div>
                <div className="grid gap-1.5">
                  <Label htmlFor="agent-description" optional>
                    {t.descriptionOptionalLabel}
                  </Label>
                  <Input
                    id="agent-description"
                    name="description"
                    placeholder={t.agentDescriptionPlaceholder}
                    value={description}
                    disabled={Boolean(progress.agentID)}
                    onChange={(event) => setDescription(event.target.value)}
                    {...form.fieldProps('description')}
                  />
                  <CharacterCount value={description} max={LENGTH.description} />
                  <FieldError form={form} name="description" />
                </div>
                <div className="grid gap-1.5">
                  <Label htmlFor="agent-owner" optional>
                    {t.ownerOptionalLabel}
                  </Label>
                  <OwnerSelect
                    id="agent-owner"
                    emptyLabel={t.ownerDefaultOption}
                    value={owner}
                    onChange={setOwner}
                  />
                  <p className="text-xs text-slate-500">{t.ownerHelp}</p>
                </div>

                <fieldset className="grid gap-2 md:col-span-2">
                  <legend className="mb-1 font-semibold">{flow.authHeading}</legend>
                  <p className="text-xs text-slate-500">{flow.authHelp}</p>
                  <div className="flex flex-wrap gap-4 text-sm">
                    {(
                      [
                        ['github', wp.githubLabel],
                        ['gitlab', wp.gitlabLabel],
                        ['kubernetes', wp.kubernetesLabel],
                        ['spiffe', wp.spiffeLabel],
                        ['key', flow.authKey],
                        ['oidc', wp.otherOidcLabel],
                        ['later', flow.authLater],
                      ] as const
                    ).map(([value, label]) => (
                      <label key={value} className="flex items-center gap-2">
                        <input
                          type="radio"
                          name="auth-method"
                          value={value}
                          checked={method === value}
                          // 信頼設定かクライアントを準備した後は、手段を変えさせない。
                          disabled={Boolean(progress.clientID || progress.trustBundleID)}
                          onChange={() => setMethod(value)}
                        />
                        {label}
                      </label>
                    ))}
                  </div>
                  {method === 'key' ? (
                    <PublicKeyFields
                      idPrefix="agent-create"
                      source={keySource}
                      onSourceChange={setKeySource}
                      publicKey={publicKey}
                      onPublicKeyChange={setPublicKey}
                      jwksURI={jwksURI}
                      onJwksURIChange={setJwksURI}
                      publicKeyField={{
                        props: form.fieldProps('publicKey'),
                        error: <FieldError form={form} name="publicKey" />,
                      }}
                      jwksURIField={{
                        props: form.fieldProps('jwksURI'),
                        error: <FieldError form={form} name="jwksURI" />,
                      }}
                      disabled={busy || Boolean(progress.clientID)}
                    />
                  ) : null}
                  {preset ? (
                    <WorkloadPresetFields
                      csrfToken={csrfToken}
                      preset={preset}
                      values={presetValues}
                      onChange={setPresetValues}
                      validation={presetForm}
                      trustBundles={allBundles}
                      // 信頼設定を準備した後は、発行元と主体を変えさせない。
                      disabled={busy || Boolean(progress.trustBundleID)}
                    />
                  ) : null}
                  {method === 'oidc' ? (
                    <OidcCredentialFields
                      subject={oidcSubject}
                      onSubjectChange={setOidcSubject}
                      onTrustBundleChange={setOidcBundleID}
                      validation={oidcForm}
                      trustBundles={oidcBundles}
                      disabled={busy || Boolean(progress.bindingID)}
                    />
                  ) : null}
                </fieldset>

                <fieldset className="grid gap-2 md:col-span-2">
                  <legend className="mb-1 font-semibold">{flow.connectionsHeading}</legend>
                  <p className="text-xs text-slate-500">{flow.connectionsHelp}</p>
                  {activeServers.length === 0 ? (
                    <p className="text-sm text-slate-600">{flow.connectionsEmpty}</p>
                  ) : (
                    activeServers.map((server) => (
                      <label key={server.id} className="flex items-center gap-2 text-sm">
                        <input
                          type="checkbox"
                          checked={selected.has(server.id)}
                          onChange={(event) =>
                            setSelected((current) => {
                              const next = new Set(current)
                              if (event.target.checked) next.add(server.id)
                              else next.delete(server.id)
                              return next
                            })
                          }
                        />
                        <span>{server.name}</span>
                      </label>
                    ))
                  )}
                </fieldset>

                <p className="text-sm md:col-span-2" aria-live="polite" id="agent-create-summary">
                  {summary}
                </p>
              </div>

              <div className="flex justify-end gap-2 border-t border-slate-200 bg-slate-50 px-6 py-4">
                <a
                  href={listPath}
                  className="inline-flex h-9 items-center justify-center rounded-lg border border-slate-200 bg-white px-4 text-sm font-medium text-slate-700 shadow-sm transition hover:bg-slate-50 hover:text-slate-900"
                >
                  {t.cancel}
                </a>
                <Button
                  type="submit"
                  disabled={
                    busy || !form.data || (workloadForm !== undefined && !workloadForm.input)
                  }
                >
                  {t.register}
                </Button>
              </div>
            </form>
          </Card>
        </div>
      )}
    </AdminShell>
  )
}
