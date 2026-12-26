import { tenantURL } from '../../api'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { useDictionary } from '../../lib/i18n'
import type { McpResourceServer } from '../../types'
import { adminMcpResourceServersDictionary } from './AdminMcpResourceServersPage.i18n'

export function listURL(): string {
  return tenantURL('/admin/mcp-resource-servers')
}

// detailURL は接続先の画面で、割当と実行の確認を行う (REQ-OAUTH2-119)。
export function detailURL(resourceServerID: string): string {
  return tenantURL(`/admin/mcp-resource-servers/${encodeURIComponent(resourceServerID)}`)
}

export function editURL(resourceServerID: string): string {
  return tenantURL(`/admin/mcp-resource-servers/${encodeURIComponent(resourceServerID)}/edit`)
}

export function newURL(): string {
  return tenantURL('/admin/mcp-resource-servers/new')
}

export function McpResourceServerStatus({ state }: { state: McpResourceServer['state'] }) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  return (
    <span
      className={
        state === 'active'
          ? 'rounded-full bg-emerald-50 px-2 py-0.5 text-[0.68rem] font-bold text-emerald-700'
          : 'rounded-full bg-slate-100 px-2 py-0.5 text-[0.68rem] font-bold text-slate-500'
      }
    >
      {state === 'active' ? t.statusActive : t.statusDisabled}
    </span>
  )
}

// ScopesField は登録のスコープの欄である。割当とゲートウェイの規則はこのスコープから選ぶ (REQ-OAUTH2-064)。
export function ScopesField({
  value,
  onChange,
}: {
  value: string
  onChange: (next: string) => void
}) {
  const t = useDictionary(adminMcpResourceServersDictionary)
  return (
    <div className="flex flex-col gap-1.5">
      <Label htmlFor="scopes" optional>
        {t.scopesLabel}
      </Label>
      <Input
        id="scopes"
        value={value}
        placeholder="docs.read docs.write"
        onChange={(event) => onChange(event.target.value)}
      />
      <p className="text-xs leading-5 text-slate-500">{t.scopesHelp}</p>
    </div>
  )
}
