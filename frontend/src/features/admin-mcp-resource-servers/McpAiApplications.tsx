import { Select } from '@/components/ui/select'
import { type FormEvent, useRef, useState } from 'react'
import { createAdminApplication, tenantURL, updateMcpResourceServerAIApplications } from '../../api'
import { CopyableValue } from '../../components/CopyableValue'
import { Alert } from '../../components/ui/alert'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Toast } from '../../components/ui/toast'
import { useDictionary } from '../../lib/i18n'
import type { AdminApplication, McpResourceServer } from '../../types'
import { adminMcpResourceServerDetailDictionary } from './AdminMcpResourceServerDetailPage.i18n'

// プリセットは実機で接続を確かめた AI アプリだけを示す (REQ-OAUTH2-121)。
export const CLAUDE_CODE_METADATA_URL = 'https://claude.ai/oauth/claude-code-client-metadata'

const PRESETS = [{ id: 'claude-code', name: 'Claude Code', url: CLAUDE_CODE_METADATA_URL }]

// connectionCommand は、AI アプリでの接続の手順を返す。手順を確かめていない AI アプリは undefined を返す。
export function connectionCommand(metadataURL: string | undefined, server: McpResourceServer) {
  if (metadataURL !== CLAUDE_CODE_METADATA_URL) return undefined
  const name = server.name
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '')
  return `claude mcp add --transport http ${name || 'idmagic'} ${server.resource}`
}

function isHTTPS(value: string) {
  try {
    return new URL(value).protocol === 'https:'
  } catch {
    return false
  }
}

// McpAiApplications は、接続先が AI アプリとして許可するアプリケーションを選び、接続の手順を示す (REQ-OAUTH2-121)。
// 同じ CIMD の URL を許可したアプリケーションがあればそれを使い、なければ接続先のスコープと
// offline_access を上限にしたアプリケーションを作る。外してもアプリケーションは消さない。
export function McpAiApplications({
  csrfToken,
  server,
  applications,
  onChange,
}: {
  csrfToken: string
  server: McpResourceServer
  applications: AdminApplication[]
  onChange: (server: McpResourceServer, applications: AdminApplication[]) => void
}) {
  const t = useDictionary(adminMcpResourceServerDetailDictionary)
  const [preset, setPreset] = useState(PRESETS[0].id)
  const [metadataURL, setMetadataURL] = useState('')
  const [busy, setBusy] = useState(false)
  const running = useRef(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  const allowedIDs = server.ai_application_ids ?? []
  const byID = new Map(applications.map((app) => [app.id, app]))
  const allowed = allowedIDs.map((id) => ({ id, app: byID.get(id) }))

  async function save(nextIDs: string[], nextApplications: AdminApplication[]) {
    const updated = await updateMcpResourceServerAIApplications(csrfToken, server.id, nextIDs)
    onChange(updated, nextApplications)
  }

  async function add(event: FormEvent) {
    event.preventDefault()
    if (running.current) return
    const chosen = PRESETS.find((item) => item.id === preset)
    const url = chosen?.url ?? metadataURL.trim()
    if (!isHTTPS(url)) {
      setError(t.aiAppsMetadataURLInvalid)
      return
    }
    setError('')
    running.current = true
    setBusy(true)
    try {
      let app = applications.find((item) => item.protocol?.client_id === url)
      if (app && allowedIDs.includes(app.id)) {
        setError(t.aiAppsAlreadyAllowed)
        return
      }
      let nextApplications = applications
      if (!app) {
        const created = await createAdminApplication(csrfToken, {
          name: chosen?.name ?? new URL(url).host,
          type: 'oidc',
          client_id_metadata_document: url,
          scope: [...new Set([...server.scopes, 'offline_access'])].join(' '),
        })
        app = created.application
        nextApplications = [...applications, created.application]
      }
      await save([...allowedIDs, app.id], nextApplications)
      setNotice(t.aiAppsAdded.replace('{name}', app.name))
      setMetadataURL('')
    } catch {
      setError(t.aiAppsAddFailed)
    } finally {
      running.current = false
      setBusy(false)
    }
  }

  async function remove(id: string) {
    if (running.current) return
    const name = byID.get(id)?.name ?? id
    setError('')
    running.current = true
    setBusy(true)
    try {
      await save(
        allowedIDs.filter((item) => item !== id),
        applications,
      )
      setNotice(t.aiAppsRemoved.replace('{name}', name))
    } catch {
      setError(t.aiAppsRemoveFailed)
    } finally {
      running.current = false
      setBusy(false)
    }
  }

  return (
    <section className="space-y-4" aria-labelledby="ai-applications">
      <h2 id="ai-applications" className="text-lg font-semibold">
        {t.aiAppsHeading}
      </h2>
      <p className="text-sm text-slate-600">{t.aiAppsHelp}</p>
      {error ? <Alert variant="destructive">{error}</Alert> : null}
      {allowed.length === 0 ? (
        <p className="text-sm">{t.aiAppsEmpty}</p>
      ) : (
        <ul className="space-y-3">
          {allowed.map(({ id, app }) => {
            const command = connectionCommand(app?.protocol?.client_id, server)
            return (
              <li key={id} className="space-y-2 rounded-md border p-4 text-sm">
                <div className="flex items-center justify-between gap-3">
                  <a
                    className="font-medium text-blue-700 underline"
                    href={tenantURL(`/admin/applications/${encodeURIComponent(id)}`)}
                  >
                    {app?.name ?? id}
                  </a>
                  <Button
                    type="button"
                    variant="outline"
                    disabled={busy}
                    onClick={() => void remove(id)}
                  >
                    {t.aiAppsRemove}
                  </Button>
                </div>
                <p className="font-medium">{t.aiAppsInstructions}</p>
                {command ? (
                  <CopyableValue
                    id={`ai-app-command-${id}`}
                    value={command}
                    copyLabel={`${t.aiAppsInstructions}: ${app?.name ?? id}`}
                  />
                ) : (
                  <p>{t.aiAppsGenericInstructions}</p>
                )}
              </li>
            )
          })}
        </ul>
      )}
      <form
        onSubmit={(event) => void add(event)}
        className="space-y-3 rounded-md border p-4"
        aria-labelledby="ai-app-add"
      >
        <h3 id="ai-app-add" className="font-semibold">
          {t.aiAppsAddHeading}
        </h3>
        <div className="space-y-1">
          <Label htmlFor="ai-app-preset">{t.aiAppsPreset}</Label>
          <Select
            id="ai-app-preset"
            value={preset}
            disabled={busy}
            onValueChange={(next) => setPreset(next)}
            options={[
              ...PRESETS.map((item) => ({ value: item.id, label: item.name })),
              { value: 'other', label: t.aiAppsPresetOther },
            ]}
          />
        </div>
        {preset === 'other' ? (
          <div className="space-y-1">
            <Label htmlFor="ai-app-metadata-url">{t.aiAppsMetadataURL}</Label>
            <Input
              id="ai-app-metadata-url"
              type="url"
              value={metadataURL}
              disabled={busy}
              onChange={(event) => setMetadataURL(event.target.value)}
            />
            <p className="text-xs text-slate-600">{t.aiAppsMetadataURLHelp}</p>
          </div>
        ) : null}
        <div className="flex justify-end">
          <Button type="submit" disabled={busy}>
            {busy ? t.aiAppsAdding : t.aiAppsAdd}
          </Button>
        </div>
      </form>
      <Toast message={notice} onDismiss={() => setNotice('')} />
    </section>
  )
}
