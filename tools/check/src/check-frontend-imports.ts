import type { WorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { disallowedFrontendImports, isFrontendImportTarget } from './frontend-imports.ts'
import type { CheckOutcome } from './runner.ts'

export async function checkFrontendImports(snapshot: WorkspaceSnapshot): Promise<CheckOutcome> {
  const files = (await snapshot.files('idmagic/frontend/src', ['node_modules'])).filter(
    isFrontendImportTarget,
  )
  const lines: string[] = []
  for (const path of files) {
    for (const found of disallowedFrontendImports(path, await snapshot.read(path))) {
      lines.push(
        `fail  ${path}:${found.line}: must not import ${found.target}; follow the dependency direction in docs/design/application/frontend.md`,
      )
    }
  }
  return {
    ok: lines.length === 0,
    lines:
      lines.length > 0
        ? lines
        : [`ok  ${files.length} frontend file(s) import only from the layers they may depend on`],
  }
}
