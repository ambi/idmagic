import { useCallback, useEffect, useState } from 'react'
import {
  bindAdminAgentCredential,
  createAdminAgentWorkloadClient,
  createAgentWorkloadBinding,
  listWorkloadTrustBundles,
} from '../../api'
import type { WorkloadTrustBundle } from '../../types'

// WorkloadClientMethod は、鍵を持たずワークロードのトークンで認証するクライアントの方式である。
export type WorkloadClientMethod = 'spiffe_jwt' | 'federated_jwt'

// WorkloadCredentialInput は検査済みの入力である。ワークロード ID 連携先は、手段ごとに
// 画面が選んだ有効な信頼設定である (REQ-IDMANAGEMENT-104)。
export type WorkloadCredentialInput = {
  method: WorkloadClientMethod
  trustBundleID: string
  subjectPattern: string
}

// WorkloadProgress は完了した段階の結果である。再試行は未完了の段階だけを呼ぶ。
export type WorkloadProgress = { clientID?: string; bound?: boolean; bindingID?: string }

// prepareWorkloadCredential はワークロードで認証するクライアント、束縛、関連付けを順に作る。
// 段階が終わるたびに onProgress へ渡すので、失敗しても呼び出し元は完了した段階を保てる。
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

// useWorkloadTrustBundles は、種別が profile の有効な信頼設定を読む。無効な信頼設定は
// トークンを検証しないので、対応先に使わない。
export function useWorkloadTrustBundles(profile: WorkloadTrustBundle['profile'], enabled: boolean) {
  const [bundles, setBundles] = useState<WorkloadTrustBundle[]>()
  const [failed, setFailed] = useState(false)
  const reload = useCallback(async () => {
    setFailed(false)
    try {
      const all = await listWorkloadTrustBundles()
      setBundles(all.filter((bundle) => bundle.profile === profile && bundle.status === 'enabled'))
    } catch {
      setFailed(true)
    }
  }, [profile])
  useEffect(() => {
    if (enabled && bundles === undefined) void reload()
  }, [enabled, bundles, reload])
  return { bundles, failed, reload }
}

export type WorkloadTrustBundles = ReturnType<typeof useWorkloadTrustBundles>
