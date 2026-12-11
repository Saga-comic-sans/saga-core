// PreToolUse (Read/Edit/Write): tell the model which guides govern the file it is about to touch. Once per guide set per session.
import { existsSync, readFileSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

import { guidesFor, repoPath } from './paths.mjs'

const input = JSON.parse(readFileSync(0, 'utf8'))
const file = input.tool_input?.file_path
if (!file) process.exit(0)

const projectDir = process.env.CLAUDE_PROJECT_DIR ?? process.cwd()
const guides = guidesFor(repoPath(projectDir, file))
if (!guides.length) process.exit(0)

const marker = join(tmpdir(), `saga-guides-${input.session_id ?? 'session'}-${guides.join('+').replace(/\//g, '_')}`)
if (existsSync(marker)) process.exit(0)
writeFileSync(marker, '')

const message =
  `Touching ${repoPath(projectDir, file)}. Guides that govern it (read them if you have not this session): ${guides.join(', ')}. ` +
  'Rules are checked automatically (make check-arch, go vet, tsc); stay inside the issue scope; use the generators.'
process.stdout.write(
  JSON.stringify({ hookSpecificOutput: { hookEventName: 'PreToolUse', additionalContext: message } }),
)
