import { getAdminGroup, getAdminUser } from '../../../api/admin'
import type { AdminAgent } from '../../../types'

// loadOwnerName は Agent の所有者の名前だけを引く。所有者が削除されていれば undefined を返し、
// 画面は ID のまま表示する。
export async function loadOwnerName(agent: AdminAgent): Promise<string | undefined> {
  try {
    if (agent.owner_group_id) return (await getAdminGroup(agent.owner_group_id)).group.name
    if (agent.owner_user_id) return (await getAdminUser(agent.owner_user_id)).preferred_username
  } catch {
    // 名前は補助の表示なので、引けなくても画面を止めない。
  }
  return undefined
}
