import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, resolve } from 'node:path'
import { cloudRunFiles } from './cloud-run.ts'
import { gkeCloudFiles } from './gke-cloud.ts'
import { gkeKubernetesFiles } from './gke-kubernetes.ts'
import { singleHostFiles } from './single-host.ts'

const root = resolve(import.meta.dir, '../../..')
const files = {
  ...(await singleHostFiles()),
  ...cloudRunFiles(),
  ...gkeCloudFiles(),
  ...gkeKubernetesFiles(),
}

if (process.argv.includes('--check')) {
  const stale: string[] = []
  for (const [path, content] of Object.entries(files)) {
    const current = await readFile(resolve(root, path), 'utf8').catch(
      (error: NodeJS.ErrnoException) => {
        if (error.code !== 'ENOENT') throw error
        return undefined
      },
    )
    if (current !== content) stale.push(path)
  }
  if (stale.length > 0) {
    for (const path of stale) console.error(`生成物が定義と一致しません。 ${path}`)
    console.error('mise run generate-infra で再生成してください。')
    process.exitCode = 1
  }
} else {
  for (const [path, content] of Object.entries(files)) {
    const target = resolve(root, path)
    await mkdir(dirname(target), { recursive: true })
    await writeFile(target, content, 'utf8')
  }
}
