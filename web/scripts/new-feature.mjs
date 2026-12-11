// Scaffolds src/features/<name> with the mandatory structure. Run: make new-feature NAME=<kebab-name>
// Rules: guides/frontend/feature-modules.md
import { existsSync, mkdirSync, writeFileSync } from 'node:fs'
import { dirname, join, resolve } from 'node:path'
import { fileURLToPath } from 'node:url'

const name = process.argv[2]
if (!name || !/^[a-z][a-z0-9]*(-[a-z0-9]+)*$/.test(name)) {
  console.error('Usage: make new-feature NAME=<kebab-case-name>')
  process.exit(1)
}
const pascal = name.replace(/(^|-)(\w)/g, (_, __, c) => c.toUpperCase())
const camel = pascal[0].toLowerCase() + pascal.slice(1)
const webRoot = process.env.WEB_ROOT ? resolve(process.env.WEB_ROOT) : resolve(dirname(fileURLToPath(import.meta.url)), '..')
const dir = join(webRoot, 'src', 'features', name)
if (existsSync(dir)) {
  console.error(`features/${name} already exists`)
  process.exit(1)
}

const files = {
  'types/index.ts': `export interface ${pascal} {\n  id: string;\n}\n`,
  'api/keys.ts': `export const ${camel}Keys = {\n  all: ["${name}"] as const,\n  lists: () => [...${camel}Keys.all, "list"] as const,\n  detail: (id: string) => [...${camel}Keys.all, "detail", id] as const,\n};\n`,
  'api/service.ts': `import type { ${pascal} } from "../types";\n\n// The ONLY file of this feature that calls the API client (guides/frontend/data-layer.md).\n// Placeholder until the typed client and the generated schema land: take the types from\n// "@/shared/api/schema.gen.ts" and call "@/shared/api/client" here.\nexport const ${camel}Service = {\n  list: (): Promise<${pascal}[]> => Promise.resolve([]),\n};\n`,
  'api/mappers.ts': `import type { ${pascal} } from "../types";\n\n// Schema type -> UI type. Identity until the shapes differ.\nexport const to${pascal} = (wire: ${pascal}): ${pascal} => wire;\n`,
  'api/queries.ts': `import { queryOptions, useQuery } from "@tanstack/react-query";\nimport { ${camel}Keys } from "./keys";\nimport { to${pascal} } from "./mappers";\nimport { ${camel}Service } from "./service";\n\nexport const ${camel}ListOptions = () =>\n  queryOptions({\n    queryKey: ${camel}Keys.lists(),\n    queryFn: () => ${camel}Service.list(),\n    select: (rows) => rows.map(to${pascal}),\n  });\n\nexport const use${pascal}List = () => useQuery(${camel}ListOptions());\n`,
  'api/mutations.ts': `// useMutation hooks go here (use<Verb><Noun>); invalidate through ${camel}Keys from ./keys.\nexport {};\n`,
  'components/index.ts': `export {};\n`,
  'index.ts': `// Public API of the ${name} feature. api/service.ts and api/mappers.ts stay internal.\nexport * from "./components";\nexport { ${camel}Keys } from "./api/keys";\nexport { ${camel}ListOptions, use${pascal}List } from "./api/queries";\nexport type { ${pascal} } from "./types";\n`,
  'stores/.gitkeep': '',
}
for (const [path, content] of Object.entries(files)) {
  const full = join(dir, path)
  mkdirSync(dirname(full), { recursive: true })
  writeFileSync(full, content)
}
console.log(`Created src/features/${name}. Next: add a thin route in src/routes/ that imports @/features/${name} only.`)
