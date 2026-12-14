import { readFile, writeFile } from 'node:fs/promises'
import { relative, resolve } from 'node:path'
import {
  parseConfiguration,
  parsePriorities,
  renderConfiguration,
  renderPriorities,
} from './generator.ts'

const root = resolve(import.meta.dir, '../..')
const configurationPath = resolve(root, 'backend/cmd/internal/bootstrap/startup-configuration.yaml')
const prioritiesPath = resolve(root, 'backend/shared/http/server_http/route-priority.yaml')
const configuration = parseConfiguration(Bun.YAML.parse(await readFile(configurationPath, 'utf8')))
const priorities = parsePriorities(
  Bun.YAML.parse(await readFile(prioritiesPath, 'utf8')),
  configuration,
)
const outputs = [
  [
    'backend/cmd/internal/bootstrap/startup_configuration_gen.go',
    renderConfiguration(configuration, priorities),
  ],
  ['backend/shared/http/server_http/route_priority_gen.go', renderPriorities(priorities)],
] as const
let stale = false
for (const [path, source] of outputs) {
  const formatted = Bun.spawnSync(['gofmt'], { stdin: new TextEncoder().encode(source) })
  if (formatted.exitCode !== 0) throw new Error(new TextDecoder().decode(formatted.stderr))
  const generated = new TextDecoder().decode(formatted.stdout)
  const output = resolve(root, path)
  if (process.argv.includes('--check')) {
    if ((await readFile(output, 'utf8').catch(() => '')) !== generated) {
      console.error(`${relative(root, output)} is stale; run mise run generate-startup`)
      stale = true
    }
  } else {
    await writeFile(output, generated, 'utf8')
  }
}
if (stale) process.exit(1)
const validation = Bun.spawnSync(
  ['go', 'run', './backend/cmd/idmagic-config-reference', '--validate'],
  {
    cwd: root,
    stdout: 'inherit',
    stderr: 'inherit',
  },
)
if (validation.exitCode !== 0) process.exit(validation.exitCode)
