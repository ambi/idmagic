import { useCallback, useEffect, useState } from 'react'
import {
  bindAdminAgentCredential,
  createAdminAgentWorkloadClient,
  createAgentWorkloadBinding,
  listWorkloadTrustBundles,
  registerWorkloadTrustBundle,
  type WorkloadTrustBundleRegisterInput,
} from '../../api'
import type { WorkloadTrustBundle } from '../../types'

// WorkloadClientMethod は、鍵を持たずワークロードのトークンで認証するクライアントの方式である。
export type WorkloadClientMethod = 'spiffe_jwt' | 'federated_jwt'

// WorkloadCredentialInput は検査済みの入力である。trustBundle は関連付けるワークロード ID 連携先で、
// 手段ごとに画面が選んだ有効な信頼設定 (REQ-IDMANAGEMENT-104) か、発行元のプリセットが
// 最初の段階で登録する信頼設定 (REQ-IDMANAGEMENT-118) である。
export type WorkloadCredentialInput = {
  method: WorkloadClientMethod
  trustBundle: { id: string } | { register: WorkloadTrustBundleRegisterInput }
  subjectPattern: string
}

// WorkloadProgress は完了した段階の結果である。再試行は未完了の段階だけを呼ぶ。
export type WorkloadProgress = {
  trustBundleID?: string
  clientID?: string
  bound?: boolean
  bindingID?: string
}

// prepareWorkloadCredential は、必要なら信頼設定を登録し、ワークロードで認証するクライアント、
// 束縛、関連付けを順に作る。段階が終わるたびに onProgress へ渡すので、失敗しても呼び出し元は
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
  if (!next.trustBundleID) {
    const trustBundle = input.trustBundle
    step({
      trustBundleID:
        'id' in trustBundle
          ? trustBundle.id
          : (await registerWorkloadTrustBundle(csrfToken, trustBundle.register)).id,
    })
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
    const binding = await createAgentWorkloadBinding(csrfToken, next.trustBundleID!, {
      subject_pattern: input.subjectPattern,
      agent_id: agent.id,
    })
    step({ bindingID: binding.id })
  }
  return next
}

// useAllWorkloadTrustBundles は、状態と種別によらずテナントの信頼設定を読む。発行元の
// プリセットは、無効な信頼設定や種別の異なる信頼設定も、同じ発行元として見つける必要がある。
export function useAllWorkloadTrustBundles(enabled: boolean) {
  const [bundles, setBundles] = useState<WorkloadTrustBundle[]>()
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
  return { bundles, failed, reload }
}

// useWorkloadTrustBundles は、種別が profile の有効な信頼設定を読む。無効な信頼設定は
// トークンを検証しないので、対応先に使わない。
export function useWorkloadTrustBundles(profile: WorkloadTrustBundle['profile'], enabled: boolean) {
  const all = useAllWorkloadTrustBundles(enabled)
  const bundles = all.bundles?.filter(
    (bundle) => bundle.profile === profile && bundle.status === 'enabled',
  )
  return { bundles, failed: all.failed, reload: all.reload }
}

export type WorkloadTrustBundles = ReturnType<typeof useWorkloadTrustBundles>
