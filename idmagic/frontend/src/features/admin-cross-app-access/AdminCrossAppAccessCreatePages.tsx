import type {
  AdminApplicationResponse,
  AdminOAuth2ClientResponse,
  CrossAppAccessIssuePolicyRequest,
  IdentityProviderConnection,
} from '../../types'
import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, type ReactNode, useState } from 'react'
import {
  AuthenticationAPIError,
  createCrossAppAccessIssuePolicy,
  createCrossAppAccessRedeemPolicy,
  tenantURL,
} from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select, type SelectOption } from '../../components/ui/select'
import { useDictionary } from '../../lib/i18n'
import { adminCrossAppAccessDictionary } from './AdminCrossAppAccessPage.i18n'

function listURL() {
  return tenantURL('/admin/cross-app-access')
}

function parseList(value: string): string[] {
  return value.split(/[\s,]+/).filter(Boolean)
}

function Field({
  id,
  label,
  help,
  required = true,
  placeholder,
  value,
  onChange,
}: {
  id: string
  label: string
  help?: string
  required?: boolean
  placeholder?: string
  value: string
  onChange: (value: string) => void
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      <Input
        id={id}
        required={required}
        placeholder={placeholder}
        value={value}
        onChange={(event) => onChange(event.target.value)}
      />
      {help ? <p className="text-xs leading-5 text-slate-500">{help}</p> : null}
    </div>
  )
}

// Picker は登録済みの対象を名前で選ばせる。対象がなければ登録の画面へ案内する。
function Picker({
  id,
  label,
  help,
  placeholder,
  options,
  empty,
  value,
  onChange,
}: {
  id: string
  label: string
  help?: string
  placeholder: string
  options: SelectOption[]
  empty: { message: string; action: string; path: string }
  value: string
  onChange: (value: string) => void
}) {
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      {options.length === 0 ? (
        <p className="text-sm text-amber-800">
          {empty.message}{' '}
          <a className="underline" href={tenantURL(empty.path)}>
            {empty.action}
          </a>
        </p>
      ) : (
        <Select
          id={id}
          required
          placeholder={placeholder}
          options={options}
          value={value}
          onValueChange={onChange}
        />
      )}
      {help ? <p className="text-xs leading-5 text-slate-500">{help}</p> : null}
    </div>
  )
}

// clientOptions は機密クライアントだけを示す。ID-JAG の要求と償還はクライアントの認証を要する。
function clientOptions(clients: AdminOAuth2ClientResponse[]): SelectOption[] {
  return clients
    .filter((client) => client.client_type === 'confidential')
    .map((client) => ({
      value: client.client_id,
      label: client.client_name ? `${client.client_name} (${client.client_id})` : client.client_id,
    }))
}

function CreateForm({
  actorUsername,
  title,
  submit,
  ready,
  children,
}: {
  actorUsername?: string
  title: string
  // ready は、一覧から選ぶ値がすべて決まったかどうかである。
  ready: boolean
  submit: () => Promise<unknown>
  children: ReactNode
}) {
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const t = useDictionary(adminCrossAppAccessDictionary)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setError('')
    setSaving(true)
    try {
      await submit()
      window.location.assign(listURL())
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.saveFailedError)
      setSaving(false)
    }
  }

  return (
    <AdminShell
      active="cross-app-access"
      actorUsername={actorUsername}
      title={title}
      description={t.pageDescription}
      actions={
        <Button variant="outline" nativeButton={false} render={<a href={listURL()} />}>
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.backToList}
        </Button>
      }
    >
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Card className="w-full admin-form p-4">
        <form className="flex flex-col gap-4" onSubmit={handleSubmit}>
          {children}
          <div className="flex gap-2.5">
            <Button type="submit" disabled={saving || !ready}>
              {t.register}
            </Button>
            <Button variant="outline" nativeButton={false} render={<a href={listURL()} />}>
              {t.cancel}
            </Button>
          </div>
        </form>
      </Card>
    </AdminShell>
  )
}

export function AdminCrossAppAccessNewIssuePage({
  csrfToken,
  actorUsername,
  clients,
  applications,
}: {
  clients: AdminOAuth2ClientResponse[]
  applications: AdminApplicationResponse[]
  csrfToken: string
  actorUsername?: string
}) {
  const t = useDictionary(adminCrossAppAccessDictionary)
  const [clientId, setClientId] = useState('')
  const [audience, setAudience] = useState('')
  const [relyingParty, setRelyingParty] = useState('')
  const [targetClient, setTargetClient] = useState('')
  const [resources, setResources] = useState('')
  const [scopes, setScopes] = useState('')
  const [detailTypes, setDetailTypes] = useState('')
  const [releaseEmail, setReleaseEmail] = useState(false)

  return (
    <CreateForm
      actorUsername={actorUsername}
      title={t.addIssuePolicyTitle}
      ready={clientId !== '' && relyingParty !== ''}
      submit={() =>
        createCrossAppAccessIssuePolicy(csrfToken, {
          client_id: clientId,
          audience,
          relying_party_client_id: relyingParty,
          target_client_id: targetClient,
          resources: parseList(resources),
          scopes: parseList(scopes),
          // 自由入力なので、契約の値かどうかは API が確かめる。
          authorization_detail_types: parseList(
            detailTypes,
          ) as CrossAppAccessIssuePolicyRequest['authorization_detail_types'],
          release_email: releaseEmail,
        })
      }
    >
      <Picker
        id="client-id"
        label={t.clientIdLabel}
        help={t.clientIdIssueHelp}
        placeholder={t.selectClient}
        options={clientOptions(clients)}
        empty={{
          message: t.noClients,
          action: t.addApplication,
          path: '/admin/applications/new',
        }}
        value={clientId}
        onChange={setClientId}
      />
      <Field
        id="audience"
        label={t.audienceLabel}
        help={t.audienceHelp}
        placeholder={t.audiencePlaceholder}
        value={audience}
        onChange={setAudience}
      />
      <Picker
        id="relying-party"
        label={t.relyingPartyLabel}
        help={t.relyingPartyHelp}
        placeholder={t.selectApplication}
        options={applications.flatMap(({ name, protocol }) =>
          protocol?.type === 'oidc' && protocol.client_id
            ? [{ value: protocol.client_id, label: name }]
            : [],
        )}
        empty={{
          message: t.noApplications,
          action: t.addApplication,
          path: '/admin/applications/new',
        }}
        value={relyingParty}
        onChange={setRelyingParty}
      />
      <Field
        id="target-client"
        label={t.targetClientLabel}
        help={t.targetClientHelp}
        value={targetClient}
        onChange={setTargetClient}
      />
      <Field
        id="resources"
        label={t.resourcesLabel}
        help={t.listHelp}
        placeholder={t.resourcesPlaceholder}
        value={resources}
        onChange={setResources}
      />
      <Field
        id="scopes"
        label={t.scopesLabel}
        help={t.listHelp}
        value={scopes}
        onChange={setScopes}
      />
      <label className="flex items-center gap-2 text-sm text-slate-700">
        <input
          type="checkbox"
          checked={releaseEmail}
          onChange={(event) => setReleaseEmail(event.target.checked)}
        />
        {t.releaseEmailLabel}
      </label>
      <details>
        <summary className="cursor-pointer text-sm font-medium text-slate-700">
          {t.advanced}
        </summary>
        <div className="mt-4">
          <Field
            id="detail-types"
            label={t.detailTypesLabel}
            help={t.listHelp}
            required={false}
            value={detailTypes}
            onChange={setDetailTypes}
          />
        </div>
      </details>
    </CreateForm>
  )
}

export function AdminCrossAppAccessNewRedeemPage({
  csrfToken,
  actorUsername,
  clients,
  providers,
}: {
  clients: AdminOAuth2ClientResponse[]
  providers: IdentityProviderConnection[]
  csrfToken: string
  actorUsername?: string
}) {
  const t = useDictionary(adminCrossAppAccessDictionary)
  const [providerId, setProviderId] = useState('')
  const [clientId, setClientId] = useState('')
  const [scopes, setScopes] = useState('')

  return (
    <CreateForm
      actorUsername={actorUsername}
      title={t.addRedeemPolicyTitle}
      ready={providerId !== '' && clientId !== ''}
      submit={() =>
        createCrossAppAccessRedeemPolicy(csrfToken, {
          provider_id: providerId,
          client_id: clientId,
          scopes: parseList(scopes),
        })
      }
    >
      <Picker
        id="provider"
        label={t.providerLabel}
        placeholder={t.selectProvider}
        options={providers
          .filter((provider) => provider.protocol === 'oidc')
          .map((provider) => ({ value: provider.id, label: provider.display_name }))}
        empty={{
          message: t.noProviders,
          action: t.addProvider,
          path: '/admin/identity-providers/new',
        }}
        value={providerId}
        onChange={setProviderId}
      />
      <Picker
        id="client-id"
        label={t.clientIdLabel}
        help={t.clientIdRedeemHelp}
        placeholder={t.selectClient}
        options={clientOptions(clients)}
        empty={{
          message: t.noClients,
          action: t.addApplication,
          path: '/admin/applications/new',
        }}
        value={clientId}
        onChange={setClientId}
      />
      <Field
        id="scopes"
        label={t.scopesLabel}
        help={t.listHelp}
        value={scopes}
        onChange={setScopes}
      />
    </CreateForm>
  )
}
