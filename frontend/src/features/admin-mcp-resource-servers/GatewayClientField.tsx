import { useEffect, useState } from 'react'
import { listAdminApplications } from '../../api'
import { Label } from '../../components/ui/label'
import { Select } from '../../components/ui/select'
import type { AdminApplication } from '../../types'
import type { Dictionary } from './mcpResourceServerForm'

// NEW_GATEWAY_CLIENT は、保存と同時に Gateway のクライアントを作成することを表す選択肢の値である。
export const NEW_GATEWAY_CLIENT = '__new__'

// GatewayClientField は Gateway のクライアントを、新規作成か、既存のサービスの名前から選ばせる。
// client_id を手で写させない (REQ-OAUTH2-088)。
export function GatewayClientField({
  value,
  onChange,
  t,
}: {
  value: string
  onChange: (clientID: string) => void
  t: Dictionary
}) {
  const [services, setServices] = useState<AdminApplication[]>([])
  useEffect(() => {
    let active = true
    listAdminApplications()
      .then((applications) => {
        if (active) setServices(applications.filter((app) => app.kind === 'service'))
      })
      // 一覧を読めなくても、新規作成は選べる。
      .catch(() => undefined)
    return () => {
      active = false
    }
  }, [])
  return (
    <div className="flex flex-col gap-1.5 md:col-span-2">
      <Label htmlFor="gateway-client">{t.gatewayClientLabel}</Label>
      <Select
        id="gateway-client"
        value={value}
        onValueChange={onChange}
        className="max-w-md"
        options={[
          { value: NEW_GATEWAY_CLIENT, label: t.gatewayClientNew },
          ...services.flatMap((app) => {
            const clientID = app.protocol?.client_id
            return clientID ? [{ value: clientID, label: app.name }] : []
          }),
        ]}
      />
      <p className="text-xs leading-5 text-slate-500">{t.gatewayClientHelp}</p>
    </div>
  )
}
