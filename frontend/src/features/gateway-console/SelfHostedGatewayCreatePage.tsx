import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useState } from 'react'
import {
  AuthenticationAPIError,
  createAdminApplication,
  createMcpGateway,
  updateApplicationOidcConfig,
} from '../../api'
import { CopyableValue } from '../../components/CopyableValue'
import { FieldError } from '../../components/FieldError'
import { GatewayShell } from '../../components/GatewayShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { formSchema, requiredText, useFormValidation } from '../../lib/form'
import { gatewayURL } from '../../lib/gatewayNav'
import { useDictionary } from '../../lib/i18n'
import { LENGTH } from '../../lib/lengthLimits'
import type { McpGateway } from '../../types'
import { gatewayConsoleDictionary } from './gatewayConsole.i18n'

const schema = formSchema({ name: requiredText(LENGTH.displayName) })

// SelfHostedGatewayCreatePage は名前だけを受け取り、資格情報とゲートウェイの登録をまとめて作る (REQ-OAUTH2-088)。
export function SelfHostedGatewayCreatePage({
  csrfToken,
  actorUsername,
}: {
  csrfToken: string
  actorUsername?: string
}) {
  const t = useDictionary(gatewayConsoleDictionary)
  const [name, setName] = useState('')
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
          hosting: 'self_hosted',
          client_id: await newClient(validation.data.name),
        }),
      )
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.saveFailed)
    } finally {
      setBusy(false)
    }
  }

  return (
    <GatewayShell
      active="self-hosted"
      actorUsername={actorUsername}
      title={t.registerGateway}
      description={t.selfHostedCreateDescription}
    >
      <div className="mb-4">
        <Button
          variant="ghost"
          size="icon"
          nativeButton={false}
          render={<a href={gatewayURL('self-hosted')} />}
          aria-label={t.backToList}
        >
          <IconArrowLeft size={18} aria-hidden="true" />
        </Button>
      </div>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Card className="w-full admin-form p-4">
        {saved ? (
          <div className="grid gap-4">
            <h2 className="text-base font-semibold">
              {t.registeredNotice.replace('{name}', saved.name)}
            </h2>
            <CopyableValue
              id="gateway-client-id"
              value={saved.client_id}
              copyLabel={t.gatewayClientID}
            />
            {created ? (
              <>
                <p className="text-sm">{t.resultSecretHelp}</p>
                <CopyableValue
                  id="gateway-secret"
                  value={created.secret}
                  copyLabel={t.resultSecret}
                />
              </>
            ) : null}
            <div>
              <Button
                nativeButton={false}
                render={<a href={gatewayURL('self-hosted', saved.id)} />}
              >
                {t.addProtected}
              </Button>
            </div>
          </div>
        ) : (
          <form className="grid items-start gap-4 md:grid-cols-2" onSubmit={submit}>
            {created ? (
              <p role="status" className="text-sm md:col-span-2">
                {t.createdClientPending.replace('{clientId}', created.id)}
              </p>
            ) : null}
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="gateway-name" required>
                {t.name}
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
            <div className="flex gap-2.5 md:col-span-2">
              <Button type="submit" disabled={busy || !validation.data}>
                {t.register}
              </Button>
              <Button
                variant="outline"
                nativeButton={false}
                render={<a href={gatewayURL('self-hosted')} />}
              >
                {t.cancel}
              </Button>
            </div>
          </form>
        )}
      </Card>
    </GatewayShell>
  )
}
