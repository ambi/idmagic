import type { WorkloadTrustBundleResponse } from '../../types'
import { useCallback, useEffect, useState } from 'react'
import {
  bindAdminAgentCredential,
  createAdminAgentWorkloadClient,
  createAgentWorkloadBinding,
  listWorkloadTrustBundles,
} from '../../api'

// WorkloadClientMethod は、鍵を持たずワークロードのトークンで認証するクライアントの方式である。
export type WorkloadClientMethod = 'spiffe_jwt' | 'federated_jwt'

// WorkloadCredentialInput は検査済みの入力である。trustBundleID は、画面が選んだ有効な
// ワークロード ID 発行元である (REQ-IDMANAGEMENT-104)。
export type WorkloadCredentialInput = {
  method: WorkloadClientMethod
  trustBundleID: string
  subjectPattern: string
}

// WorkloadProgress は完了した段階の結果である。再試行は未完了の段階だけを呼ぶ。
export type WorkloadProgress = {
  clientID?: string
  bound?: boolean
  bindingID?: string
}

// prepareWorkloadCredential は、ワークロードで認証するクライアント、束縛、関連付けを
// 順に作る。段階が終わるたびに onProgress へ渡すので、失敗しても呼び出し元は
// 完了した段階を保てる。
export async function prepareWorkloadCredential(
  csrfToken: string,
  agent: { id: string; name: string },
  scope: string,
  input: WorkloadCredentialInput,
  progress: WorkloadProgress,
  onProgress: (next: WorkloadProgress) => void,
): Promise<WorkloadProgress> {
  let next = progress
  const step = (patch: WorkloadProgress) => {
    next = { ...next, ...patch }
    onProgress(next)
  }
  if (!next.clientID) {
    step({
      clientID: await createAdminAgentWorkloadClient(csrfToken, {
        name: agent.name,
        scope,
        method: input.method,
      }),
    })
  }
  if (!next.bound) {
    await bindAdminAgentCredential(csrfToken, agent.id, next.clientID!)
    step({ bound: true })
  }
  if (!next.bindingID) {
    const binding = await createAgentWorkloadBinding(csrfToken, input.trustBundleID, {
      subject_pattern: input.subjectPattern,
      agent_id: agent.id,
    })
    step({ bindingID: binding.id })
  }
  return next
}

// useWorkloadTrustBundles は有効な信頼設定を読む。無効な信頼設定はトークンを検証しないので、
// 対応先に使わない。profile を渡すと、その種別だけに絞る。
export function useWorkloadTrustBundles(
  profile: WorkloadTrustBundleResponse['profile'] | undefined,
  enabled: boolean,
) {
  const [bundles, setBundles] = useState<WorkloadTrustBundleResponse[]>()
  const [failed, setFailed] = useState(false)
  const reload = useCallback(async () => {
    setFailed(false)
    try {
      setBundles(await listWorkloadTrustBundles())
    } catch {
      setFailed(true)
    }
  }, [])
  useEffect(() => {
    if (enabled && bundles === undefined) void reload()
  }, [enabled, bundles, reload])
  const usable = bundles?.filter(
    (bundle) => bundle.status === 'enabled' && (!profile || bundle.profile === profile),
  )
  return { bundles: usable, failed, reload }
}

export type WorkloadTrustBundles = ReturnType<typeof useWorkloadTrustBundles>
