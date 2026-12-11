// Fails when backend/ breaks the Go architecture (guides/backend/architecture.md). Run: make check-arch
// BACKEND_ROOT overrides the backend directory (used to prove each rule fails).
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { basename, dirname, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = process.env.BACKEND_ROOT
  ? resolve(process.env.BACKEND_ROOT)
  : resolve(dirname(fileURLToPath(import.meta.url)), '..')
const quiet = process.argv.includes('--quiet')
const errors = []
const fail = (file, msg) => errors.push(`${file}: ${msg}`)
const posix = (p) => p.split(sep).join('/')

const goMod = existsSync(join(root, 'go.mod')) ? readFileSync(join(root, 'go.mod'), 'utf8') : ''
const MODULE = goMod.match(/^module\s+(\S+)/m)?.[1] ?? 'github.com/hikiuzrx/saga'

const GENERATED = [/^gen\//, /^internal\/database\/sqlc\//, /^internal\/node\/api\/gen\//]
const DOMAIN_BANNED = [
  'net/http',
  'google.golang.org/grpc',
  'github.com/jackc/pgx',
  'database/sql',
  'github.com/nats-io/',
  `${MODULE}/internal/database/sqlc`,
]

function walk(dir) {
  if (!existsSync(dir)) return []
  return readdirSync(dir).flatMap((name) => {
    if (name === 'node_modules' || name.startsWith('.')) return []
    const p = join(dir, name)
    return statSync(p).isDirectory() ? walk(p) : [p]
  })
}

function importsOf(text) {
  const out = []
  // blocks may be one-line (`import ( "a"; "b" )`), paths may use backticks; comments inside a block are not imports
  for (const block of text.matchAll(/^import\s*\(([\s\S]*?)\)/gm))
    for (const m of block[1].replace(/\/\/.*$/gm, '').replace(/\/\*[\s\S]*?\*\//g, '').matchAll(/["`]([^"`]+)["`]/g)) out.push(m[1])
  for (const m of text.matchAll(/^import\s+(?:[\w.]+\s+)?["`]([^"`]+)["`]/gm)) out.push(m[1])
  return out
}

const files = walk(root).filter((f) => f.endsWith('.go'))
for (const file of files) {
  const rel = posix(relative(root, file))
  if (GENERATED.some((re) => re.test(rel))) continue
  const text = readFileSync(file, 'utf8')
  const imports = importsOf(text)
  const internal = (i) => (i.startsWith(`${MODULE}/`) ? i.slice(MODULE.length + 1) : null)
  const isTest = rel.endsWith('_test.go')

  const inNode = rel.startsWith('internal/node/')
  const inPd = rel.startsWith('internal/pd/')
  const inShared = rel.startsWith('internal/platform/') || rel.startsWith('pkg/')
  const layer = rel.match(/^internal\/node\/([^/]+)\//)?.[1]

  for (const imp of imports) {
    const target = internal(imp)
    if (target) {
      if (inNode && target.startsWith('internal/pd')) fail(rel, `node imports pd ("${imp}"); node and pd never import each other`)
      if (inPd && target.startsWith('internal/node')) fail(rel, `pd imports node ("${imp}"); node and pd never import each other`)
      if (inShared && /^internal\/(node|pd)(\/|$)/.test(target))
        fail(rel, `shared kit imports ${target}; internal/platform and pkg import neither node nor pd`)
      if ((layer === 'api' || layer === 'grpc') && (target.startsWith('internal/node/store') || target.startsWith('internal/database/sqlc')))
        fail(rel, `${layer} imports ${target}; go through domain (guides/backend/architecture.md)`)
    }
    if (layer === 'domain' && !isTest && DOMAIN_BANNED.some((b) => imp === b || imp.startsWith(b.endsWith('/') ? b : `${b}/`)))
      fail(rel, `domain imports ${imp}; declare an interface in domain and implement it in store or api`)
  }

  if (!rel.startsWith('cmd/') && !isTest && !/^test\//.test(rel)) {
    const body = text.replace(/\/\/.*$/gm, '').replace(/\/\*[\s\S]*?\*\//g, '')
    if (/\b(fmt\.Print(f|ln)?|log\.Print(f|ln)?|println)\(/.test(body))
      fail(rel, 'prints outside cmd/; use internal/platform/log')
  }

  const pkg = text.match(/^package\s+(\w+)/m)?.[1]
  const dir = basename(dirname(file))
  if (pkg && pkg !== 'main' && !rel.startsWith('test/') && dirname(rel) !== '.' && pkg !== dir && pkg !== `${dir}_test`)
    fail(rel, `package ${pkg} does not match its directory "${dir}"`)
}

if (errors.length) {
  console.error(`Architecture check failed (${errors.length}):\n- ${errors.join('\n- ')}\nRules: guides/backend/architecture.md`)
  process.exit(1)
}
if (!quiet) console.log('Architecture check passed')
