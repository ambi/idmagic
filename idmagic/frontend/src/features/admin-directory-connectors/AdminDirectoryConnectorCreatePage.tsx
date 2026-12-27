import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useState } from 'react'
import { AuthenticationAPIError, createDirectoryConnector } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import { useDictionary } from '../../lib/i18n'
import type {
  ApiTokenMetadata,
  DirectoryConnectorEnrollmentGrant,
  UserAttributeDef,
} from '../../types'
import { adminDirectoryConnectorsDictionary } from './AdminDirectoryConnectorsPage.i18n'
import { EnrollmentTokenNotice } from './EnrollmentTokenNotice'
import { detailURL, listURL } from './presentation'

export function AdminDirectoryConnectorCreatePage({
  csrfToken,
  actorUsername,
  tokens = [],
  attributes = [],
}: {
  csrfToken: string
  actorUsername?: string
  tokens?: Pick<ApiTokenMetadata, 'id' | 'description' | 'scopes' | 'revoked_at' | 'expires_at'>[]
  attributes?: Pick<UserAttributeDef, 'key' | 'label' | 'type' | 'multi_valued'>[]
}) {
  const [displayName, setDisplayName] = useState('')
  const [sourceTokenID, setSourceTokenID] = useState('')
  const [upnAttribute, setUPNAttribute] = useState('')
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  // 応答を受けても遷移しない。遷移で渡すとトークンが URL か遷移の状態に残る。
  const [grant, setGrant] = useState<DirectoryConnectorEnrollmentGrant>()
  const t = useDictionary(adminDirectoryConnectorsDictionary)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setError('')
    setSaving(true)
    try {
      setGrant(
        sourceTokenID.trim()
          ? await createDirectoryConnector(csrfToken, displayName, {
              scim_source_token_id: sourceTokenID.trim(),
              scim_upn_attribute: upnAttribute.trim() || undefined,
            })
          : await createDirectoryConnector(csrfToken, displayName),
      )
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.saveFailedError)
    } finally {
      setSaving(false)
    }
  }

  return (
    <AdminShell
      active="directory-connectors"
      actorUsername={actorUsername}
      title={t.createConnectorTitle}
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
        {grant ? (
          <div className="flex flex-col gap-4">
            <EnrollmentTokenNotice token={grant.enrollment_token} t={t} />
            <div>
              <Button nativeButton={false} render={<a href={detailURL(grant.connector.id)} />}>
                {t.toDetail}
              </Button>
            </div>
          </div>
        ) : (
          <form className="flex flex-col gap-4" onSubmit={handleSubmit}>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="display_name" required>
                {t.displayNameLabel}
              </Label>
              <Input
                id="display_name"
                value={displayName}
                onChange={(event) => setDisplayName(event.target.value)}
                required
              />
              <p className="text-xs leading-5 text-slate-500">{t.displayNameHelp}</p>
            </div>
            <div className="flex flex-col gap-1.5">
              <Label htmlFor="scim_source_token_id">{t.scimSourceToken}</Label>
              <Select
                id="scim_source_token_id"
                value={sourceTokenID}
                onValueChange={setSourceTokenID}
                options={[
                  { value: '', label: t.scimSourceNone },
                  ...tokens
                    .filter(
                      (token) =>
                        token.scopes.includes('scim:users:write') &&
                        !token.revoked_at &&
                        (!token.expires_at || Date.parse(token.expires_at) > Date.now()),
                    )
                    .map((token) => ({
                      value: token.id,
                      label: token.description ? `${token.description} (${token.id})` : token.id,
                    })),
                ]}
              />
              <p className="text-xs leading-5 text-slate-500">{t.scimSourceHelp}</p>
            </div>
            {sourceTokenID.trim() ? (
              <div className="flex flex-col gap-1.5">
                <Label htmlFor="scim_upn_attribute">{t.scimUPNAttribute}</Label>
                <Select
                  id="scim_upn_attribute"
                  value={upnAttribute}
                  onValueChange={setUPNAttribute}
                  options={[
                    { value: '', label: t.scimUPNNone },
                    ...attributes
                      .filter((attribute) => attribute.type === 'string' && !attribute.multi_valued)
                      .map((attribute) => ({
                        value: attribute.key,
                        label: attribute.label || attribute.key,
                      })),
                  ]}
                />
                <p className="text-xs leading-5 text-slate-500">{t.scimUPNHelp}</p>
              </div>
            ) : null}
            <div className="flex gap-2.5">
              <Button type="submit" disabled={saving}>
                {t.create}
              </Button>
              <Button variant="outline" nativeButton={false} render={<a href={listURL()} />}>
                {t.cancel}
              </Button>
            </div>
          </form>
        )}
      </Card>
    </AdminShell>
  )
}
