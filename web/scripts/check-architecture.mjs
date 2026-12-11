// Fails when src/ breaks the frontend architecture (guides/frontend). Run: make check-arch
// WEB_ROOT overrides the web directory (used to prove each rule fails). --print-legacy prints the legacy file list as JSON.
import { existsSync, readdirSync, readFileSync, statSync } from 'node:fs'
import { dirname, join, relative, resolve, sep } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = process.env.WEB_ROOT
  ? resolve(process.env.WEB_ROOT)
  : resolve(dirname(fileURLToPath(import.meta.url)), '..')
const src = join(root, 'src')
const quiet = process.argv.includes('--quiet')
const errors = []
const fail = (file, msg) => errors.push(`${file}: ${msg}`)
const posix = (p) => p.split(sep).join('/')

const LEGACY_DIRS = ['api', 'hooks', 'components', 'lib', 'mocks', 'stores', 'i18n']
const REQUIRED = [
  'index.ts',
  'types/index.ts',
  'components/index.ts',
  'api/keys.ts',
  'api/service.ts',
  'api/mappers.ts',
  'api/queries.ts',
  'api/mutations.ts',
]
const FORBIDDEN_DEPS = [
  '@reduxjs/toolkit', 'redux', 'react-redux', 'swr', 'mobx', 'jotai', 'recoil', 'valtio',
  'styled-components', '@emotion/react', '@emotion/styled', 'moment', 'next', 'react-router-dom',
  '@mui/material', '@chakra-ui/react', 'antd', '@mantine/core', 'axios', 'ky', 'got', 'node-fetch',
  'yup', 'valibot', 'joi', 'react-query',
]
const HTTP_LIBS = ['axios', 'ky', 'got', 'node-fetch']

function walk(dir) {
  if (!existsSync(dir)) return []
  return readdirSync(dir).flatMap((name) => {
    const p = join(dir, name)
    return statSync(p).isDirectory() ? walk(p) : [p]
  })
}

const GENERATED = /(routeTree|schema)\.gen\.ts$/
const files = walk(src).filter((f) => /\.[cm]?[jt]sx?$/.test(f) && !GENERATED.test(f))
const relOf = (f) => posix(relative(root, f)) // e.g. src/api/auth.ts
const inSrc = (f) => posix(relative(src, f)) // e.g. api/auth.ts

const legacyNow = files.map(relOf).filter((r) => LEGACY_DIRS.some((d) => r.startsWith(`src/${d}/`))).sort()
if (process.argv.includes('--print-legacy')) {
  console.log(JSON.stringify(legacyNow, null, 2))
  process.exit(0)
}

// ratchet: legacy folders may not grow; the list may not hold ghosts
const legacyFile = join(root, 'scripts/legacy-paths.json')
let legacy = new Set()
if (!existsSync(legacyFile)) {
  fail('scripts/legacy-paths.json', 'legacy-paths.json missing; run node web/scripts/check-architecture.mjs --print-legacy')
} else {
  const list = JSON.parse(readFileSync(legacyFile, 'utf8'))
  legacy = new Set(list)
  for (const r of legacyNow) if (!legacy.has(r)) fail(r, 'new file in a legacy folder; create a feature instead (make new-feature) and put shared code in src/shared')
  for (const r of list) if (!existsSync(join(root, r))) fail('scripts/legacy-paths.json', `stale entry ${r}; remove it`)
}

const IMPORT_RE =
  /(?:import|export)\s[^'";]*?from\s*['"]([^'"]+)['"]|import\s*['"]([^'"]+)['"]|import\(\s*['"]([^'"]+)['"]\s*\)|require\(\s*['"]([^'"]+)['"]\s*\)/g

for (const file of files) {
  const rel = inSrc(file)
  const isLegacy = legacy.has(relOf(file))
  const owner = rel.match(/^features\/([^/]+)\//)?.[1]
  // comments are not code: a commented-out import or colour must not fail the gate
  const text = readFileSync(file, 'utf8')
    .replace(/\/\*[\s\S]*?\*\//g, '')
    .replace(/(^|[^:'"`\\])\/\/.*$/gm, '$1')

  for (const m of text.matchAll(IMPORT_RE)) {
    const spec = m[1] ?? m[2] ?? m[3] ?? m[4]
    if (HTTP_LIBS.includes(spec) && !isLegacy) fail(rel, `imports ${spec}; use the typed client in @/shared/api/client`)
    let target = null
    if (spec.startsWith('@/')) target = spec.slice(2)
    else if (spec.startsWith('.')) target = posix(relative(src, resolve(dirname(file), spec)))
    target = target?.replace(/\.[cm]?[jt]sx?$/, '') ?? null
    if (!target) continue

    const tf = target.match(/^features\/([^/]+)(\/.*)?$/)
    if (tf) {
      const [, name, deep] = tf
      if (owner && name !== owner) fail(rel, `imports feature "${name}"; features are self-contained, move shared code to src/shared`)
      if (rel.startsWith('shared/')) fail(rel, `shared/ must not import from features/ ("${spec}")`)
      if (rel.startsWith('routes/') && deep) fail(rel, `routes import a feature through its barrel only: @/features/${name}`)
    }
    if (/^shared\/api(\/client(\/|$)|\/index)?$/.test(target) && !/^features\/[^/]+\/api\/service\.ts$/.test(rel) && rel !== 'shared/api/client.ts')
      fail(rel, 'the API client (and the shared/api barrel) may only be used in features/<feature>/api/service.ts')
  }

  if (!isLegacy && rel !== 'shared/api/client.ts' && /\bfetch\(/.test(text)) fail(rel, 'raw fetch(); go through the client in a feature service.ts')

  const checked = rel.startsWith('features/') || rel.startsWith('shared/')
  if (checked && !isLegacy) {
    const name = rel.split('/').at(-1)
    if (!/^[a-z0-9]+(-[a-z0-9]+)*(\.[a-z]+)?\.[cm]?[jt]sx?$/.test(name) && !name.endsWith('.d.ts')) fail(rel, 'file names are kebab-case')
    if (/(^|\/)hooks\//.test(rel) && name !== 'index.ts' && !name.startsWith('use-')) fail(rel, 'hook files start with use-')
    if (/(^|\/)stores\//.test(rel) && name !== 'index.ts' && !name.endsWith('-store.ts')) fail(rel, 'store files end with -store.ts')
  }
  if (file.endsWith('.tsx') && !isLegacy && !/^(components\/ui|shared\/components\/ui|styles)\//.test(rel)) {
    if (/['"`\s[]#[0-9a-fA-F]{3,8}\b/.test(text) || /\b(rgb|rgba|hsl|hsla|oklch)\(/.test(text))
      fail(rel, 'colour literal; use token classes (web/DESIGN.md, src/styles/tokens.css)')
    if (/\b(bg|text|border|ring|fill|stroke|from|to|via|outline|divide|decoration|accent|caret)-(slate|gray|zinc|neutral|stone|red|orange|amber|yellow|lime|green|emerald|teal|cyan|sky|blue|indigo|violet|purple|fuchsia|pink|rose)-\d{2,3}\b/.test(text))
      fail(rel, 'Tailwind palette colour; use token classes (web/DESIGN.md, src/styles/tokens.css)')
    if (/\bdark:(bg|text|border|ring|fill|stroke)-/.test(text)) fail(rel, 'no dark: colour overrides; tokens switch on the .dark class')
  }
  // routes/__root.tsx already keeps a boot flag in sessionStorage, so the rule covers features/ and shared/ only
  if (checked && !isLegacy && /\b(localStorage|sessionStorage)\b/.test(text) && !rel.startsWith('shared/lib/'))
    fail(rel, 'browser storage is touched in src/shared/lib only')
}

const featuresDir = join(src, 'features')
if (existsSync(featuresDir)) {
  for (const name of readdirSync(featuresDir).filter((n) => !n.startsWith('.'))) {
    if (!statSync(join(featuresDir, name)).isDirectory()) {
      fail(`features/${name}`, 'loose file in features/; every feature is a folder')
      continue
    }
    for (const req of REQUIRED) if (!existsSync(join(featuresDir, name, req))) fail(`features/${name}`, `missing ${req}`)
  }
}

const pkgFile = join(root, 'package.json')
if (existsSync(pkgFile)) {
  const pkg = JSON.parse(readFileSync(pkgFile, 'utf8'))
  for (const dep of Object.keys({ ...pkg.dependencies, ...pkg.devDependencies }))
    if (FORBIDDEN_DEPS.includes(dep)) fail('package.json', `"${dep}" is outside the chosen stack (guides/frontend/architecture.md)`)
}
for (const name of ['tailwind.config.ts', 'tailwind.config.js', 'tailwind.config.cjs'])
  if (existsSync(join(root, name))) fail(name, 'Tailwind v4 is configured in CSS (@theme); no JS config')

if (errors.length) {
  console.error(`Architecture check failed (${errors.length}):\n- ${errors.join('\n- ')}\nRules: guides/frontend/`)
  process.exit(1)
}
if (!quiet) console.log('Architecture check passed')
