import type { UserProvisioning, UserProvisioningConnection } from '../../types'
import { IconRefresh } from '@tabler/icons-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { AuthenticationAPIError, getUserProvisioning, tenantURL } from '../../api'
import { Button } from '../../components/ui/button'
import { useDictionary } from '../../lib/i18n'
import { userProvisioningDictionary } from './UserProvisioningSection.i18n'

type ProvisioningView =
  | { status: 'loading' }
  | { status: 'unknown'; forbidden: boolean }
  | { status: 'ready'; connections: UserProvisioning['connections'] }

// useUserProvisioning は連携先の状況を読む。読み直した後か、部品が消えた後に届いた古い応答は捨てる。
function useUserProvisioning(userID: string) {
  const [view, setView] = useState<ProvisioningView>({ status: 'loading' })
  const latest = useRef(0)
  const reload = useCallback(async () => {
    const attempt = ++latest.current
    setView({ status: 'loading' })
    let next: ProvisioningView
    try {
      next = { status: 'ready', connections: (await getUserProvisioning(userID)).connections }
    } catch (cause) {
      next = {
        status: 'unknown',
        forbidden: cause instanceof AuthenticationAPIError && cause.status === 403,
      }
    }
    if (attempt === latest.current) setView(next)
  }, [userID])
  useEffect(() => {
    void reload()
    return () => {
      latest.current++
    }
  }, [reload])
  return { view, reload }
}

function UnavailableNotice({ view }: { view: ProvisioningView }) {
  const t = useDictionary(userProvisioningDictionary)
  if (view.status === 'loading') {
    return (
      <p role="status" className="mt-3 text-xs text-slate-500">
        {t.loading}
      </p>
    )
  }
  if (view.status === 'unknown') {
    return (
      <p role="alert" className="mt-3 text-xs leading-5 text-amber-800">
        {view.forbidden ? t.forbidden : t.loadFailed}
      </p>
    )
  }
  return view.connections.length === 0 ? (
    <p className="mt-3 text-xs text-slate-500">{t.empty}</p>
  ) : null
}

const stateTone: Record<UserProvisioningConnection['deprovisioning'], string> = {
  not_stopped: 'bg-slate-100 text-slate-600',
  no_record: 'bg-amber-50 text-amber-800',
  pending: 'bg-blue-50 text-blue-700',
  in_flight: 'bg-blue-50 text-blue-700',
  succeeded: 'bg-emerald-50 text-emerald-700',
  failed: 'bg-red-50 text-red-700',
}

// UserProvisioningSection は、いまの停止が連携先ごとにどこまで反映されたかを示す (REQ-PROVISIONING-023)。
// ユーザーの状態を変えたら、呼び出し側は key を変えて読み直させる。
export function UserProvisioningSection({ userID }: { userID: string }) {
  const t = useDictionary(userProvisioningDictionary)
  const { view, reload } = useUserProvisioning(userID)
  return (
    <section aria-labelledby="user-provisioning-heading">
      <div className="flex items-start justify-between gap-2">
        <h3
          id="user-provisioning-heading"
          className="text-xs font-bold uppercase tracking-[0.1em] text-slate-400"
        >
          {t.heading}
        </h3>
        <Button
          type="button"
          variant="ghost"
          className="size-7 px-0"
          aria-label={t.reload}
          disabled={view.status === 'loading'}
          onClick={() => void reload()}
        >
          <IconRefresh size={16} aria-hidden="true" />
        </Button>
      </div>
      <p className="mt-1 text-xs text-slate-500">{t.description}</p>
      <UnavailableNotice view={view} />
      {view.status === 'ready' && view.connections.length > 0 ? (
        <ul className="mt-3 grid gap-3">
          {view.connections.map((connection) => (
            <ConnectionStatus key={connection.application_id} connection={connection} />
          ))}
        </ul>
      ) : null}
    </section>
  )
}

function ConnectionStatus({ connection }: { connection: UserProvisioningConnection }) {
  const t = useDictionary(userProvisioningDictionary)
  const state = {
    not_stopped: t.stateNotStopped,
    no_record: t.stateNoRecord,
    pending: t.statePending,
    in_flight: t.stateInFlight,
    succeeded: t.stateSucceeded,
    failed: t.stateFailed,
  }[connection.deprovisioning]
  const downstream = {
    absent: t.downstreamAbsent,
    active: t.downstreamActive,
    inactive: t.downstreamInactive,
  }[connection.downstream]
  const waiting = ['no_record', 'pending', 'in_flight'].includes(connection.deprovisioning)
  return (
    <li className="rounded-lg border border-slate-200 p-3 text-xs leading-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="min-w-0 break-words text-sm font-semibold text-slate-800">
          {connection.application_name}
        </span>
        <span className={`rounded px-2 py-0.5 font-medium ${stateTone[connection.deprovisioning]}`}>
          {state}
        </span>
      </div>
      {connection.deprovisioning === 'no_record' ? (
        <p className="mt-1 text-slate-600">
          {connection.disable_effect === 'none' ? t.noRecordOutOfScope : t.noRecordHelp}
        </p>
      ) : null}
      {waiting && connection.disable_effect === 'paused' ? (
        <p className="mt-1 text-amber-800">{t.pausedHelp}</p>
      ) : null}
      <p className="mt-1 text-slate-500">{downstream}</p>
      {connection.task ? (
        <a
          className="mt-1 inline-block font-semibold text-blue-700 hover:underline"
          aria-label={t.openTaskAria.replace('{application}', connection.application_name)}
          href={tenantURL(
            `/admin/applications/${encodeURIComponent(connection.application_id)}/provisioning?task=${encodeURIComponent(connection.task.id)}`,
          )}
        >
          {t.openTask}
        </a>
      ) : null}
    </li>
  )
}

// DisableDownstreamImpact は、無効化を確定する前に、連携先ごとに行うことを示す。
export function DisableDownstreamImpact({ userID }: { userID: string }) {
  const t = useDictionary(userProvisioningDictionary)
  const { view } = useUserProvisioning(userID)
  return (
    <section
      aria-labelledby="disable-downstream-heading"
      className="rounded-xl border border-slate-200 p-4 text-xs leading-5 text-slate-700"
    >
      <h3 id="disable-downstream-heading" className="font-semibold">
        {t.disableDownstreamHeading}
      </h3>
      <UnavailableNotice view={view} />
      {view.status === 'ready' && view.connections.length > 0 ? (
        <>
          <ul className="mt-1.5 grid max-h-48 gap-1.5 overflow-y-auto">
            {view.connections.map((connection) => (
              <li key={connection.application_id}>
                <span className="font-semibold">{connection.application_name}</span>
                <br />
                {
                  {
                    deactivate: t.disableDeactivates,
                    paused: t.disablePaused,
                    none: t.disableNone,
                  }[connection.disable_effect]
                }
              </li>
            ))}
          </ul>
          <p className="mt-2 text-slate-500">{t.disableSessionsNote}</p>
        </>
      ) : null}
    </section>
  )
}
