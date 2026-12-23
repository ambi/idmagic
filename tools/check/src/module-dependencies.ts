import type { WorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { COMPOSITION_NAME } from './boundary-fitness.ts'
import { analyzeModuleBoundaries, RESPONSIBILITY_TABLE_PATH } from './check-boundaries.ts'
import { moduleContextMap, moduleGroups } from './module-dependency-diagram.ts'

/**
 * 責務表と境界検査の参照に、人が表へ記した関係を加える。
 * 関係の表の未知のモジュールと重複は、この図を描く文書サイトの生成（`check-site`）が拒否する。
 */
export async function generatedModuleDependencies(snapshot: WorkspaceSnapshot): Promise<string> {
  const analysis = await analyzeModuleBoundaries(snapshot)
  const source = await snapshot.read(RESPONSIBILITY_TABLE_PATH)
  return moduleContextMap(moduleGroups(source, COMPOSITION_NAME), analysis.dependencies, source)
}
