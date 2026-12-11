// PreToolUse (Edit/Write): refuse edits to generated files, secrets and the AI guardrails themselves (list: protected.mjs).
import { readFileSync } from 'node:fs'
import { repoPath } from './paths.mjs'
import { EDIT_ONLY, PROTECTED } from './protected.mjs'

const input = JSON.parse(readFileSync(0, 'utf8'))
const file = input.tool_input?.file_path ?? input.tool_input?.notebook_path
if (!file) process.exit(0)

const projectDir = process.env.CLAUDE_PROJECT_DIR ?? process.cwd()
const rel = repoPath(projectDir, file)

for (const [pattern, message] of [...PROTECTED, ...EDIT_ONLY]) {
  if (pattern.test(rel) || pattern.test(rel.toLowerCase())) {
    console.error(`Blocked edit to ${rel}: ${message}`)
    process.exit(2)
  }
}
