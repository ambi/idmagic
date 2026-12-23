import type { WorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { COMPOSITION_NAME, parseBoundaryDebt } from './boundary-fitness.ts'
import {
  analyzeModuleBoundaries,
  BOUNDARY_DEBT_PATH,
  RESPONSIBILITY_TABLE_PATH,
} from './check-boundaries.ts'
import { moduleContextMap, moduleGroups } from './module-dependency-diagram.ts'

/**
 * 責務表と境界検査の参照に、人が表へ記した関係と負債の区別を加える。
 * 関係の表の未知のモジュールと重複は、この図を描く文書サイトの生成（`check-site`）が拒否する。
 */
export async function generatedModuleDependencies(snapshot: WorkspaceSnapshot): Promise<string> {
  const analysis = await analyzeModuleBoundaries(snapshot)
  const source = await snapshot.read(RESPONSIBILITY_TABLE_PATH)
  const debt = parseBoundaryDebt(await snapshot.read(BOUNDARY_DEBT_PATH)).flatMap((entry) =>
    entry.targetModule
      ? [{ sourceModule: entry.sourceModule, targetModule: entry.targetModule }]
      : [],
  )
  return moduleContextMap(
    moduleGroups(source, COMPOSITION_NAME),
    analysis.dependencies,
    source,
    debt,
  )
}
