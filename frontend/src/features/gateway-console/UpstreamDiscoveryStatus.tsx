import { Button } from '../../components/ui/button'
import type { Dictionary } from './relayForm'
import type { UpstreamDiscoveryState } from './useUpstreamDiscovery'

// UpstreamDiscoveryStatus は中継先の認証の検出の経過と、検出できなかった理由を示す。どの結果でも、
// 認証を手で選んで登録を続けられる (REQ-UPSTREAMOAUTH-019)。
export function UpstreamDiscoveryStatus({
  state,
  onRetry,
  t,
}: {
  state: UpstreamDiscoveryState
  onRetry: () => void
  t: Dictionary
}) {
  const failures = {
    authentication_not_required: t.detectNoAuthentication,
    metadata_not_found: t.detectMetadataNotFound,
    metadata_invalid: t.detectMetadataInvalid,
    resource_mismatch: t.detectResourceMismatch,
    authorization_server_metadata_not_found: t.detectServerMetadataNotFound,
    authorization_server_metadata_invalid: t.detectServerMetadataInvalid,
    issuer_mismatch: t.detectIssuerMismatch,
    pkce_not_supported: t.detectPKCENotSupported,
    unreachable: t.detectUnreachable,
  }
  if (state.status === 'checking') {
    return (
      <p role="status" className="text-xs leading-5 text-slate-500">
        {t.detecting}
      </p>
    )
  }
  if (state.status === 'done' && state.result.authentication !== 'unknown') {
    return (
      <p role="status" className="text-xs leading-5 text-slate-500">
        {state.result.authentication === 'idmagic_token' ? t.detectedToken : t.detectedOAuth}
      </p>
    )
  }
  const reason =
    state.status === 'error'
      ? state.limited
        ? t.discoverRateLimited
        : t.detectFailed
      : failures[state.result.failure ?? 'metadata_invalid']
  return (
    <div role="status" className="flex flex-wrap items-center gap-2 text-xs leading-5">
      <p className="text-amber-800">
        {reason} {t.detectContinue}
      </p>
      <Button type="button" variant="outline" size="sm" onClick={onRetry}>
        {t.detectRetry}
      </Button>
    </div>
  )
}
