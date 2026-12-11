// Path helpers shared by the hooks.
// 1. repoPath: compare what the filesystem will really touch. realpath resolves symlinks and, on case-insensitive disks
//    (macOS), the on-disk case, so `.CLAUDE/x` or a link to `.githooks/` cannot dodge a protected-path pattern.
// 2. GUIDE_RULES / guidesFor: which guides govern a path (used by guide-context.mjs, checked by check-ai-environment.mjs).
import { existsSync, realpathSync } from 'node:fs'
import { basename, dirname, relative, resolve } from 'node:path'

const real = (p) => {
  if (existsSync(p)) return realpathSync.native(p)
  const parent = dirname(p)
  return parent === p ? p : resolve(real(parent), basename(p))
}

/** Repo-relative posix path of `file` as the filesystem resolves it; an absolute path when it leaves the repo. */
export function repoPath(projectDir, file) {
  const root = real(resolve(projectDir))
  const target = real(resolve(projectDir, file.replace(/^~(?=\/)/, process.env.HOME ?? '~')))
  const rel = relative(root, target).split('\\').join('/')
  return rel.startsWith('..') ? target : rel
}

const b = 'guides/backend/'
const f = 'guides/frontend/'

/** First match wins: specific folders first, then the per-area catch-all. [pattern, guides] */
export const GUIDE_RULES = [
  [/^backend\/api\/openapi\.yaml$|^backend\/api\/oapi-codegen\.yaml$/, ['guides/contracts.md', `${b}http-api.md`]],
  [/^backend\/internal\/node\/api\//, [`${b}http-api.md`, `${b}errors.md`]],
  [/^backend\/internal\/node\/(store|outbox|inbox)\/|^backend\/db\/|^backend\/sqlc\.yaml$|^backend\/internal\/database\//, [`${b}database.md`, `${b}architecture.md`]],
  [/^backend\/internal\/node\/domain\//, [`${b}architecture.md`, `${b}errors.md`]],
  [/^backend\/internal\/platform\/(mtls|config)\/|^deploy\/pki\//, [`${b}security.md`, `${b}config-env.md`]],
  [/^backend\/(test)\//, [`${b}testing.md`]],
  [/^backend\//, [`${b}architecture.md`, `${b}naming-and-style.md`]],
  [/^web\/src\/features\/[^/]+\/api\//, [`${f}data-layer.md`, `${f}react-and-typescript.md`]],
  [/^web\/src\/(features\/[^/]+\/stores\/|shared\/stores\/|stores\/)/, [`${f}state-management.md`]],
  [/^web\/src\/features\//, [`${f}feature-modules.md`, `${f}react-and-typescript.md`]],
  [/^web\/src\/routes\//, [`${f}routing.md`, `${f}architecture.md`]],
  [/^web\/src\/(api|hooks)\//, [`${f}data-layer.md`, `${f}architecture.md`]],
  [/^web\/src\/i18n\//, [`${f}i18n.md`]],
  [/^web\/src\/(components|styles)\/|^web\/src\/shared\/(components|styles)\//, [`${f}ui.md`, `${f}accessibility-and-performance.md`]],
  [/^web\/(tests|e2e)\//, [`${f}testing.md`]],
  [/^web\//, [`${f}architecture.md`, `${f}naming-and-style.md`]],
  [
    /^(guides\/|AGENTS\.md|CLAUDE\.md|(web|backend)\/(AGENTS|CLAUDE)\.md|\.claude\/|\.githooks\/|scripts\/check-)/,
    ['guides/general/ai-workflow.md'],
  ],
]

/** Guides governing a repo-relative path, or [] when none. */
export const guidesFor = (rel) => GUIDE_RULES.find(([p]) => p.test(rel))?.[1] ?? []
