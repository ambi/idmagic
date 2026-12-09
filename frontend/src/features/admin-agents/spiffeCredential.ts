import {
  bindAdminAgentCredential,
  createAdminAgentSpiffeClient,
  createAgentWorkloadBinding,
} from '../../api'

// SpiffeCredentialInput は検査済みの SPIFFE ID の入力である。ワークロード ID 連携先は SPIFFE ID の
// トラストドメインから決めた、有効な spiffe の信頼設定である (REQ-IDMANAGEMENT-104)。
export type SpiffeCredentialInput = { trustBundleID: string; subjectPattern: string }

// SpiffeProgress は完了した段階の結果である。再試行は未完了の段階だけを呼ぶ。
export type SpiffeProgress = { clientID?: string; bound?: boolean; bindingID?: string }

// prepareSpiffeCredential は spiffe_jwt のクライアント、束縛、関連付けを順に作る。
// 段階が終わるたびに onProgress へ渡すので、失敗しても呼び出し元は完了した段階を保てる。
export async function prepareSpiffeCredential(
  csrfToken: string,
  agent: { id: string; name: string },
  scope: string,
  input: SpiffeCredentialInput,
  progress: SpiffeProgress,
  onProgress: (next: SpiffeProgress) => void,
): Promise<SpiffeProgress> {
  let next = progress
  const step = (patch: SpiffeProgress) => {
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
    const binding = await createAgentWorkloadBinding(csrfToken, input.trustBundleID, {
      subject_pattern: input.subjectPattern,
      agent_id: agent.id,
    })
    step({ bindingID: binding.id })
  }
  return next
}
