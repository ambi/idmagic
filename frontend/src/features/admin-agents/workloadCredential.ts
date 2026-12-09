import {
  bindAdminAgentCredential,
  createAdminAgentSpiffeClient,
  createAgentWorkloadBinding,
  registerWorkloadTrustBundle,
  type WorkloadTrustBundleRegisterInput,
} from '../../api'

// WorkloadCredentialInput は検査済みのワークロードの証明の入力である。信頼設定は既存のものを
// 選ぶか、新しい spiffe の信頼設定として作る (REQ-IDMANAGEMENT-104)。
export type WorkloadCredentialInput = {
  trustBundle: { id: string } | { create: WorkloadTrustBundleRegisterInput }
  subjectPattern: string
}

// WorkloadProgress は完了した段階の結果である。再試行は未完了の段階だけを呼ぶ。
export type WorkloadProgress = {
  trustBundleID?: string
  clientID?: string
  bound?: boolean
  bindingID?: string
}

// ensureTrustBundle は信頼設定の段階だけを進める。登録の画面は Agent を作る前にこれを呼び、
// サーバーが拒否しやすい段階を先に済ませる (REQ-IDMANAGEMENT-105)。
export async function ensureTrustBundle(
  csrfToken: string,
  input: WorkloadCredentialInput,
  progress: WorkloadProgress,
  onProgress: (next: WorkloadProgress) => void,
): Promise<WorkloadProgress> {
  if (progress.trustBundleID) return progress
  const trustBundleID =
    'id' in input.trustBundle
      ? input.trustBundle.id
      : (await registerWorkloadTrustBundle(csrfToken, input.trustBundle.create)).id
  const next = { ...progress, trustBundleID }
  onProgress(next)
  return next
}

// prepareWorkloadCredential は信頼設定、spiffe_jwt のクライアント、束縛、関連付けを順に作る。
// 段階が終わるたびに onProgress へ渡すので、失敗しても呼び出し元は完了した段階を保てる。
export async function prepareWorkloadCredential(
  csrfToken: string,
  agent: { id: string; name: string },
  scope: string,
  input: WorkloadCredentialInput,
  progress: WorkloadProgress,
  onProgress: (next: WorkloadProgress) => void,
): Promise<WorkloadProgress> {
  let next = await ensureTrustBundle(csrfToken, input, progress, onProgress)
  const step = (patch: WorkloadProgress) => {
    next = { ...next, ...patch }
    onProgress(next)
  }
  if (!next.clientID) {
    step({ clientID: await createAdminAgentSpiffeClient(csrfToken, { name: agent.name, scope }) })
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
