import { Select } from '@/components/ui/select'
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
import type { AdminAgent, McpResourceServer } from '../../types'
import { agentCreateFlowDictionary } from './agentCreateFlow.i18n'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { OwnerSelect } from './AdminAgentsShared'
import { parsePublicKey } from './publicKey'
import { type KeySource, PublicKeyFields } from './PublicKeyFields'
import {
  prepareWorkloadCredential,
  useWorkloadTrustBundles,
  type WorkloadProgress,
} from './workloadCredential'
import { spiffeCredentialDictionary } from './spiffeCredential.i18n'
import { SpiffeCredentialFields, useSpiffeCredentialForm } from './SpiffeCredentialFields'
import { OidcCredentialFields, useOidcCredentialForm } from './OidcCredentialFields'
import { oidcCredentialDictionary } from './oidcCredential.i18n'

// CIBA の承認の依頼に要るスコープ。資格情報の画面のデフォルトと揃える。
const APPROVAL_SCOPES = ['openid', 'profile']

// X.509-SVID に対応したら、spiffe の中で SVID の種類を選ばせる (issue #142)。
type AuthMethod = 'key' | 'spiffe' | 'oidc' | 'later'

// 配置先へ渡す token_endpoint_auth_method の値。「後で設定する」ではクライアントを作らないので示さない。
const AUTH_METHOD_VALUES: Record<AuthMethod, string> = {
  key: 'private_key_jwt',
  spiffe: 'spiffe_jwt',
  oidc: 'federated_jwt',
  later: '',
}

// Progress は完了した段階の結果である。再試行は未完了の段階だけを呼ぶ (REQ-IDMANAGEMENT-105)。
// SPIFFE ID と OIDC のワークロード ID では、関連付けの段階が加わる。
type Progress = WorkloadProgress & { agentID?: string }

// AdminAgentCreatePage はエージェントの登録と認証の準備を一つの送信で行う。選んだ接続先には割当を作らず、
// 完了の画面から各接続先の画面へ案内する (REQ-IDMANAGEMENT-105、REQ-OAUTH2-119)。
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
  const sf = useDictionary(spiffeCredentialDictionary)
  const oc = useDictionary(oidcCredentialDictionary)
  const activeServers = resourceServers.filter((server) => server.state === 'active')
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [kind, setKind] = useState<AdminAgent['kind']>('autonomous')
  const [owner, setOwner] = useState('')
  const [method, setMethod] = useState<AuthMethod>('key')
  const [keySource, setKeySource] = useState<KeySource>('paste')
  const [publicKey, setPublicKey] = useState('')
  const [jwksURI, setJwksURI] = useState('')
  const [spiffeID, setSpiffeID] = useState('')
  const trustBundles = useWorkloadTrustBundles('spiffe', method === 'spiffe')
  const spiffeForm = useSpiffeCredentialForm(spiffeID, trustBundles)
  const [oidcBundleID, setOidcBundleID] = useState('')
  const [oidcSubject, setOidcSubject] = useState('')
  const oidcBundles = useWorkloadTrustBundles('oidc', method === 'oidc')
  const oidcForm = useOidcCredentialForm(
    { trustBundleID: oidcBundleID, subject: oidcSubject },
    oidcBundles,
  )
  // workloadForm は鍵を持たずワークロードで認証する手段の入力であり、ほかの手段では undefined である。
  const workloadForm = method === 'spiffe' ? spiffeForm : method === 'oidc' ? oidcForm : undefined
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
  const summary = flow.summary
    .replace('{name}', name.trim() || '—')
    .replace(
      '{auth}',
      method === 'key'
        ? useJwksURI
          ? flow.summaryAuthJwksUri
          : flow.summaryAuthKey
        : method === 'spiffe'
          ? sf.summaryAuth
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
          kind,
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

  const tokenEndpoint = new URL(tenantURL('/token'), window.location.origin).toString()
  const resources = [...new Set(chosen.map((server) => server.resource))]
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
              <div className="grid gap-6 p-6 md:grid-cols-2">
                {error && <Alert variant="destructive">{error}</Alert>}
                {progress.agentID ? (
                  <p
                    className="rounded-md bg-amber-50 p-3 text-sm text-amber-900 md:col-span-2"
                    role="status"
                  >
                    {progress.agentID ? `${flow.stageAgent} ` : ''}
                    {progress.clientID
                      ? `${flow.stageClient.replace('{clientId}', progress.clientID)} `
                      : ''}
                    {progress.bound ? `${flow.stageBound} ` : ''}
                    {progress.bindingID ? `${sf.stageBinding} ` : ''}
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
                  <Label htmlFor="agent-kind">{t.kindLabel}</Label>
                  <Select
                    id="agent-kind"
                    value={kind}
                    disabled={Boolean(progress.agentID)}
                    onValueChange={(next) => setKind(next as AdminAgent['kind'])}
                    options={[
                      { value: 'autonomous', label: t.kindAutonomousOption },
                      { value: 'supervised', label: t.kindSupervisedOption },
                    ]}
                  />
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
                        ['key', flow.authKey],
                        ['spiffe', sf.kindLabel],
                        ['oidc', oc.kindLabel],
                        ['later', flow.authLater],
                      ] as const
                    ).map(([value, label]) => (
                      <label key={value} className="flex items-center gap-2">
                        <input
                          type="radio"
                          name="auth-method"
                          value={value}
                          checked={method === value}
                          // クライアントを作った後は、手段を変えさせない。
                          disabled={Boolean(progress.clientID)}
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
                  {method === 'spiffe' ? (
                    <SpiffeCredentialFields
                      spiffeID={spiffeID}
                      onChange={setSpiffeID}
                      validation={spiffeForm}
                      trustBundles={trustBundles}
                      disabled={busy || Boolean(progress.bindingID)}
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
