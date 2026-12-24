import { IconPlus, IconRoute, IconTrash } from '@tabler/icons-react'
import { useState } from 'react'
import { AuthenticationAPIError, deleteMcpGateway, listMcpGateways } from '../../api'
import { ConfirmActionDialog } from '../../components/ConfirmActionDialog'
import { GatewayShell } from '../../components/GatewayShell'
import { Button } from '../../components/ui/button'
import { Card } from '../../components/ui/card'
import { Toast } from '../../components/ui/toast'
import { gatewayURL } from '../../lib/gatewayNav'
import { useDictionary } from '../../lib/i18n'
import { commonDictionary } from '../../lib/i18n/common.i18n'
import type { McpGateway } from '../../types'
import { gatewayConsoleDictionary } from './gatewayConsole.i18n'

const selfHostedOnly = (gateways: McpGateway[]) =>
  gateways.filter((gateway) => gateway.hosting === 'self_hosted')

// SelfHostedGatewaysPage は、管理者が自分で運用するゲートウェイの一覧である (REQ-OAUTH2-127)。
export function SelfHostedGatewaysPage({
  csrfToken,
  actorUsername,
  gateways,
}: {
  csrfToken: string
  actorUsername?: string
  gateways: McpGateway[]
}) {
  const t = useDictionary(gatewayConsoleDictionary)
  const common = useDictionary(commonDictionary)
  const [items, setItems] = useState(() => selfHostedOnly(gateways))
  const [target, setTarget] = useState<McpGateway | null>(null)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [busy, setBusy] = useState(false)

  async function remove(gateway: McpGateway) {
    setBusy(true)
    setError('')
    try {
      await deleteMcpGateway(csrfToken, gateway.id)
      setItems((previous) => previous.filter((item) => item.id !== gateway.id))
      setNotice(t.deletedNotice.replace('{name}', gateway.name))
      setTarget(null)
    } catch (cause) {
      setError(cause instanceof AuthenticationAPIError ? cause.message : t.deleteFailed)
    } finally {
      setBusy(false)
    }
  }

  return (
    <GatewayShell
      active="self-hosted"
      actorUsername={actorUsername}
      title={t.selfHostedTitle}
      description={t.selfHostedDescription}
      list={{
        total: items.length,
        displayed: items.length,
        onRefresh: async () => setItems(selfHostedOnly(await listMcpGateways())),
      }}
      actions={
        <Button nativeButton={false} render={<a href={gatewayURL('self-hosted', 'new')} />}>
          <IconPlus size={17} aria-hidden="true" />
          {t.registerGateway}
        </Button>
      }
    >
      <Toast message={notice} onDismiss={() => setNotice('')} />
      <Card className="min-w-0 overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead className="bg-slate-50 text-xs font-semibold text-slate-500">
            <tr>
              <th className="px-4 py-3">{t.name}</th>
              <th className="px-4 py-3 text-right">{t.protectedServers}</th>
              <th className="px-4 py-3">
                <span className="sr-only">{t.delete}</span>
              </th>
            </tr>
          </thead>
          <tbody>
            {items.map((item) => (
              <tr key={item.id} className="border-t border-slate-100 hover:bg-slate-50">
                <td className="px-4 py-3">
                  <a
                    className="font-semibold text-slate-900 underline"
                    href={gatewayURL('self-hosted', item.id)}
                  >
                    {item.name}
                  </a>
                </td>
                <td className="px-4 py-3 text-right">{item.upstreams.length}</td>
                <td className="px-4 py-3 text-right">
                  <Button
                    type="button"
                    variant="destructive"
                    disabled={busy}
                    aria-label={`${t.delete}: ${item.name}`}
                    onClick={() => {
                      setError('')
                      setTarget(item)
                    }}
                  >
                    <IconTrash size={16} aria-hidden="true" />
                    {t.delete}
                  </Button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        {items.length === 0 ? (
          <div className="flex min-h-40 flex-col items-center justify-center px-6 text-center text-sm text-slate-500">
            <IconRoute size={24} className="text-slate-400" aria-hidden="true" />
            <p className="mt-3">{t.selfHostedEmpty}</p>
          </div>
        ) : null}
      </Card>
      {target ? (
        <ConfirmActionDialog
          title={t.deleteGatewayTitle}
          target={target.name}
          description={common.deleteResourceDescription}
          confirmLabel={t.delete}
          busy={busy}
          error={error}
          onClose={() => setTarget(null)}
          onConfirm={() => void remove(target)}
        />
      ) : null}
    </GatewayShell>
  )
}
