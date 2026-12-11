// PreToolUse (Bash): the shell must not do what the edit guard forbids, nor break the git and dependency rules.
// deny = a rule says never; ask = allowed only with the owner's yes. Lists live in protected.mjs.
// Self-test: node .claude/hooks/bash-guard.mjs --test  (run by check:ai)
import { execFileSync } from 'node:child_process'
import { globSync, readFileSync } from 'node:fs'
import { basename, isAbsolute, resolve } from 'node:path'

import { repoPath } from './paths.mjs'
import { ASK, CASES, DENY, PROTECTED, PROTECTED_BRANCHES, SECRET } from './protected.mjs'

const projectDir = process.env.CLAUDE_PROJECT_DIR ?? process.cwd()
/** Commands whose stdin or `-c` argument is itself a program: their heredocs and `-c` strings are checked like commands. */
const SHELLS = new Set([
  'bash',
  'sh',
  'zsh',
  'dash',
  'ksh',
  'fish',
  'node',
  'python',
  'python3',
  'perl',
  'ruby',
  'php',
  'eval',
  'xargs',
  'env',
  'sudo',
])

/** Split a shell command into segments of words. Quoted words keep `quoted: true`; heredoc bodies are dropped. */
export function lex(command) {
  const segments = [[]]
  const seg = () => segments.at(-1)
  let i = 0
  let word = null
  const push = () => {
    if (word) seg().push(word)
    word = null
  }
  const pendingHeredocs = []
  while (i < command.length) {
    const c = command[i]
    if (c === '\n') {
      push()
      segments.push([])
      const tags = pendingHeredocs
        .splice(0)
        .filter((h) => !h.program)
        .map((h) => h.tag)
      if (!tags.length) i++
      for (const tag of tags) {
        // the body ends at the first line that is exactly the tag; skip it, it is data, not commands
        const end = new RegExp(`\\n[\\t ]*${tag}(?=\\n|$)`).exec(command.slice(i))
        i = end ? i + end.index + end[0].length : command.length
      }
      continue
    }
    if (c === "'" || c === '"') {
      const close = command.indexOf(c, i + 1)
      const text = command.slice(i + 1, close < 0 ? command.length : close)
      word = { w: (word?.w ?? '') + text, quoted: true }
      i = close < 0 ? command.length : close + 1
      continue
    }
    if (c === '\\' && i + 1 < command.length) {
      word = { w: (word?.w ?? '') + command[i + 1], quoted: word?.quoted ?? false }
      i += 2
      continue
    }
    if (/\s/.test(c)) {
      push()
      i++
      continue
    }
    const op = command.slice(i).match(/^(&&|\|\||;|\||&>|[0-9]?>[>|]?|<<-?|<)/)?.[0]
    if (op) {
      push()
      if (['&&', '||', ';', '|'].includes(op)) segments.push([])
      else if (op.startsWith('<<')) {
        const tag = command.slice(i + op.length).match(/^\s*['"]?([\w-]+)['"]?/)
        if (tag) {
          // a heredoc read by a shell or interpreter is code: keep lexing its body as commands
          pendingHeredocs.push({
            tag: tag[1],
            program: SHELLS.has(seg().find((x) => !x.op)?.w ?? ''),
          })
          i += op.length + tag[0].length
          continue
        }
      } else seg().push({ w: op, op: true })
      i += op.length
      continue
    }
    word = { w: (word?.w ?? '') + c, quoted: word?.quoted ?? false }
    i++
  }
  push()
  return segments.filter((s) => s.length)
}

const toRel = (p) => repoPath(projectDir, p)
/** Protected patterns are lowercase; on a case-insensitive disk `.Claude/x` is `.claude/x`. */
const matchesPath = (re, rel) => re.test(rel) || re.test(rel.toLowerCase())

/** Words of a segment this command writes to (redirect targets, file arguments of writing tools). */
function writtenPaths(words) {
  const out = []
  words.forEach((x, i) => {
    if (x.op && />/.test(x.w) && words[i + 1]) out.push(words[i + 1].w)
  })
  const plain = words.filter((x) => !x.op)
  // fail closed: any word may be the real command (wrappers vary and take values), so read every position
  plain.forEach((word, k) => {
    const cmd = basename(word.w)
    const args = plain
      .slice(k + 1)
      .filter((x) => !x.w.startsWith('-'))
      .map((x) => x.w)
    const flags = plain.slice(k + 1).map((x) => x.w)
    if (['tee', 'rm', 'truncate', 'unlink', 'shred', 'mv', 'touch', 'chmod', 'chown', 'ed', 'ex', 'vi', 'vim', 'nano', 'emacs'].includes(cmd))
      out.push(...args)
    if (['cp', 'install', 'rsync'].includes(cmd) && args.length) out.push(args.at(-1))
    // `-t DIR` / `--target-directory DIR`, `curl -o F`, `wget -O F`, `tar -C DIR`, `unzip -d DIR`: the value after the flag is written
    const valueAfter = (re) =>
      flags.flatMap((f, j) => (re.test(f) ? [f.includes('=') ? f.split('=').slice(1).join('=') : flags[j + 1]] : []))
    if (['cp', 'install', 'mv', 'ln'].includes(cmd)) out.push(...valueAfter(/^(-[a-zA-Z]*t|--target-directory(=.*)?)$/))
    if (cmd === 'curl') out.push(...valueAfter(/^(-[a-zA-Z]*o|--output(=.*)?)$/))
    if (cmd === 'wget') out.push(...valueAfter(/^(-[a-zA-Z]*O|--output-document(=.*)?)$/))
    if (cmd === 'tar') out.push(...valueAfter(/^(-C|--directory(=.*)?)$/))
    if (cmd === 'unzip') out.push(...valueAfter(/^-d$/))
    if (['awk', 'gawk'].includes(cmd) && flags.includes('inplace')) out.push(...args)
    if (cmd === 'ln') out.push(...args) // a link to a protected file is a way to write it
    if ((cmd === 'sed' || cmd === 'perl') && flags.some((f) => /^(-[a-z]*i|--in-place(=.*)?)$/.test(f))) out.push(...args)
    if (cmd === 'dd') out.push(...args.filter((a) => a.startsWith('of=')).map((a) => a.slice(3)))
  })
  return out
}

function currentBranch() {
  try {
    return execFileSync('git', ['rev-parse', '--abbrev-ref', 'HEAD'], {
      cwd: projectDir,
      encoding: 'utf8',
      stdio: ['ignore', 'pipe', 'ignore'],
    }).trim()
  } catch {
    return ''
  }
}

function gitDecision(words, branch) {
  const w = words.filter((x) => !x.op)
  // skip global options (git -C dir -c k=v --git-dir=x push ...); the ones without `=` take the next word as value
  let k = 1
  while (w[k]?.w.startsWith('-'))
    k += /^(-C|-c|--git-dir|--work-tree|--namespace|--exec-path|--config-env)$/.test(w[k].w) ? 2 : 1
  const sub = w[k]?.w
  const rest = w.slice(k + 1)
  // quoting does not change what git receives, so quoted flags count too
  const flags = rest.filter((x) => x.w.startsWith('-')).map((x) => x.w)
  const args = rest.filter((x) => !x.w.startsWith('-')).map((x) => x.w)
  const has = (...f) => flags.some((x) => f.includes(x))

  if (w.some((x) => x.w === '--no-verify') || (sub === 'commit' && flags.some((f) => /^-[a-zA-Z]*n[a-zA-Z]*$/.test(f))))
    return ['deny', 'Never bypass the git hooks (--no-verify / -n). Fix what the hook reports.']
  if (sub === 'push') {
    if (has('--force', '--mirror', '--all') || flags.some((f) => /^-[a-zA-Z]*f[a-zA-Z]*$/.test(f)) || args.some((a) => a.startsWith('+')))
      return ['deny', 'Never force-push or push every branch (guides/general/git-and-commits.md).']
    if (flags.some((f) => f.startsWith('--force-with-lease')))
      return ['ask', 'Force-push with lease rewrites the remote branch. Owner must confirm.']
    const refs = args.slice(1)
    // `HEAD` is the current branch; `refs/heads/x` is `x`
    const targets = (refs.length ? refs.map((r) => r.split(':').at(-1)) : [branch]).map((t) =>
      t === 'HEAD' ? branch : t.replace(/^refs\/heads\//, ''),
    )
    const hit = targets.find((t) => PROTECTED_BRANCHES.includes(t))
    if (hit) return ['deny', `Never push directly to ${hit}; open a PR to master (guides/general/git-and-commits.md).`]
  }
  const hooksOverride = w.find((x) => /^core\.hookspath=/i.test(x.w))
  if (hooksOverride && hooksOverride.w.split('=')[1] !== '.githooks')
    return ['deny', 'core.hooksPath must stay .githooks (the pre-commit and commit-msg gates).']
  if (sub === 'config' && rest.some((x) => /^core\.hookspath$/i.test(x.w)) && !rest.some((x) => x.w === '.githooks'))
    return ['deny', 'core.hooksPath must stay .githooks (the pre-commit and commit-msg gates).']
  if (sub === 'filter-branch') return ['deny', 'Never rewrite published history.']
  if (sub === 'reset' && has('--hard')) return ['ask', 'git reset --hard discards work. Owner must confirm.']
  if (sub === 'clean' && flags.some((f) => /^-[a-zA-Z]*f/.test(f)))
    return ['ask', 'git clean -f deletes untracked files. Owner must confirm.']
  if (
    (sub === 'checkout' && rest.some((x) => x.w === '--' || x.w === '.')) ||
    (sub === 'restore' && !has('--staged', '-S'))
  )
    return ['ask', 'Discards uncommitted changes. Owner must confirm.']
  if (sub === 'stash' && ['drop', 'clear'].includes(args[0]))
    return ['ask', 'Deletes stashed work. Owner must confirm.']
  if (sub === 'branch' && has('-D')) return ['ask', 'Force-deletes a branch. Owner must confirm.']
  // never commit or push unless the owner asks in this session (a loaded skill's allowed-tools could pre-approve them)
  if (sub === 'commit' || sub === 'push')
    return ['ask', `git ${sub}: only when the owner asked for it in this session (guides/general/git-and-commits.md).`]
  return null
}

const ENV_IN_TEXT = /(^|[\s/'"=:(<>|;&`{,])\.env(?!\.example\b)(?![\w-])(\.[\w-]+)?/
/** Shell glob -> anchored RegExp: `*`, `?`, `[...]` / `[!...]` classes, `{a,b}` braces; everything else literal. */
function globToRegExp(glob) {
  let out = ''
  for (let i = 0; i < glob.length; i++) {
    const c = glob[i]
    if (c === '*') out += '[^/]*'
    else if (c === '?') out += '[^/]'
    else if (c === '[' && glob.indexOf(']', i + 2) > 0) {
      const close = glob.indexOf(']', i + 2)
      const body = glob.slice(i + 1, close).replace(/^!/, '^').replace(/[\\\]]/g, '\\$&')
      out += `[${body}]`
      i = close
    } else if (c === '{' && glob.indexOf('}', i) > 0) {
      const close = glob.indexOf('}', i)
      out += `(?:${glob.slice(i + 1, close).split(',').map((p) => globToRegExp(p).source.slice(1, -1)).join('|')})`
      i = close
    } else out += c.replace(/[.*+?^${}()|[\]\\/]/g, '\\$&')
  }
  return new RegExp(`^${out}$`)
}
const SECRET_NAMES = ['.env', '.env.local', '.env.production', '.env.development', '.env.test', '.env.testing', '.env.staging']
/** A glob word that can expand to a secret: by name (even if absent) or by what it matches on disk. */
const globMatchesSecret = (word, at, cwd) => {
  if (!/[*?[{]/.test(word)) return false
  const base = word.split('/').at(-1) ?? word
  if (SECRET_NAMES.some((name) => globToRegExp(base).test(name))) return true
  // compare the pattern as it resolves from the tracked cwd, not from the repo root
  const dir = at(word.split('/').slice(0, -1).join('/') || '.')
  const rel = (dir && !dir.startsWith('/') ? `${dir}/` : '') + base
  if (['deploy/pki/out/x', 'deploy/pki/out/ca.key'].some((p) => globToRegExp(rel).test(p) || globToRegExp(word).test(p))) return true
  // expand on disk only for bounded patterns inside the repo: no absolute paths, no `**`, no climbing out
  if (isAbsolute(word) || word.includes('**') || word.startsWith('~') || dir.startsWith('/')) return false
  try {
    return globSync(word, { cwd }).slice(0, 500).some((f) => matchesPath(SECRET, at(f)))
  } catch {
    return true // cannot tell: fail closed
  }
}

const INTERPRETERS = new Set(['node', 'python', 'python3', 'perl', 'ruby', 'php'])

let trackedTop
/** Top-level names git tracks (web, backend, .claude, ...): deleting one wholesale wipes part of the repo. */
const topLevel = () => {
  if (trackedTop) return trackedTop
  try {
    const out = execFileSync('git', ['ls-files'], { cwd: projectDir, encoding: 'utf8', stdio: ['ignore', 'pipe', 'ignore'] })
    trackedTop = new Set(out.split('\n').filter(Boolean).map((f) => f.split('/')[0]))
  } catch {
    trackedTop = new Set()
  }
  return trackedTop
}
/** A delete target that is root, home, the repo, an ancestor of it, .git or a whole top-level folder of it. */
function wipes(raw, at) {
  if (/^(\/|~|\$HOME|\$\{HOME\})\/?\*?$/.test(raw) || raw === '*') return true
  const rel = at(raw).replace(/\/$/, '')
  if (rel === '' || rel === '.git') return true
  if (rel.startsWith('/')) return `${projectDir}/`.startsWith(`${rel}/`)
  return !rel.includes('/') && topLevel().has(rel)
}

/** @returns {[decision: 'deny'|'ask', reason: string] | null} */

export function decide(command, branch = currentBranch()) {
  // secrets are refused wherever the name appears: inside quotes, `bash -c` strings, interpreter code
  // `$(echo .en)v`, `.e"n"v`: test the text again with substitutions and quotes taken out
  const unwrapped = command.replace(/\$\(\s*(echo|printf)\s+/g, '').replace(/[)`'"]/g, '')
  if (ENV_IN_TEXT.test(command) || ENV_IN_TEXT.test(unwrapped))
    return [
      'deny',
      'A .env file holds secrets: never read, print, copy or write it from an AI session. Use .env.example.',
    ]
  // code fed to an interpreter through a heredoc or a pipe is scanned like `-c` code
  const fedCode = []
  const INTERP = String.raw`(?:^|[\s;&|(])(?:node|python3?|perl|ruby|php)\b[^\n]*?`
  // here-string: interp <<< "code"
  for (const m of command.matchAll(new RegExp(`${INTERP}<<<\\s*([^\\n]*)`, 'g'))) fedCode.push(m[1])
  // heredoc with any delimiter word (quoted or not); the body runs to the delimiter line or the end
  for (const m of command.matchAll(new RegExp(`${INTERP}<<-?(?!<)\\s*(['"]?)([^\\s'"<>;&|]+)\\1[^\\n]*\\n?([\\s\\S]*)`, 'g'))) {
    const tag = m[2].replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
    const body = m[3].split(new RegExp(`\\n[\\t ]*${tag}(?=\\n|$)`))[0]
    fedCode.push(body)
  }
  if (new RegExp(`${INTERP}<<`).test(command) && !fedCode.length)
    return ['deny', 'Could not read the code fed to the interpreter; write it to a file and run that instead.']
  if (/\|\s*(?:sudo\s+)?(?:node|python3?|perl|ruby|php)(?:\s+-)?\s*(?:$|[;&|)\n])/.test(command)) fedCode.push(command)
  let ask = null
  let cwd = projectDir // `cd` is followed so `cd .githooks && echo x > p` is seen as a write to .githooks/p
  const at = (raw) => toRel(isAbsolute(raw) ? raw : resolve(cwd, raw))
  for (const words of lex(command)) {
    const plain = words.filter((x) => !x.op)
    const all = words.map((x) => x.w)
    const head = plain[0]?.w.replace(/^[({]+/, '')
    if (head === 'cd' || head === 'pushd') cwd = plain[1] && plain[1].w !== '-' ? resolve(cwd, plain[1].w) : cwd

    for (const raw of all) {
      if (globMatchesSecret(raw, at, cwd))
        return ['deny', `${raw} can expand to a .env file (secrets). Name the files you need explicitly.`]
      if (matchesPath(SECRET, at(raw)))
        return [
          'deny',
          `${raw} holds secrets: never read, print, copy or write it from an AI session. Use .env.example.`,
        ]
    }
    for (const [k, x] of plain.entries()) {
      const name = basename(x.w)
      const rest = plain.slice(k + 1).map((y) => y.w)
      if (name === 'rm' && rest.some((f) => /^-[a-zA-Z]*[rR]|^--recursive$/.test(f)) && rest.some((a) => !a.startsWith('-') && wipes(a, at)))
        return ['deny', 'Refusing a recursive delete of the repo, a whole top-level folder of it, home or root.']
      if (name === 'find' && rest.some((f) => f === '-delete' || f === '-exec')) {
        const paths = rest.slice(0, Math.max(0, rest.findIndex((a) => /^[-(!]/.test(a))))
        const filtered = rest.some((f) => /^-(i?name|i?path|i?regex|type|newer|mtime|mmin|size)$/.test(f))
        if (paths.some((a) => wipes(a, at))) {
          if (!filtered) return ['deny', 'Refusing a find -delete of the repo, a whole top-level folder of it, home or root.']
          ask ??= ['ask', 'find deletes inside the repo, home or root. Owner must confirm.']
        }
      }
    }
    for (const raw of writtenPaths(words)) {
      const rel = at(raw)
      const rule = PROTECTED.find(([p]) => matchesPath(p, rel) || matchesPath(p, `${rel}/`)) // a directory target too
      if (rule) return ['deny', `Blocked write to ${rel}: ${rule[1]}`]
    }

    // Fail closed: do not guess where the command starts (wrappers take options and values). Look for the
    // sensitive programs anywhere in the segment and test every rule from every word position.
    if (plain.some((x) => /^GIT_(CONFIG|DIR=|WORK_TREE=|INDEX_FILE=)/.test(x.w)))
      return ['deny', 'GIT_CONFIG_*/GIT_DIR overrides can switch off the git hooks. Use plain git commands.']
    // every position counts: `sudo -u git git push` has two `git` words, `sh -c a bash -c b` two shells
    const nested = []
    const code = []
    plain.forEach((x, at) => {
      const name = basename(x.w)
      if (name === 'eval')
        nested.push(
          plain
            .slice(at + 1)
            .map((y) => y.w)
            .join(' '),
        )
      if (SHELLS.has(name))
        plain.forEach((y, i) => {
          if (i > at && /^-[a-z]*[ce][a-z]*$/.test(y.w) && plain[i + 1]) {
            nested.push(plain[i + 1].w)
            if (INTERPRETERS.has(name)) code.push(plain[i + 1].w)
          }
        })
    })
    // code given to python/node/perl/...: any protected path it names is refused, read or write (use the Read tool)
    if (fedCode.length) code.push(...fedCode.splice(0))
    for (const token of code.join(' ').match(/[^\s'"`()[\],;={}:]+/g) ?? []) {
      const rel = at(token)
      const rule = PROTECTED.find(([p]) => matchesPath(p, rel))
      if (rule) return ['deny', `Interpreter code names a protected path (${rel}): ${rule[1]}`]
    }
    // `env -S` runs a string as a command line in its own escape syntax: never needed, so never allowed.
    // Any prefix of --split-string anywhere; a short-option cluster with S after any env-like program (env, genv, /usr/bin/env).
    const longSplit = (w) => /^--s/.test(w) && '--split-string'.startsWith(w.split('=')[0])
    const envAt = plain.findIndex((x) => /env$/.test(basename(x.w)))
    if (plain.some((x) => longSplit(x.w)) || (envAt >= 0 && plain.slice(envAt + 1).some((y) => /^-[^-]*S/.test(y.w))))
      return ['deny', '`env -S` runs a string as a command line; run the command directly.']
    for (const inner of nested.filter(Boolean)) {
      const d = decide(inner, branch)
      if (d?.[0] === 'deny') return d
      ask ??= d
    }
    for (const [at, x] of plain.entries()) {
      if (basename(x.w) !== 'git') continue
      const d = gitDecision(words.slice(words.indexOf(plain[at])), branch)
      if (d?.[0] === 'deny') return d
      ask ??= d
    }
    const text = (from) =>
      plain
        .slice(from)
        .map((x) => (x.quoted ? '"…"' : x.w))
        .join(' ')
        .replace(/^\/\S*\//, '') // /usr/bin/npm -> npm
    const lines = plain.map((_, from) => text(from))
    const any = (re) => lines.some((l) => re.test(l))
    if (any(/^gh\s+pr\s+merge\b/) || any(/^gh\s+api\b.*\/merges?\b/))
      return ['deny', 'The author squash-merges after approval; an AI session never merges.']
    if (any(/^gh\s+repo\s+delete\b/)) return ['deny', 'Never delete a repository.']
    if (any(/^gh\s+(pr|issue)\s+close\b/))
      ask ??= ['ask', 'Issues close with the approved label, PRs by the author. Owner must confirm.']
    if (any(/^rm\s+(-\w*\s+)*-\w*r\w*\s+(.*\s)?(\/|~|\.|\.\.|\*|\.git)(\s|$)/))
      return ['deny', 'Refusing a recursive delete of the repo, home or root.']
    for (const [p, reason] of DENY) if (any(p)) return ['deny', reason]
    const rawLines = plain.map((_, from) => plain.slice(from).map((x) => x.w).join(' '))
    for (const [p, reason, raw] of ASK) if ((raw ? rawLines : lines).some((l) => p.test(l))) ask ??= ['ask', reason]
  }
  return ask
}

const GENERIC_CASES = [
  ['git status && git diff', null],
  ['git commit -m "feat(ui): add the -n flag note"', 'ask'],
  ['git commit --no-verify -m "x"', 'deny'],
  ['git commit -nm "x"', 'deny'],
  ['git push', 'deny', 'master'],
  ['git push origin master', 'deny', 'feat/12-x'],
  ['git push origin HEAD:master', 'deny', 'feat/12-x'],
  ['git push --force origin feat/12-x', 'deny', 'feat/12-x'],
  ['git push --force-with-lease', 'ask', 'feat/12-x'],
  ['git reset --hard origin/master', 'ask'],
  ['git checkout -- .', 'ask'],
  ['git restore --staged src/x.ts', null],
  ['git config core.hooksPath /dev/null', 'deny'],
  ['git config core.hooksPath .githooks', null],
  ['gh pr merge 12 --squash', 'deny'],
  ['gh pr view 12', null],
  ['cat .env', 'deny'],
  ['grep KEY ./.env.local', 'deny'],
  ['cat .env.example', null],
  ['echo x > .claude/settings.json', 'deny'],
  ["sed -i '' 's/a/b/' .githooks/pre-commit", 'deny'],
  ['cat .claude/settings.json', null],
  ['rm -rf .git', 'deny'],
  ['rm -rf node_modules/.vite', null],
  ['rm -rf .githooks', 'deny'],
  ['cat .e*', 'deny'],
  ['cat ./.en?', 'deny'],
  ['ls src/*.ts', null],
  ['bash -c "cat .env"', 'deny'],
  ['python3 -c "print(open(\'.env\').read())"', 'deny'],
  ['echo $NODE_ENV && node -e "console.log(process.env.HOME)"', null],
  ['bash -c "git push --force"', 'deny'],
  ['eval git push origin master', 'deny'],
  ['bash <<EOF\ngit push --force\nEOF', 'deny'],
  ['git "--no-verify" commit -m x', 'deny'],
  ['git commit "--no-verify" -m x', 'deny'],
  ['git -c core.editor=true push --force', 'deny'],
  ['git --git-dir .git push origin master', 'deny'],
  ['git -c core.hooksPath=/dev/null commit -m x', 'deny'],
  ['ln -s .claude/settings.json s && echo x > s', 'deny'],
  ['echo x > .CLAUDE/settings.json', 'deny'],
  ['echo x > .claude/settings.local.json', 'deny'],
  ['echo x > .mcp.json', 'deny'],
  ['nice git push --force', 'deny'],
  ['env FOO=1 git push origin master', 'deny'],
  ['bash -lc "git push --force"', 'deny'],
  ['GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.hooksPath GIT_CONFIG_VALUE_0=/x git commit -m y', 'deny'],
  ['echo x > .Claude/Settings.json', 'deny'],
  ['NODE_ENV=test node scripts/x.mjs', null],
  ['timeout 5 git push --force', 'deny'],
  ['sudo -u root git push --force', 'deny'],
  ['nice -n 5 /usr/bin/git push origin master', 'deny'],
  ['export GIT_DIR=/tmp/x; git commit -m y', 'deny'],
  ['timeout 60 bash -c "git push --force"', 'deny'],
  ['timeout 30 gh pr merge 3', 'deny'],
  ['git log --oneline -5 && git status', null],
  ["env -S 'git push --force'", 'deny'],
  ["env -iS'git push --force'", 'deny'],
  ['env --split-string=ls', 'deny'],
  ['env --sp=ls', 'deny'],
  ['genv -vS ls', 'deny'],
  ['/usr/bin/env -S ls', 'deny'],
  ['git commit -S -m "feat: x"', 'ask'],
  ['env NODE_ENV=test pnpm build', null],
  ['caffeinate tee .claude/settings.json < x', 'deny'],
  ['flock /tmp/l cp x .githooks/pre-commit', 'deny'],
  ['cp .claude/settings.json /tmp/backup.json', null],
  ['sudo -u git git push --force', 'deny'],
  ['sh -c true bash -c "git push origin master"', 'deny'],
  ['bash -e -O extglob -c "git push origin master"', 'deny'],
  ["cat > notes.md <<'EOF'\nnpm install x\nEOF\necho done", null],
]

if (process.argv.includes('--test')) {
  const failures = []
  for (const [cmd, want, branch = 'feat/12-x'] of [...GENERIC_CASES, ...CASES]) {
    const got = decide(cmd, branch)?.[0] ?? null
    if (got !== want) failures.push(`${JSON.stringify(cmd)}: expected ${want}, got ${got}`)
  }
  if (failures.length) {
    console.error(`bash-guard self-test failed:\n- ${failures.join('\n- ')}`)
    process.exit(1)
  }
  if (!process.argv.includes('--quiet')) console.log('bash-guard self-test passed')
} else {
  let result
  try {
    const command = JSON.parse(readFileSync(0, 'utf8')).tool_input?.command
    result = command ? decide(command) : null
  } catch (error) {
    result = ['deny', `bash-guard could not check this command (${error.message}); refusing it. Simplify the command.`]
  }
  if (result) {
    process.stdout.write(
      JSON.stringify({
        hookSpecificOutput: {
          hookEventName: 'PreToolUse',
          permissionDecision: result[0],
          permissionDecisionReason: result[1],
        },
      }),
    )
  }
}
