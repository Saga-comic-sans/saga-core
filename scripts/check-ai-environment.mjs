// Verifies that guides / AGENTS.md / CLAUDE.md / skills / agents / commands / hooks / MCP config / checkers agree with
// each other and with the repo. Zero dependencies. Run: make check-ai (also in pre-commit and CI).
// CHECK_ROOT overrides the repo root (used to prove each rule fails).
import { spawnSync } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { basename, dirname, join, resolve, sep } from 'node:path'
import { fileURLToPath, pathToFileURL } from 'node:url'

const here = resolve(dirname(fileURLToPath(import.meta.url)), '..')
const root = process.env.CHECK_ROOT ? resolve(process.env.CHECK_ROOT) : here
const quiet = process.argv.includes('--quiet')
const errors = []
const fail = (file, msg) => errors.push(`${file}: ${msg}`)
const posix = (p) => p.split(sep).join('/')
const read = (p) => readFileSync(join(root, p), 'utf8')
const exists = (p) => existsSync(join(root, p))
const AREAS = ['web', 'backend']

/** Third-party skills copied verbatim. Must equal VENDORED_SKILLS in .claude/hooks/protected.mjs. */
const VENDORED_SKILLS = [
  'accessibility',
  'api-and-interface-design',
  'frontend-design',
  'golang-code-style',
  'golang-concurrency',
  'golang-context',
  'golang-continuous-integration',
  'golang-database',
  'golang-error-handling',
  'golang-grpc',
  'golang-lint',
  'golang-naming',
  'golang-project-layout',
  'golang-security',
  'golang-stretchr-testify',
  'golang-structs-interfaces',
  'golang-testing',
  'msw',
  'playwright-best-practices',
  'security-and-hardening',
  'supabase-postgres-best-practices',
  'tailwind-design-system',
  'tanstack-query-best-practices',
  'tanstack-router',
  'typescript-advanced-types',
  'vercel-composition-patterns',
  'vercel-react-best-practices',
  'vitest',
  'web-design-guidelines',
  'zod',
]
/** sha256 over every file of a folder (sorted posix paths + bytes). Same algorithm writes skills-lock.json treeHash. */
export function treeHash(dir) {
  const h = createHash('sha256')
  const walkAll = (d) =>
    readdirSync(d, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walkAll(join(d, e.name)) : [join(d, e.name)]))
  for (const f of walkAll(dir).map((f) => f.slice(dir.length + 1).split(sep).join('/')).sort())
    h.update(`${f}\0`).update(readFileSync(join(dir, f))).update('\0')
  return `sha256-${h.digest('hex')}`
}
const isVendored = (f) => VENDORED_SKILLS.some((s) => f.startsWith(`.claude/skills/${s}/`))

const SKIP = new Set(['node_modules', 'dist', '.git', 'coverage', 'out'])
function walk(dir) {
  if (!exists(dir)) return []
  return readdirSync(join(root, dir)).flatMap((name) => {
    if (SKIP.has(name)) return []
    const rel = posix(join(dir, name))
    return statSync(join(root, rel)).isDirectory() ? walk(rel) : [rel]
  })
}

const aiMarkdown = () =>
  [
    ...walk('guides'),
    ...walk('.claude').filter((f) => f.endsWith('.md')),
    'AGENTS.md',
    'CLAUDE.md',
    '.github/copilot-instructions.md',
    '.github/pull_request_template.md',
    ...AREAS.flatMap((a) => [`${a}/AGENTS.md`, `${a}/CLAUDE.md`]),
  ].filter((f) => f.endsWith('.md') && exists(f) && !isVendored(f))

// 1. links and path mentions resolve; make targets exist
const makefile = exists('Makefile') ? read('Makefile') : ''
const makeTargets = new Set([...makefile.matchAll(/^([a-zA-Z0-9_.-]+):/gm)].map((m) => m[1]))
const ROOTS = ['web/', 'backend/', 'guides/', 'docs/', '.claude/', '.githooks/', '.github/', 'scripts/', 'deploy/']
for (const file of aiMarkdown()) {
  const text = read(file)
  const dir = dirname(file)
  for (const m of text.matchAll(/\[[^\]]*\]\(([^)\s]+)\)/g)) {
    const target = m[1]
    if (/^(https?:|mailto:|#)/.test(target)) continue
    const path = decodeURIComponent(target.split('#')[0])
    if (path && !existsSync(resolve(join(root, dir), path))) fail(file, `broken link "${target}"`)
  }
  for (const m of text.matchAll(/`([^`\n]+)`/g)) {
    const token = m[1].trim()
    if (!ROOTS.some((r) => token.startsWith(r)) || /[*<>{}…$]|\.\.\.| /.test(token)) continue
    const clean = token.replace(/[.,:;]+$/, '').replace(/\/$/, '')
    if (/\.gen\.ts$|\/gen$|\/out$|\.local\//.test(clean)) continue // generated or local-only paths may not exist yet
    if (!exists(clean)) fail(file, `references missing path \`${token}\``)
  }
  const code = [...text.matchAll(/```[\s\S]*?```|`[^`\n]+`/g)].map((x) => x[0]).join('\n')
  for (const m of code.matchAll(/(?<![\w-])make\s+([a-z][\w-]*)/g))
    if (!makeTargets.has(m[1])) fail(file, `"make ${m[1]}" is not a Makefile target`)
}

// 2. every guide is linked from guides/README.md
{
  const readme = exists('guides/README.md') ? read('guides/README.md') : ''
  if (!readme) fail('guides/README.md', 'missing')
  for (const f of walk('guides').filter((p) => p.endsWith('.md') && p !== 'guides/README.md'))
    if (!readme.includes(`(${f.replace('guides/', '')})`)) fail('guides/README.md', `does not link ${f}`)
}

// 3. CLAUDE.md files import AGENTS.md; AGENTS.md stay thin indexes
for (const d of ['', ...AREAS.map((a) => `${a}/`)]) {
  const f = `${d}CLAUDE.md`
  if (!exists(f)) fail(f, 'missing')
  else if (read(f) !== '# CLAUDE.md\n\n@AGENTS.md\n') fail(f, 'must be exactly "# CLAUDE.md\\n\\n@AGENTS.md\\n"')
  const a = `${d}AGENTS.md`
  if (!exists(a)) {
    fail(a, 'missing')
    continue
  }
  const lines = read(a).split('\n').length
  if (lines > 120) fail(a, `${lines} lines; AGENTS.md is an index, move rules into guides/ and link them`)
  if (!/guides\//.test(read(a))) fail(a, 'must link guides/')
}
if (exists('AGENTS.md'))
  for (const a of AREAS)
    if (!read('AGENTS.md').includes(`${a}/AGENTS.md`)) fail('AGENTS.md', `repo map must point to ${a}/AGENTS.md`)

// 4. skills, agents, commands: front matter
function frontMatter(text) {
  const m = text.match(/^---\n([\s\S]*?)\n---\n?([\s\S]*)$/)
  if (!m) return null
  const fields = {}
  let last = null
  for (const line of m[1].split('\n')) {
    const kv = line.match(/^([\w-]+):\s*(.*)$/)
    if (kv) {
      last = kv[1]
      fields[last] = kv[2].replace(/^["']|["']$/g, '')
    } else if (last && /^\s+\S/.test(line)) fields[last] = `${fields[last]} ${line.trim()}`.trim()
  }
  return { fields, raw: m[1], body: m[2].trim() }
}
const names = (dir, filter) => (exists(dir) ? readdirSync(join(root, dir)).filter(filter).sort() : [])
const skills = names('.claude/skills', (n) => !n.startsWith('.'))
for (const s of skills) {
  const file = `.claude/skills/${s}/SKILL.md`
  const fm = exists(file) ? frontMatter(read(file)) : null
  if (!fm) {
    fail(file, 'missing or without front matter')
    continue
  }
  if (fm.fields.name !== s) fail(file, `front matter name must be "${s}"`)
  if (!fm.fields.description) fail(file, 'front matter needs a description')
  else if (!VENDORED_SKILLS.includes(s) && !/\bUse (when|for|at|on|before|only)\b/.test(fm.fields.description))
    fail(file, 'description must say what it is and "Use when ..."')
  // a skill never downloads code when it loads (load-time `!` commands run without asking)
  if (/!`[^`]*(npx |dlx |@latest|curl |wget )/.test(read(file)))
    fail(file, 'load-time command downloads code; use a pinned local tool')
}
for (const f of names('.claude/commands', (n) => n.endsWith('.md')))
  if (!frontMatter(read(`.claude/commands/${f}`))?.fields.description)
    fail(`.claude/commands/${f}`, 'front matter needs description')
for (const f of names('.claude/agents', (n) => n.endsWith('.md'))) {
  const c = frontMatter(read(`.claude/agents/${f}`))
  if (!c) {
    fail(`.claude/agents/${f}`, 'missing front matter')
    continue
  }
  if (c.fields.name !== basename(f, '.md')) fail(`.claude/agents/${f}`, `front matter name must be "${basename(f, '.md')}"`)
  if (!c.fields.description) fail(`.claude/agents/${f}`, 'front matter needs a description')
  if (c.fields.tools !== 'Read, Grep, Glob, Bash')
    fail(`.claude/agents/${f}`, 'agents are read-only: tools: Read, Grep, Glob, Bash')
}

// 5. skills / agents / commands listed in AGENTS.md exist, and every one that exists is listed
if (exists('AGENTS.md')) {
  const agents = read('AGENTS.md')
  const listed = (label) => {
    const line = agents.split('\n').find((l) => l.startsWith(`- ${label}:`)) ?? ''
    return [...line.matchAll(/`([\w-]+)`/g)].map((m) => m[1]).sort()
  }
  const actual = {
    Skills: skills,
    Agents: names('.claude/agents', (n) => n.endsWith('.md')).map((n) => basename(n, '.md')),
    Commands: names('.claude/commands', (n) => n.endsWith('.md')).map((n) => basename(n, '.md')),
  }
  for (const [label, have] of Object.entries(actual)) {
    const want = listed(label)
    for (const n of want) if (!have.includes(n)) fail('AGENTS.md', `${label.toLowerCase()} "${n}" is listed but does not exist`)
    for (const n of have)
      if (!want.includes(n)) fail('AGENTS.md', `${label.toLowerCase()} "${n}" exists but is not listed under "AI tooling"`)
  }
}

// 6. hooks wired in settings.json exist; bash-guard self-test passes
if (!exists('.claude/settings.json')) fail('.claude/settings.json', 'missing')
else {
  const settings = JSON.parse(read('.claude/settings.json'))
  for (const [event, groups] of Object.entries(settings.hooks ?? {}))
    for (const group of groups)
      for (const hook of group.hooks ?? [])
        for (const arg of hook.args ?? []) {
          const m = String(arg).match(/^\$\{CLAUDE_PROJECT_DIR\}\/(.+)$/)
          if (m && !exists(m[1])) fail('.claude/settings.json', `${event} hook points at missing file ${m[1]}`)
        }
  for (const hook of ['guard.mjs', 'bash-guard.mjs', 'guide-context.mjs', 'arch-check.mjs'])
    if (!JSON.stringify(settings.hooks ?? {}).includes(`.claude/hooks/${hook}`))
      fail('.claude/settings.json', `does not wire .claude/hooks/${hook}`)
}
if (exists('.claude/hooks/bash-guard.mjs')) {
  const test = spawnSync(process.execPath, [join(root, '.claude/hooks/bash-guard.mjs'), '--test', '--quiet'], {
    encoding: 'utf8',
    env: { ...process.env, CLAUDE_PROJECT_DIR: root },
  })
  if (test.status !== 0) fail('.claude/hooks/bash-guard.mjs', `self-test failed:\n${test.stderr || test.stdout}`)
}

// 7. paths.mjs maps only to guides that exist and covers both areas
if (exists('.claude/hooks/paths.mjs')) {
  const { guidesFor, GUIDE_RULES } = await import(pathToFileURL(join(root, '.claude/hooks/paths.mjs')).href)
  for (const [path, prefix] of Object.entries({
    'backend/internal/node/domain/x.go': 'guides/backend/',
    'web/src/router.tsx': 'guides/frontend/',
    'backend/api/openapi.yaml': 'guides/contracts.md',
  }))
    if (!guidesFor(path).some((g) => g.startsWith(prefix))) fail('.claude/hooks/paths.mjs', `${path} is not mapped to ${prefix}`)
  for (const g of new Set(GUIDE_RULES.flatMap(([, gs]) => gs))) if (!exists(g)) fail('.claude/hooks/paths.mjs', `maps to missing guide ${g}`)
}

// 8. vendored skills are pinned, licensed, listed, protected
{
  const protectedText = exists('.claude/hooks/protected.mjs') ? read('.claude/hooks/protected.mjs') : ''
  const listed = [
    ...(protectedText.match(/export const VENDORED_SKILLS = \[([^\]]*)\]/)?.[1] ?? '').matchAll(/['"]([^'"]+)['"]/g),
  ].map((m) => m[1])
  if (JSON.stringify([...listed].sort()) !== JSON.stringify([...VENDORED_SKILLS].sort()))
    fail('.claude/hooks/protected.mjs', 'VENDORED_SKILLS differs from scripts/check-ai-environment.mjs')
  const lock = exists('skills-lock.json') ? (JSON.parse(read('skills-lock.json')).skills ?? {}) : {}
  const workflow = exists('guides/general/ai-workflow.md') ? read('guides/general/ai-workflow.md') : ''
  for (const s of VENDORED_SKILLS) {
    if (!skills.includes(s)) fail(`.claude/skills/${s}`, 'vendored skill missing')
    if (!lock[s]?.commit) fail('skills-lock.json', `vendored skill ${s} is not pinned to a commit`)
    if (!lock[s]?.license) fail('skills-lock.json', `vendored skill ${s} has no license recorded`)
    if (skills.includes(s) && lock[s]?.treeHash !== treeHash(join(root, '.claude/skills', s)))
      fail(`.claude/skills/${s}`, 'content differs from the treeHash in skills-lock.json (vendored skills are never edited by hand)')
    if (!workflow.includes(`\`${s}\``)) fail('guides/general/ai-workflow.md', `vendored skill ${s} is not listed with its source`)
  }
  // a git-ignored file passes here but is missing from every clone and CI checkout
  const ignored = spawnSync('git', ['ls-files', '--others', '--ignored', '--exclude-standard', '.claude/skills'], { cwd: root, encoding: 'utf8' })
  for (const f of (ignored.stdout ?? '').split('\n').filter(Boolean))
    fail(f, 'vendored skill file is git-ignored, so clones and CI will not have it; un-ignore it in .gitignore')
  for (const s of Object.keys(lock)) if (!VENDORED_SKILLS.includes(s)) fail('skills-lock.json', `${s} is pinned but not in VENDORED_SKILLS`)
}

// 9. forbidden terms: this environment is about saga only
{
  const FORBIDDEN = /tis3a|تسعة|miqat|adhan|\bprayer|lapis|alexandria|nestjs|drizzle|\bexpo\b|@tis3a\//i
  const files = [
    ...walk('guides'),
    ...walk('.claude').filter((f) => !isVendored(f)),
    ...walk('.github'),
    ...walk('.githooks'),
    ...walk('scripts'),
    'AGENTS.md',
    'CLAUDE.md',
    ...AREAS.flatMap((a) => [`${a}/AGENTS.md`, `${a}/CLAUDE.md`]),
  ].filter((f) => exists(f) && f !== 'scripts/check-ai-environment.mjs')
  for (const f of files) {
    const hit = read(f).match(FORBIDDEN)
    if (hit) fail(f, `mentions "${hit[0]}", which is not saga (this environment must be about saga only)`)
  }
}

// 10. required files exist
for (const f of [
  'web/scripts/check-architecture.mjs',
  'web/scripts/new-feature.mjs',
  'web/scripts/legacy-paths.json',
  'backend/scripts/check-architecture.mjs',
  'backend/api/openapi.yaml',
  '.githooks/pre-commit',
  '.githooks/commit-msg',
  '.github/workflows/ci.yml',
  '.mcp.json',
  'skills-lock.json',
])
  if (!exists(f)) fail(f, 'missing')

if (errors.length) {
  console.error(`AI environment check failed (${errors.length}):\n- ${errors.join('\n- ')}\nRules: guides/general/ai-workflow.md`)
  process.exit(1)
}
if (!quiet) console.log('AI environment check passed')
