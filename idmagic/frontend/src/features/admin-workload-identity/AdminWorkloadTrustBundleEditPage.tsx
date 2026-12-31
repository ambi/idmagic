import type { WorkloadTrustBundleResponse } from '../../types'
import { IconArrowLeft } from '@tabler/icons-react'
import { type FormEvent, useState } from 'react'
import { AuthenticationAPIError, updateWorkloadTrustBundle } from '../../api'
import { AdminShell } from '../../components/AdminShell'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { workloadIdentityDetailURL } from '../../lib/workloadIdentityNavigation'
import { useDictionary } from '../../lib/i18n'
import { adminWorkloadIdentityDictionary } from './AdminWorkloadIdentityPage.i18n'
import {
  toBundleForm,
  TrustBundleFormFields,
  useTrustBundleValidation,
} from './AdminWorkloadIdentityShared'
import { parseInlineJwks } from './presentation'

// issuer と trust_domain は更新リクエストが受け付けないため入力欄を無効化する (locked)。
// 変更するには登録し直すしかない、という仕様上の非対称をフォームで示す。
export function AdminWorkloadTrustBundleEditPage({
  csrfToken,
  actorUsername,
  trustBundle,
}: {
  csrfToken: string
  actorUsername?: string
  trustBundle: WorkloadTrustBundleResponse
}) {
  const [form, setForm] = useState(() => toBundleForm(trustBundle))
  const [error, setError] = useState('')
  const [saving, setSaving] = useState(false)
  const t = useDictionary(adminWorkloadIdentityDictionary)
  const validation = useTrustBundleValidation(form, t, false)

  async function handleSubmit(event: FormEvent) {
    event.preventDefault()
    setError('')
    const data = validation.data
    if (!data) {
      validation.revealAll()
      return
    }
    const jwks = parseInlineJwks(data.jwks ?? '')
    const jwksUri = data.jwksUri
    // サーバーは指定した取得元へ切り替え、もう一方を消す (REQ-WORKLOADIDENTITY-008)。URL は、変えたときか、
    // インラインの鍵から切り替えるときだけ送る。インラインの鍵は、空欄なら保存済みの鍵を保つので送らない。
    const sendJwksUri =
      jwksUri !== undefined && (jwksUri !== (trustBundle.jwks_uri ?? '') || form.storedInlineJwks)
    setSaving(true)
    try {
      await updateWorkloadTrustBundle(csrfToken, trustBundle.id, {
        name: data.name,
        ...(sendJwksUri ? { jwks_uri: jwksUri } : {}),
        ...(jwks.ok && jwks.value ? { jwks: jwks.value } : {}),
        accepted_audiences: data.acceptedAudiences,
        max_subject_token_ttl_seconds: data.maxTtlSeconds,
        include_subject_in_tokens: form.includeSubjectInTokens,
      })
      window.location.assign(workloadIdentityDetailURL(trustBundle.id))
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.saveFailedError)
      setSaving(false)
    }
  }

  return (
    <AdminShell
      active="agents"
      actorUsername={actorUsername}
      title={trustBundle.name}
      description={t.pageDescription}
      actions={
        <Button
          variant="outline"
          nativeButton={false}
          render={<a href={workloadIdentityDetailURL(trustBundle.id)} />}
        >
          <IconArrowLeft size={16} aria-hidden="true" />
          {t.backToList}
        </Button>
      }
    >
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Card className="w-full admin-form p-4">
        <form className="grid items-start gap-4 md:grid-cols-2" onSubmit={handleSubmit}>
          <TrustBundleFormFields
            form={form}
            validation={validation}
            onChange={setForm}
            locked={true}
            t={t}
          />
          <div className="flex gap-2.5 md:col-span-2">
            <Button type="submit" disabled={saving || !validation.data}>
              {t.update}
            </Button>
            <Button
              variant="outline"
              nativeButton={false}
              render={<a href={workloadIdentityDetailURL(trustBundle.id)} />}
            >
              {t.cancel}
            </Button>
          </div>
        </form>
      </Card>
    </AdminShell>
  )
}
