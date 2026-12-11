// PostToolUse (Edit/Write): format and vet the edited Go file, run the architecture checker of the area it belongs to
// (and the AI-environment checker for guide/AI files). Violations go back to the model.
import { spawnSync } from 'node:child_process'
import { existsSync, readFileSync } from 'node:fs'
import { dirname, join } from 'node:path'

import { repoPath } from './paths.mjs'

const input = JSON.parse(readFileSync(0, 'utf8'))
const projectDir = process.env.CLAUDE_PROJECT_DIR ?? process.cwd()
const raw = input.tool_input?.file_path
if (!raw) process.exit(0)
const rel = repoPath(projectDir, raw)
const run = (cmd, args, cwd = projectDir) => spawnSync(cmd, args, { cwd, encoding: 'utf8' })
const failures = []
const out = (r) => (r.stdout || '') + (r.stderr || '')

if (/^backend\/.*\.go$/.test(rel) && existsSync(join(projectDir, rel))) {
  const backend = join(projectDir, 'backend')
  const inBackend = rel.slice('backend/'.length)
  const generated = /^(gen|internal\/database\/sqlc|internal\/node\/api\/gen)\//.test(inBackend)
  if (!generated) {
    const fmt = run('gofmt', ['-w', inBackend], backend)
    if (fmt.status !== 0) failures.push(`gofmt could not format ${rel}:\n${out(fmt)}`)
    const vet = run('go', ['vet', `./${dirname(inBackend)}/`], backend)
    if (vet.status !== 0) failures.push(`go vet on ${dirname(rel)}:\n${out(vet)}`)
  }
}
if (/^backend\//.test(rel)) {
  const checker = join(projectDir, 'backend/scripts/check-architecture.mjs')
  if (existsSync(checker)) {
    const r = run('node', [checker, '--quiet'])
    if (r.status !== 0) failures.push(out(r))
  }
}
if (/^web\//.test(rel)) {
  const checker = join(projectDir, 'web/scripts/check-architecture.mjs')
  if (existsSync(checker)) {
    const r = run('node', [checker, '--quiet'])
    if (r.status !== 0) failures.push(out(r))
  }
}
if (/^(guides|\.claude)\/|(^|\/)(AGENTS|CLAUDE)\.md$|\.env\.example$|^skills-lock\.json$|^\.github\/(copilot|pull_request)/.test(rel)) {
  const r = run('node', [join(projectDir, 'scripts/check-ai-environment.mjs'), '--quiet'])
  if (r.status !== 0) failures.push(out(r))
}
if (failures.length) {
  console.error(failures.join('\n'))
  process.exit(2)
}
