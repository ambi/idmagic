import { afterEach, expect, it } from 'bun:test'
import { mkdtemp, rm } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { createWorkspaceSnapshot } from '../../workspace/src/workspace.ts'
import { checkUnspecifiedVocabulary } from './check-unspecified-vocabulary.ts'

const roots: string[] = []
afterEach(async () => {
  await Promise.all(roots.splice(0).map((root) => rm(root, { recursive: true, force: true })))
})

it('rejects Problem Details written by a route or its mapper when only another Context declares them', async () => {
  const root = await mkdtemp(join(tmpdir(), 'idmagic-vocabulary-'))
  roots.push(root)
  const files = {
    'spec/modules/jobs/main.tsp': '@operationId("ListJobs") op listJobs(): void;',
    'spec/modules/system/main.tsp':
      '@TypeSpec.OpenAPI.operationId("ReadSystem") op readSystem(): void;',
    'spec/generated/openapi/test.json': JSON.stringify({
      paths: {
        '/jobs': {
          get: {
            operationId: 'ListJobs',
            responses: { 200: {}, 404: {} },
          },
        },
        '/system': {
          get: {
            operationId: 'ReadSystem',
            responses: {
              404: {
                content: {
                  'application/problem+json': {
                    schema: { description: 'コードは system_only。' },
                  },
                },
              },
            },
          },
        },
      },
    }),
    'backend/jobs/routes.go': `package jobs
var jobErrorCodes = map[error]string{ErrBusy: "job_busy"}
func register(g *echo.Group) { g.GET("/jobs", handleJobs) }
func handleJobs(c *echo.Context) error {
  // return support.WriteProblem(c, http.StatusForbidden, "comment_only", "")
  if unavailable { return support.WriteProblem(c, http.StatusNotFound, "system_only", "") }
  return writeJobError(c, err)
}
func writeJobError(c *echo.Context, err error) error {
  switch {
  case errors.Is(err, ErrNotFound):
    return support.WriteProblem(c, http.StatusNotFound, "job_missing", "")
  case errors.Is(err, ErrBusy):
    return support.WriteProblem(c, 503, jobErrorCodes[err], "")
  default:
    return c.JSON(http.StatusBadRequest, map[string]string{"code": "not_problem_details"})
  }
}`,
  }
  await Promise.all(Object.entries(files).map(([path, body]) => Bun.write(join(root, path), body)))
  const check = () => {
    const snapshot = createWorkspaceSnapshot(root)
    return checkUnspecifiedVocabulary({
      ...snapshot,
      files: (path, excluded) =>
        path && !snapshot.exists(path) ? Promise.resolve([]) : snapshot.files(path, excluded),
    })
  }

  const outcome = await check()
  expect(outcome.ok).toBe(false)
  expect(outcome.lines.join('\n')).toContain('jobs: Problem Details code job_missing')
  expect(outcome.lines.join('\n')).toContain('jobs: Problem Details code job_busy')
  expect(outcome.lines.join('\n')).toContain('jobs: Problem Details code system_only')
  expect(outcome.lines.join('\n')).not.toMatch(/comment_only|not_problem_details/)

  await Bun.write(
    join(root, 'tools/check/returned-problem-debt.json'),
    JSON.stringify({ jobs: { errors: ['job_busy', 'job_missing', 'system_only'], events: [] } }),
  )
  expect((await check()).ok).toBe(true)

  await Bun.write(
    join(root, 'backend/jobs/routes.go'),
    files['backend/jobs/routes.go'].replace('"system_only"', '"job_missing"'),
  )
  const stale = await check()
  expect(stale.ok).toBe(false)
  expect(stale.lines.join('\n')).toContain('remove system_only')
})
