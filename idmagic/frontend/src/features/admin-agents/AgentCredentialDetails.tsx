import { useCallback, useEffect, useRef, useState } from 'react'
import {
  getAdminOAuth2Client,
  getAgentAccessSummary,
  listAgentWorkloadBindings,
  listWorkloadTrustBundles,
} from '../../api'
import { useDictionary, useLocale } from '../../lib/i18n'
import type {
  AdminOAuth2ClientResponse,
  AgentWorkloadBindingResponse,
  WorkloadTrustBundleResponse,
} from '../../types'
import { agentCredentialListDictionary } from './agentCredentialList.i18n'
import { jwkThumbprint } from './publicKey'

type CredentialSubject = {
  binding: AgentWorkloadBindingResponse
  bundle: WorkloadTrustBundleResponse
}

type CredentialDetail = {
  client?: AdminOAuth2ClientResponse
  keys: { kid?: string; thumbprint?: string }[]
  subjects: CredentialSubject[]
  lastUsedAt?: string
}

// ワークロードで認証するクライアントが使う信頼設定の種別。
const WORKLOAD_PROFILES: Partial<
  Record<
    AdminOAuth2ClientResponse['token_endpoint_auth_method'],
    WorkloadTrustBundleResponse['profile']
  >
> = { spiffe_jwt: 'spiffe', federated_jwt: 'oidc' }

async function loadDetails(
  agentID: string,
  clientIDs: string[],
): Promise<Map<string, CredentialDetail>> {
  const summary = await getAgentAccessSummary(agentID)
  const clients = await Promise.all(
    clientIDs.map((id) =>
      summary.clients.some((client) => client.client_id === id && client.missing)
        ? undefined
        : getAdminOAuth2Client(id),
    ),
  )
  // 信頼設定と関連付けは、ワークロードで認証するクライアントがあるときだけ読む。
  const needsSubjects = clients.some(
    (client) => client && WORKLOAD_PROFILES[client.token_endpoint_auth_method],
  )
  const bundles = needsSubjects ? await listWorkloadTrustBundles() : []
  const subjects = (
    await Promise.all(
      bundles.map(async (bundle) =>
        (
          await listAgentWorkloadBindings(bundle.id)
        )
          .filter((binding) => binding.agent_id === agentID)
          .map((binding) => ({ binding, bundle })),
      ),
    )
  ).flat()
  const details = await Promise.all(
    clientIDs.map(async (id, index): Promise<[string, CredentialDetail]> => {
      const client = clients[index]
      const profile = client && WORKLOAD_PROFILES[client.token_endpoint_auth_method]
      const jwks = (client?.jwks?.keys ?? []) as Record<string, unknown>[]
      return [
        id,
        {
          client,
          keys: await Promise.all(
            jwks.map(async (jwk) => ({
              kid: typeof jwk.kid === 'string' ? jwk.kid : undefined,
              thumbprint: await jwkThumbprint(jwk),
            })),
          ),
          subjects: subjects.filter(({ bundle }) => bundle.profile === profile),
          lastUsedAt: summary.clients.find((item) => item.client_id === id)?.last_token_issued_at,
        },
      ]
    }),
  )
  return new Map(details)
}

// useAgentCredentialDetails は、紐付け済みの資格情報を見分ける内容を読む (REQ-IDMANAGEMENT-104)。
// 失敗しても、呼び出し元は client_id の一覧と解除を示し続けられる。
export function useAgentCredentialDetails(agentID: string, clientIDs: string[]) {
  const [state, setState] = useState<{
    details?: Map<string, CredentialDetail>
    failed: boolean
  }>({ failed: false })
  const latest = useRef(0)
  const key = clientIDs.join('\n')
  const reload = useCallback(() => {
    // 一覧が変わった後に、前の一覧の応答で上書きしない。
    const request = ++latest.current
    if (key === '') return
    setState((previous) => ({ ...previous, failed: false }))
    loadDetails(agentID, key.split('\n')).then(
      (details) => request === latest.current && setState({ details, failed: false }),
      () => request === latest.current && setState({ failed: true }),
    )
  }, [agentID, key])
  useEffect(() => reload(), [reload])
  return { ...state, reload }
}

export function AgentCredentialDetails({ detail }: { detail: CredentialDetail }) {
  const t = useDictionary(agentCredentialListDictionary)
  const { locale } = useLocale()
  const { client, keys, subjects, lastUsedAt } = detail
  if (!client) return <p className="text-sm text-amber-800">{t.missing}</p>
  const method = client.token_endpoint_auth_method
  const label = method in t ? t[method as keyof typeof t] : method
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1 text-sm">
      <dt className="text-slate-500">{t.authMethod}</dt>
      <dd>{label}</dd>
      {client.jwks_uri ? (
        <>
          <dt className="text-slate-500">{t.jwksURI}</dt>
          <dd className="break-all">{client.jwks_uri}</dd>
        </>
      ) : null}
      {keys.length > 0 ? (
        <>
          <dt className="text-slate-500">{t.publicKey}</dt>
          <dd>
            {keys.map((key, index) => (
              <p key={key.thumbprint ?? index} className="break-all">
                {key.kid ? <span>kid: {key.kid} </span> : null}
                {key.thumbprint ? (
                  <code className="text-xs">{key.thumbprint}</code>
                ) : (
                  t.unsupportedKey
                )}
              </p>
            ))}
          </dd>
        </>
      ) : null}
      {WORKLOAD_PROFILES[method] ? (
        <>
          <dt className="text-slate-500">{t.subject}</dt>
          <dd>
            {subjects.length === 0 ? t.noSubject : null}
            {subjects.map(({ binding, bundle }) => (
              <p key={binding.id} className="break-all">
                <code className="text-xs">{binding.subject_pattern}</code>
                <span className="text-slate-500">
                  {' '}
                  {t.provider}: {bundle.name}
                  {binding.status === 'disabled' || bundle.status === 'disabled'
                    ? ` · ${t.subjectDisabled}`
                    : ''}
                </span>
              </p>
            ))}
          </dd>
        </>
      ) : null}
      <dt className="text-slate-500">{t.lastUsed}</dt>
      <dd>{lastUsedAt ? new Date(lastUsedAt).toLocaleString(locale) : t.neverUsed}</dd>
    </dl>
  )
}
