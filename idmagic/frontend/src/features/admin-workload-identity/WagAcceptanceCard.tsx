import type { WagSettings } from '../../types'
import { useState } from 'react'
import { AuthenticationAPIError } from '../../api'
import { getWagSettings, putWagSettings } from '../../api/wag'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import { ConfirmDialog } from '../../components/ConfirmDialog'
import { useDictionary } from '../../lib/i18n'
import { wagDictionary } from './Wag.i18n'

// WagAcceptanceCard はテナント全体の WAG の受け入れ状態を示し、確認の後にだけ変える (REQ-WORKLOADIDENTITY-024)。
export function WagAcceptanceCard({
  csrfToken,
  settings,
  onChange,
}: {
  csrfToken: string
  settings: WagSettings
  onChange: (settings: WagSettings) => void
}) {
  const t = useDictionary(wagDictionary)
  const [confirm, setConfirm] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  async function change() {
    setBusy(true)
    setError('')
    try {
      await putWagSettings(csrfToken, { enabled: !settings.enabled })
      onChange(await getWagSettings())
      setNotice(t.saved)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.failed)
    } finally {
      setConfirm(false)
      setBusy(false)
    }
  }
  return (
    <Card className="mt-6 space-y-3 p-4">
      <h2 className="font-semibold">{t.acceptance}</h2>
      <p>{settings.enabled ? t.enabled : t.disabled}</p>
      <p className="text-sm text-slate-600">{t.acceptanceHelp}</p>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      <Button
        variant={settings.enabled ? 'destructive' : 'outline'}
        disabled={busy}
        onClick={() => {
          setError('')
          setConfirm(true)
        }}
      >
        {settings.enabled ? t.disableAcceptance : t.enableAcceptance}
      </Button>
      {confirm ? (
        <ConfirmDialog
          title={t.confirmTitle}
          message={`${t.confirmAcceptance.replace('{state}', settings.enabled ? t.disabled : t.enabled)} ${t.lifetimeHelp}`}
          confirmLabel={t.confirm}
          cancelLabel={t.cancel}
          onCancel={() => setConfirm(false)}
          onConfirm={change}
          busy={busy}
        />
      ) : null}
      <Toast message={notice} onDismiss={() => setNotice('')} />
    </Card>
  )
}
