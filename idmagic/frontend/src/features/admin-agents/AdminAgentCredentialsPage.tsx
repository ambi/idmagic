import type { AgentSummaryResponse, McpResourceServerResponse } from '../../types'
import { type FormEvent, useRef, useState } from 'react'
import {
  AuthenticationAPIError,
  bindAdminAgentCredential,
  createAdminAgentKeyClient,
  getAdminAgent,
  tenantURL,
  unbindAdminAgentCredential,
} from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { CopyableValue } from '../../components/CopyableValue'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Toast } from '../../components/ui/toast'
import { formSchema, requiredText, requiredUrl, scopeText, useFormValidation } from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { AgentWorkloadBindingsSection } from '../admin-workload-identity/AgentWorkloadBindingsSection'
import { WagAgentLinksSection } from '../admin-workload-identity/WagAgentLinksSection'

const bindCredentialSchema = formSchema({ clientID: requiredText() })

// 鍵の解析は Web Crypto を使う非同期の処理なので、欄の規則ではなく送信時に行う。
const keyCredentialSchema = formSchema({ publicKey: requiredText() })

// 配置先の JWKS URI は、サーバーが tokens_jose.ValidateJWKSURI で検証する。
const jwksCredentialSchema = formSchema({ jwksURI: requiredUrl({ https: true }) })

// 追加のスコープは、どの手段でも同じ規則で検査する。
const scopeSchema = formSchema({ otherScopes: scopeText() })
import { AgentCredentialDetails, useAgentCredentialDetails } from './AgentCredentialDetails'
import { agentCredentialListDictionary } from './agentCredentialList.i18n'
import { AgentActionConfirmation } from './AgentActionConfirmation'
import { adminAgentsDictionary } from './AdminAgentsPage.i18n'
import { agentCreateFlowDictionary } from './agentCreateFlow.i18n'
import { parsePublicKey } from './publicKey'
import { credentialFlowDictionary } from './credentialFlow.i18n'
import { agentResourcesDictionary } from './agentResources.i18n'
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

// X.509-SVID に対応したら、spiffe の中で SVID の種類を選ばせる (issue #142)。
type CredentialKind = 'key' | 'spiffe' | 'oidc'

// CIBA の承認の依頼に要るスコープ。
const APPROVAL_SCOPES = ['openid', 'profile']

export function AdminAgentCredentialsPage({
  csrfToken,
  actorUsername,
  agent,
  resourceServers = [],
}: {
  csrfToken: string
  actorUsername?: string
  agent: AgentSummaryResponse
  resourceServers?: McpResourceServerResponse[]
}) {
  const t = useDictionary(adminAgentsDictionary)
  const flow = useDictionary(credentialFlowDictionary)
  const resources = useDictionary(agentResourcesDictionary)
  const createFlow = useDictionary(agentCreateFlowDictionary)
  const sf = useDictionary(spiffeCredentialDictionary)
  const oc = useDictionary(oidcCredentialDictionary)
  const [method, setMethod] = useState<'create' | 'existing'>('create')
  const [credentialKind, setCredentialKind] = useState<CredentialKind>('key')
  const [createdClient, setCreatedClient] = useState<{ id: string; bound: boolean } | null>(null)
  const [clientIDs, setClientIDs] = useState(agent.client_ids)
  const cl = useDictionary(agentCredentialListDictionary)
  const credentials = useAgentCredentialDetails(agent.id, clientIDs)
  const [clientID, setClientID] = useState('')
  const [publicKey, setPublicKey] = useState('')
  const [jwksURI, setJwksURI] = useState('')
  const [keySource, setKeySource] = useState<KeySource>('paste')
  const [spiffeID, setSpiffeID] = useState('')
  const [workloadProgress, setWorkloadProgress] = useState<WorkloadProgress>({})
  // 関連付けの節は自分で読み込むので、SPIFFE ID の資格情報を作った後に作り直して読み直させる。
  const [bindingsVersion, setBindingsVersion] = useState(0)
  const trustBundles = useWorkloadTrustBundles('spiffe', credentialKind === 'spiffe')
  const spiffeForm = useSpiffeCredentialForm(spiffeID, trustBundles)
  const [oidcBundleID, setOidcBundleID] = useState('')
  const [oidcSubject, setOidcSubject] = useState('')
  const oidcBundles = useWorkloadTrustBundles('oidc', credentialKind === 'oidc')
  const oidcForm = useOidcCredentialForm(
    { trustBundleID: oidcBundleID, subject: oidcSubject },
    oidcBundles,
  )
  // workloadForm は鍵を持たずワークロードで認証する手段の入力であり、鍵の手段では undefined である。
  const workloadForm =
    credentialKind === 'spiffe' ? spiffeForm : credentialKind === 'oidc' ? oidcForm : undefined
  const wd = credentialKind === 'oidc' ? oc : sf
  const useJwksURI = credentialKind === 'key' && keySource === 'jwks_uri'
  const [selectedScopes, setSelectedScopes] = useState<string[]>([
    ...new Set(
      resourceServers
        .filter((server) => server.state === 'active')
        .flatMap((server) => server.scopes),
    ),
  ])
  const [allowApproval, setAllowApproval] = useState(true)
  const [otherScopes, setOtherScopes] = useState('')
  const bindForm = useFormValidation(bindCredentialSchema, { clientID })
  const [removing, setRemoving] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const running = useRef(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const killed = agent.status === 'killed'

  // 操作が false を返したときだけ、完了の通知と再読み込みを省く。
  async function run(action: () => Promise<unknown>, message: string) {
    if (running.current) return
    running.current = true
    setBusy(true)
    setError('')
    setNotice('')
    try {
      if ((await action()) === false) return
      setNotice(message)
      try {
        const next = await getAdminAgent(agent.id)
        setClientIDs(next.client_ids)
      } catch {
        setError(t.credentialsReloadFailed)
      }
    } catch (cause) {
      setError(
        cause instanceof AuthenticationAPIError
          ? cause.code === 'agent_client_auth_method_not_allowed'
            ? t.agentClientAuthMethodNotAllowedError
            : cause.message
          : t.genericOpError,
      )
    } finally {
      running.current = false
      setBusy(false)
    }
  }

  function bind(event: FormEvent) {
    event.preventDefault()
    const id = bindForm.data?.clientID
    if (id === undefined) {
      bindForm.revealAll()
      return
    }
    if (busy || killed) return
    void run(async () => {
      await bindAdminAgentCredential(csrfToken, agent.id, id)
      setClientIDs((current) => [...new Set([...current, id])])
      setCreatedClient((current) => (current?.id === id ? { ...current, bound: true } : current))
      setClientID('')
    }, t.credentialBound)
  }

  const keyForm = useFormValidation(keyCredentialSchema, { publicKey })
  const jwksForm = useFormValidation(jwksCredentialSchema, { jwksURI })
  const scopeForm = useFormValidation(scopeSchema, { otherScopes })
  // kindReady は選んだ手段の入力が揃ったかである。
  const kindReady = workloadForm
    ? workloadForm.input !== undefined
    : useJwksURI
      ? jwksForm.data !== undefined
      : keyForm.data !== undefined
  const requestedScopes = [
    ...new Set([
      ...(allowApproval ? APPROVAL_SCOPES : []),
      ...selectedScopes,
      ...(scopeForm.data?.otherScopes?.split(' ') ?? []),
    ]),
  ]

  async function createAndBind(event: FormEvent) {
    event.preventDefault()
    if (!scopeForm.data || !kindReady) {
      scopeForm.revealAll()
      if (workloadForm) workloadForm.form.revealAll()
      else if (useJwksURI) jwksForm.revealAll()
      else keyForm.revealAll()
      return
    }
    if (busy || killed) return
    if (workloadForm) {
      const input = workloadForm.input!
      const created = wd.created
      void run(async () => {
        // 段階が終わるたびに進捗を残し、再試行は失敗した段階から続ける (REQ-IDMANAGEMENT-104)。
        await prepareWorkloadCredential(
          csrfToken,
          agent,
          requestedScopes.join(' '),
          input,
          workloadProgress,
          (next) => {
            setWorkloadProgress(next)
            if (next.clientID) setCreatedClient({ id: next.clientID, bound: Boolean(next.bound) })
            if (next.clientID && next.bound) {
              setClientIDs((current) => [...new Set([...current, next.clientID!])])
            }
          },
        )
        setBindingsVersion((current) => current + 1)
        setWorkloadProgress({})
        setSpiffeID('')
        setOidcSubject('')
      }, created)
      return
    }
    void run(async () => {
      let created: string
      if (useJwksURI) {
        created = await createAdminAgentKeyClient(csrfToken, {
          name: agent.name,
          scope: requestedScopes.join(' '),
          jwks_uri: jwksForm.data!.jwksURI,
        })
      } else {
        const jwks = await parsePublicKey(publicKey)
        if (jwks === 'private' || jwks === 'unsupported' || jwks === null) {
          setError(
            jwks === 'private'
              ? t.publicKeyHasPrivateMembers
              : jwks === 'unsupported'
                ? t.publicKeyUnsupported
                : t.publicKeyInvalid,
          )
          return false
        }
        created = await createAdminAgentKeyClient(csrfToken, {
          name: agent.name,
          scope: requestedScopes.join(' '),
          jwks,
        })
      }
      // 紐付けだけが失敗しても、作成済みのクライアントで再試行できるように残す。
      setClientID(created)
      setCreatedClient({ id: created, bound: false })
      try {
        await bindAdminAgentCredential(csrfToken, agent.id, created)
      } catch (cause) {
        setMethod('existing')
        throw cause
      }
      setCreatedClient({ id: created, bound: true })
      setClientIDs((current) => [...new Set([...current, created])])
      setClientID('')
      setPublicKey('')
      setJwksURI('')
    }, t.credentialBound)
  }

  return (
    <AdminShell
      active="agents"
      actorUsername={actorUsername}
      title={t.manageCredentials}
      description={agent.name}
      actions={
        <Button
          variant="outline"
          nativeButton={false}
          render={<a href={tenantURL(`/admin/agents/${encodeURIComponent(agent.id)}`)} />}
        >
          {t.agentDetail}
        </Button>
      }
    >
      <Card className="max-w-2xl space-y-5 p-6">
        <p className="text-sm text-slate-600">{t.credentialsImmediate}</p>
        <p className="text-sm text-slate-600">{flow.idHelp}</p>
        {error ? <Alert variant="destructive">{error}</Alert> : null}
        <Toast message={notice} onDismiss={() => setNotice('')} />
        {createdClient ? (
          <section aria-label={flow.result} className="space-y-2 rounded-md border p-4">
            <h2 className="font-semibold">{flow.result}</h2>
            <CopyableValue value={createdClient.id} copyLabel={t.copyID} />
            <p className="text-sm">{createdClient.bound ? flow.bound : flow.pending}</p>
          </section>
        ) : null}
        <h2 className="font-semibold">{flow.list}</h2>
        {clientIDs.length > 0 && credentials.failed ? (
          <div className="space-y-2">
            <Alert variant="destructive">{cl.loadFailed}</Alert>
            <Button type="button" variant="outline" onClick={credentials.reload}>
              {cl.retry}
            </Button>
          </div>
        ) : null}
        <ul className="space-y-2">
          {clientIDs.map((id) => {
            const detail = credentials.details?.get(id)
            return (
              <li key={id} className="space-y-2 rounded-lg border p-3">
                <div className="flex items-center justify-between gap-4">
                  <CopyableValue value={id} copyLabel={t.copyID} />
                  <Button variant="outline" disabled={busy} onClick={() => setRemoving(id)}>
                    {t.unbind}
                  </Button>
                </div>
                {detail ? (
                  <AgentCredentialDetails detail={detail} />
                ) : credentials.failed ? null : (
                  <p role="status" className="text-sm text-slate-600">
                    {cl.loading}
                  </p>
                )}
              </li>
            )
          })}
          {clientIDs.length === 0 ? (
            <li className="text-sm text-slate-500">{t.noCredentialsNotice}</li>
          ) : null}
        </ul>
        <fieldset className="space-y-3">
          <legend className="font-semibold">{flow.choose}</legend>
          <p className="text-sm text-slate-600">{flow.help}</p>
          <div className="flex flex-wrap gap-4">
            <label className="flex items-center gap-2 text-sm">
              <input
                type="radio"
                name="credential-method"
                checked={method === 'create'}
                disabled={busy}
                onChange={() => setMethod('create')}
              />
              {flow.create}
            </label>
            <label className="flex items-center gap-2 text-sm">
              <input
                type="radio"
                name="credential-method"
                checked={method === 'existing'}
                disabled={busy}
                onChange={() => setMethod('existing')}
              />
              {flow.existing}
            </label>
          </div>
        </fieldset>
        {method === 'existing' ? (
          <form onSubmit={bind} className="space-y-3">
            <p className="text-sm text-slate-600">{flow.existingHelp}</p>
            <Label htmlFor="agent-credential-client">{t.bindClientIdAria}</Label>
            <Input
              id="agent-credential-client"
              value={clientID}
              onChange={(event) => setClientID(event.target.value)}
              disabled={busy || killed}
              {...bindForm.fieldProps('clientID')}
            />
            <FieldError form={bindForm} name="clientID" />
            <div className="flex justify-end">
              <Button type="submit" disabled={busy || killed || !bindForm.data}>
                {t.bind}
              </Button>
            </div>
          </form>
        ) : null}
      </Card>
      {method === 'create' ? (
        <Card className="mt-6 max-w-2xl space-y-4 p-6">
          <fieldset className="space-y-2">
            <legend className="text-sm font-medium">{t.credentialKindLabel}</legend>
            <div className="flex flex-wrap gap-4">
              {(
                [
                  ['key', createFlow.authKey],
                  ['spiffe', sf.kindLabel],
                  ['oidc', oc.kindLabel],
                ] as const
              ).map(([value, label]) => (
                <label key={value} className="flex items-center gap-2 text-sm">
                  <input
                    type="radio"
                    name="credential-kind"
                    value={value}
                    checked={credentialKind === value}
                    // ワークロードの手段の途中の段階を保っている間は、ほかの手段へ移らない。
                    disabled={busy || workloadProgress.clientID !== undefined}
                    onChange={() => setCredentialKind(value)}
                  />
                  {label}
                </label>
              ))}
            </div>
          </fieldset>
          <form onSubmit={createAndBind} className="space-y-3">
            {credentialKind === 'key' ? (
              <PublicKeyFields
                idPrefix="agent"
                source={keySource}
                onSourceChange={setKeySource}
                publicKey={publicKey}
                onPublicKeyChange={setPublicKey}
                jwksURI={jwksURI}
                onJwksURIChange={setJwksURI}
                publicKeyField={{
                  props: keyForm.fieldProps('publicKey'),
                  error: <FieldError form={keyForm} name="publicKey" />,
                }}
                jwksURIField={{
                  props: jwksForm.fieldProps('jwksURI'),
                  error: <FieldError form={jwksForm} name="jwksURI" />,
                }}
                disabled={busy || killed}
              />
            ) : (
              <>
                {workloadProgress.clientID ? (
                  <p className="rounded-md bg-amber-50 p-3 text-sm text-amber-900" role="status">
                    {wd.stageClient.replace('{clientId}', workloadProgress.clientID)}{' '}
                    {workloadProgress.bound ? `${wd.stageBound} ` : ''}
                    {wd.stageRetry}
                  </p>
                ) : null}
                {credentialKind === 'spiffe' ? (
                  <SpiffeCredentialFields
                    spiffeID={spiffeID}
                    onChange={setSpiffeID}
                    validation={spiffeForm}
                    trustBundles={trustBundles}
                    disabled={busy || killed}
                  />
                ) : (
                  <OidcCredentialFields
                    subject={oidcSubject}
                    onSubjectChange={setOidcSubject}
                    onTrustBundleChange={setOidcBundleID}
                    validation={oidcForm}
                    trustBundles={oidcBundles}
                    disabled={busy || killed}
                  />
                )}
              </>
            )}
            <p className="text-sm text-slate-600">{resources.ceiling}</p>
            <details>
              <summary className="cursor-pointer text-sm">{resources.ceilingAdvanced}</summary>
              <fieldset className="mt-3 grid gap-2">
                <legend className="text-sm font-medium">{t.keyScopeLabel}</legend>
                <p className="text-xs leading-5 text-slate-500">{t.keyScopeHelp}</p>
                {resourceServers.flatMap((server) =>
                  server.scopes.map((name) => (
                    <label key={`${server.id}:${name}`} className="flex items-center gap-2 text-sm">
                      <input
                        type="checkbox"
                        checked={selectedScopes.includes(name)}
                        disabled={busy || killed}
                        onChange={(event) =>
                          setSelectedScopes((current) =>
                            event.target.checked
                              ? [...current, name]
                              : current.filter((item) => item !== name),
                          )
                        }
                      />
                      <code className="text-xs">{name}</code>
                      <span className="text-slate-500">{server.name}</span>
                    </label>
                  )),
                )}
                {resourceServers.length === 0 ? (
                  <p className="text-sm text-slate-600">
                    {t.keyScopeNoServers}{' '}
                    <a className="underline" href={tenantURL('/admin/mcp-resource-servers/new')}>
                      {t.keyScopeRegisterServer}
                    </a>
                  </p>
                ) : null}
                <label className="flex items-center gap-2 text-sm">
                  <input
                    id="agent-allow-approval"
                    type="checkbox"
                    checked={allowApproval}
                    disabled={busy || killed}
                    onChange={(event) => setAllowApproval(event.target.checked)}
                  />
                  {t.keyScopeAllowApproval}
                </label>
                <details className="text-sm">
                  <summary className="cursor-pointer text-slate-600">{t.keyScopeOther}</summary>
                  <Input
                    id="agent-key-scope"
                    aria-label={t.keyScopeOther}
                    className="mt-2"
                    value={otherScopes}
                    onChange={(event) => setOtherScopes(event.target.value)}
                    disabled={busy || killed}
                    {...scopeForm.fieldProps('otherScopes')}
                  />
                  <FieldError form={scopeForm} name="otherScopes" />
                </details>
              </fieldset>
            </details>
            <div className="flex justify-end">
              <Button
                type="submit"
                disabled={
                  busy || killed || !scopeForm.data || !kindReady || requestedScopes.length === 0
                }
              >
                {workloadForm ? wd.create : t.createKeyCredential}
              </Button>
            </div>
          </form>
        </Card>
      ) : null}
      <AgentWorkloadBindingsSection
        key={`${agent.id}:${bindingsVersion}`}
        csrfToken={csrfToken}
        agent={{ ...agent, client_ids: clientIDs }}
        onChanged={credentials.reload}
      />
      <WagAgentLinksSection csrfToken={csrfToken} agent={agent} />
      {removing !== null ? (
        <AgentActionConfirmation
          title={t.unbind}
          description={t.confirmUnbind.replace('{client}', removing)}
          busy={busy}
          error={error}
          onCancel={() => setRemoving(null)}
          onConfirm={() =>
            void run(async () => {
              await unbindAdminAgentCredential(csrfToken, agent.id, removing)
              setClientIDs((current) => current.filter((id) => id !== removing))
              setCreatedClient((current) => (current?.id === removing ? null : current))
              setRemoving(null)
            }, t.credentialUnbound)
          }
        />
      ) : null}
    </AdminShell>
  )
}
