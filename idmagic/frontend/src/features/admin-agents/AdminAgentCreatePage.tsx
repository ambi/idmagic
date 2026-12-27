import type { AgentSummaryResponse, McpResourceServerResponse } from '../../types'
import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useMemo, useRef, useState } from 'react'
import {
  AuthenticationAPIError,
  bindAdminAgentCredential,
  createAdminAgentKeyClient,
  createAdminAgentMetadataClient,
  registerAdminAgent,
  tenantURL,
} from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { CharacterCount } from '../../components/CharacterCount'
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
import { MCP_CLIENTS } from '../../lib/mcpClients'
import { agentCreateFlowDictionary } from './agentCreateFlow.i18n'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { type AgentOwner, ApprovalField, OwnerFields, ownerInput } from './AdminAgentsShared'
import { parsePublicKey } from './publicKey'
import { type KeySource, PublicKeyFields } from './PublicKeyFields'
import {
  prepareWorkloadCredential,
  useWorkloadTrustBundles,
  type WorkloadProgress,
} from './workloadCredential'
import { AgentDeploymentValues } from './AgentDeploymentValues'
import { useWorkloadIdentityForm, WorkloadIdentityFields } from './WorkloadIdentityFields'
import { workloadIdentityFieldsDictionary } from './workloadIdentityFields.i18n'
import { tokenExample } from './workloadSubject'
import { tenantIssuer, tenantTokenEndpoint } from '../../lib/tenantIssuer'

// CIBA の承認の依頼に要るスコープ。資格情報の画面のデフォルトと揃える。
const APPROVAL_SCOPES = ['openid', 'profile']

// ユーザーの代理で動くクライアントは、端末でのサインインを保つためにリフレッシュトークンを使う。
const METADATA_SCOPES = ['openid', 'profile', 'offline_access']

type AuthMethod = 'metadata' | 'workload' | 'key' | 'later'

// Progress は完了した段階の結果である。再試行は未完了の段階だけを呼ぶ (REQ-IDMANAGEMENT-105)。
// ワークロードで認証する手段では、関連付けの段階が加わる。
type Progress = WorkloadProgress & { agentID?: string }

// AdminAgentCreatePage はエージェントの登録と認証の準備を一つの送信で行い、完了の画面から MCP サーバーを
// 割り当てる画面へ案内する (REQ-IDMANAGEMENT-105)。
export function AdminAgentCreatePage({
  csrfToken,
  actorUsername,
  resourceServers = [],
}: {
  csrfToken: string
  actorUsername?: string
  resourceServers?: McpResourceServerResponse[]
}) {
  const listPath = tenantURL('/admin/agents')
  const t = useDictionary(adminAgentsDictionary)
  const flow = useDictionary(agentCreateFlowDictionary)
  const wi = useDictionary(workloadIdentityFieldsDictionary)
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [owner, setOwner] = useState<AgentOwner>({ type: 'user', id: '' })
  const [kind, setKind] = useState<AgentSummaryResponse['kind']>('autonomous')
  const [method, setMethod] = useState<AuthMethod>('metadata')
  const [metadataURL, setMetadataURL] = useState('')
  const [keySource, setKeySource] = useState<KeySource>('paste')
  const [publicKey, setPublicKey] = useState('')
  const [jwksURI, setJwksURI] = useState('')
  const trustBundles = useWorkloadTrustBundles(undefined, method === 'workload')
  const workload = useWorkloadIdentityForm(trustBundles)
  const workloadForm = method === 'workload' ? workload : undefined
  const useJwksURI = method === 'key' && keySource === 'jwks_uri'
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
        metadataURL: when(method === 'metadata', requiredUrl({ https: true }, LENGTH.uri)),
      }),
    [method, useJwksURI],
  )
  const form = useFormValidation(schema, {
    name,
    description,
    publicKey,
    jwksURI,
    metadataURL,
  })

  const summary = flow.summary
    .replace('{name}', name.trim() || '—')
    .replace(
      '{auth}',
      method === 'key'
        ? useJwksURI
          ? flow.summaryAuthJwksUri
          : flow.summaryAuthKey
        : method === 'workload'
          ? wi.summaryAuth
          : method === 'metadata'
            ? flow.summaryAuthMetadata
            : flow.summaryAuthLater,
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
          // メタデータ文書のクライアントは自分の ID でトークンを得られず、区分は結果を変えない。
          kind: method === 'metadata' ? 'autonomous' : kind,
          ...ownerInput(owner),
        })
        next.agentID = created.id
        setProgress({ ...next })
      }
      const scope = [
        ...new Set([
          ...(method === 'metadata' ? METADATA_SCOPES : APPROVAL_SCOPES),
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
      if (data.metadataURL !== undefined && !next.clientID) {
        next.clientID = await createAdminAgentMetadataClient(csrfToken, {
          metadataURL: data.metadataURL,
          scope,
        })
        setProgress({ ...next })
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
      // 認証を後で設定するなら、示す値がないので詳細へ進む。割り当ては詳細から行う。
      if (!next.clientID) {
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

  const example =
    workloadForm?.format && workloadForm.bundle && progress.clientID
      ? tokenExample(workloadForm.format, workloadForm.values, {
          tenantIssuer: tenantIssuer(),
          tokenEndpoint: tenantTokenEndpoint(),
          clientID: progress.clientID,
          maxTTLSeconds: workloadForm.bundle.max_subject_token_ttl_seconds,
        })
      : ''

  // methodFields は、認証の方法ごとの入力である。選んだ選択肢の直下にだけ示す (REQ-IDMANAGEMENT-105)。
  const methodFields = {
    metadata: (
      <div className="grid gap-3">
        <p className="text-sm text-slate-600">{flow.metadataDescription}</p>
        <div className="grid gap-1.5">
          <Label htmlFor="agent-metadata-url" required>
            {flow.metadataUrlLabel}
          </Label>
          <Input
            id="agent-metadata-url"
            type="url"
            value={metadataURL}
            disabled={busy || Boolean(progress.clientID)}
            onChange={(event) => setMetadataURL(event.target.value)}
            {...form.fieldProps('metadataURL')}
          />
          <FieldError form={form} name="metadataURL" />
          <p className="text-xs text-slate-500">{flow.metadataUrlHelp}</p>
          <div className="flex flex-wrap gap-2">
            {MCP_CLIENTS.map((client) => (
              <Button
                key={client.name}
                type="button"
                variant="outline"
                size="sm"
                disabled={busy || Boolean(progress.clientID)}
                onClick={() => setMetadataURL(client.metadataURL)}
              >
                {flow.metadataFill.replace('{client}', client.name)}
              </Button>
            ))}
          </div>
        </div>
      </div>
    ),
    workload: (
      <WorkloadIdentityFields
        csrfToken={csrfToken}
        workload={workload}
        trustBundles={trustBundles}
        disabled={busy || Boolean(progress.bindingID)}
        locked={Boolean(progress.clientID)}
      />
    ),
    key: (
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
    ),
  }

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
          {method === 'metadata' ? (
            <p className="mt-1 text-sm text-slate-600">{flow.resultMetadata}</p>
          ) : (
            <div className="mt-3 grid gap-4">
              <AgentDeploymentValues
                clientIDs={progress.clientID ? [progress.clientID] : []}
                authMethod={workloadForm?.input?.method ?? 'private_key_jwt'}
              />
              {example ? (
                <div>
                  <h3 className="text-sm font-semibold">{wi.resultExample}</h3>
                  <pre
                    id="result-agent-example"
                    className="mt-2 overflow-x-auto rounded-md bg-slate-50 p-3 text-xs"
                  >
                    {example}
                  </pre>
                </div>
              ) : null}
            </div>
          )}
          <p className="mt-4 text-sm">{flow.resultNext}</p>
          <div className="mt-4 flex flex-wrap gap-2">
            <Button
              nativeButton={false}
              render={
                <a
                  href={tenantURL(
                    `/admin/agents/${encodeURIComponent(progress.agentID)}/resources`,
                  )}
                />
              }
            >
              {flow.resultAssign}
            </Button>
            <Button
              variant="outline"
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
                <OwnerFields
                  id="agent-owner"
                  emptyLabel={t.ownerDefaultOption}
                  value={owner}
                  onChange={setOwner}
                  help={t.ownerHelp}
                  disabled={Boolean(progress.agentID)}
                />

                <fieldset className="grid gap-2 md:col-span-2">
                  <legend className="mb-1 font-semibold">{flow.authHeading}</legend>
                  <p className="text-xs text-slate-500">{flow.authHelp}</p>
                  <div className="grid gap-2">
                    {(
                      [
                        ['metadata', flow.authMetadata],
                        ['workload', wi.methodLabel],
                        ['key', flow.authKey],
                        ['later', flow.authLater],
                      ] as const
                    ).map(([value, label]) => (
                      <div
                        key={value}
                        className={
                          method === value
                            ? 'rounded-lg border border-slate-400 bg-white'
                            : 'rounded-lg border border-slate-200 bg-white'
                        }
                      >
                        <label className="flex items-center gap-2 p-3 text-sm font-medium">
                          <input
                            type="radio"
                            name="auth-method"
                            value={value}
                            checked={method === value}
                            // クライアントを準備した後は、手段を変えさせない。
                            disabled={Boolean(progress.clientID)}
                            onChange={() => setMethod(value)}
                          />
                          {label}
                        </label>
                        {method === value && value !== 'later' ? (
                          <div className="border-t border-slate-200 p-4">{methodFields[value]}</div>
                        ) : null}
                      </div>
                    ))}
                  </div>
                </fieldset>

                {method === 'metadata' ? null : (
                  <div className="md:col-span-2">
                    <ApprovalField
                      id="agent-approval"
                      value={kind}
                      onChange={setKind}
                      disabled={Boolean(progress.agentID)}
                    />
                  </div>
                )}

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
