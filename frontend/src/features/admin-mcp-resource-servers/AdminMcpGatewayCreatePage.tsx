import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useState } from 'react'
import {
  AuthenticationAPIError,
  createAdminApplication,
  createMcpGateway,
  updateApplicationOidcConfig,
} from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { CopyableValue } from '../../components/CopyableValue'
import { FieldError } from '../../components/FieldError'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { formSchema, requiredText, useFormValidation } from '../../lib/form'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import type { McpGateway } from '../../types'
import { adminMcpGatewaysDictionary } from './AdminMcpGatewayPages.i18n'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'
import { gatewayDetailURL, gatewayListURL } from './AdminMcpResourceServersShared'
import { GatewayClientField, NEW_GATEWAY_CLIENT } from './GatewayClientField'

const schema = formSchema({ name: requiredText(LENGTH.displayName) })

export function AdminMcpGatewayCreatePage({
  csrfToken,
  actorUsername,
}: {
  csrfToken: string
  actorUsername?: string
}) {
  const t = useDictionary(adminMcpGatewaysDictionary)
  const labels = useDictionary(adminMcpResourceServersDictionary)
  const [name, setName] = useState('')
  const [hosting, setHosting] = useState<McpGateway['hosting']>('self_hosted')
  const [clientID, setClientID] = useState(NEW_GATEWAY_CLIENT)
  // created は作成済みのクライアントである。登録をやり直すときに作り直さない (REQ-OAUTH2-088)。
  const [created, setCreated] = useState<{ id: string; secret: string; application: string }>()
  const [configured, setConfigured] = useState(false)
  const [saved, setSaved] = useState<McpGateway>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const validation = useFormValidation(schema, { name })

  async function newClient(gatewayName: string): Promise<string> {
    let client = created
    if (!client) {
      const result = await createAdminApplication(csrfToken, {
        name: `${gatewayName} Gateway`,
        type: 'service',
      })
      if (!result.client_id || !result.client_secret) throw new Error('client was not created')
      client = {
        id: result.client_id,
        secret: result.client_secret,
        application: result.application.id,
      }
      setCreated(client)
    }
    if (!configured) {
      await updateApplicationOidcConfig(csrfToken, client.application, {
        grant_types: ['client_credentials', 'urn:ietf:params:oauth:grant-type:token-exchange'],
      })
      setConfigured(true)
    }
    return client.id
  }

  async function submit(event: FormEvent) {
    event.preventDefault()
    if (!validation.data) {
      validation.revealAll()
      return
    }
    setBusy(true)
    setError('')
    try {
      setSaved(
        await createMcpGateway(csrfToken, {
          name: validation.data.name,
          hosting,
          client_id:
            clientID === NEW_GATEWAY_CLIENT ? await newClient(validation.data.name) : clientID,
        }),
      )
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : labels.saveFailedError)
    } finally {
      setBusy(false)
    }
  }

  return (
    <AdminShell
      active="mcp-gateways"
      actorUsername={actorUsername}
      title={t.createTitle}
      description={t.description}
    >
      <div className="mb-4">
        <Button
          variant="ghost"
          size="icon"
          nativeButton={false}
          render={<a href={gatewayListURL()} />}
          aria-label={labels.backToList}
        >
          <IconArrowLeft size={18} aria-hidden="true" />
        </Button>
      </div>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Card className="w-full admin-form p-4">
        {saved ? (
          <div className="grid gap-4">
            <h2 className="text-base font-semibold">
              {labels.registeredNotice.replace('{resource}', saved.name)}
            </h2>
            <CopyableValue
              id="gateway-client-id"
              value={saved.client_id}
              copyLabel={labels.resultClientID}
            />
            {saved.hosting === 'self_hosted' && created && clientID === NEW_GATEWAY_CLIENT ? (
              <>
                <p className="text-sm">{labels.resultSecretHelp}</p>
                <CopyableValue
                  id="gateway-secret"
                  value={created.secret}
                  copyLabel={labels.resultSecret}
                />
              </>
            ) : null}
            <div>
              <Button nativeButton={false} render={<a href={gatewayDetailURL(saved.id)} />}>
                {t.addUpstream}
              </Button>
            </div>
          </div>
        ) : (
          <form className="grid items-start gap-4 md:grid-cols-2" onSubmit={submit}>
            {created ? (
              <p role="status" className="text-sm md:col-span-2">
                {labels.createdClientPending.replace('{clientId}', created.id)}
              </p>
            ) : null}
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="gateway-name" required>
                {labels.nameLabel}
              </Label>
              <Input
                id="gateway-name"
                value={name}
                required
                onChange={(event) => setName(event.target.value)}
                {...validation.fieldProps('name')}
              />
              <FieldError form={validation} name="name" />
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="gateway-hosting">{labels.hostingMode}</Label>
              <Select
                id="gateway-hosting"
                value={hosting}
                onValueChange={(value) => setHosting(value as McpGateway['hosting'])}
                options={[
                  { value: 'managed', label: labels.managed },
                  { value: 'self_hosted', label: labels.selfHosted },
                ]}
              />
              <p className="text-xs leading-5 text-slate-500">
                {hosting === 'managed' ? labels.managedHelp : labels.selfHostedHelp}
              </p>
            </div>
            <GatewayClientField value={clientID} onChange={setClientID} t={labels} />
            <div className="flex gap-2.5 md:col-span-2">
              <Button type="submit" disabled={busy || !validation.data}>
                {labels.register}
              </Button>
              <Button variant="outline" nativeButton={false} render={<a href={gatewayListURL()} />}>
                {labels.cancel}
              </Button>
            </div>
          </form>
        )}
      </Card>
    </AdminShell>
  )
}
