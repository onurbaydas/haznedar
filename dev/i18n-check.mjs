// Checks the UI translations: every t('…') text in web/src has a Turkish entry in tr.ts (the
// reference list), every language has the same keys as tr.ts, and each translation keeps the
// {placeholders} of its key. Run: node dev/i18n-check.mjs
import { readFileSync, readdirSync, statSync } from 'node:fs'
import { join, dirname } from 'node:path'
import { fileURLToPath } from 'node:url'

process.chdir(join(dirname(fileURLToPath(import.meta.url)), '..'))

const dir = 'web/src/lib/locales'
const load = f => {
  const src = readFileSync(join(dir, f), 'utf8').replace(/export const \w+: Record<string, string> =/, 'return')
  return new Function(src)()
}
const walk = d => readdirSync(d).flatMap(n => {
  const p = join(d, n)
  return statSync(p).isDirectory() ? (n === 'locales' ? [] : walk(p)) : /\.(svelte|ts)$/.test(n) ? [p] : []
})
const ref = load('tr.ts')
const problems = []
for (const f of walk('web/src')) {
  // Comments are left out: they quote t('English text') as an example.
  const s = readFileSync(f, 'utf8').replace(/^\s*\/\/.*$/gm, '')
  for (const m of s.matchAll(/\bt\(\s*'((?:[^'\\]|\\.)*)'/g)) {
    const k = m[1].replace(/\\'/g, "'")
    if (!(k in ref)) problems.push(`${f}: "${k}" is not in tr.ts`)
  }
}
const ph = s => (s.match(/\{\w+\}/g) || []).sort().join(',')
for (const f of readdirSync(dir)) {
  const d = load(f)
  for (const k of Object.keys(ref)) if (!(k in d)) problems.push(`${f}: missing "${k}"`)
  for (const [k, v] of Object.entries(d)) {
    if (!(k in ref)) problems.push(`${f}: "${k}" is not in tr.ts`)
    if (ph(k) !== ph(v)) problems.push(`${f}: "${k}" -> "${v}" changes the placeholders`)
  }
}
if (problems.length) {
  console.error(problems.join('\n'))
  process.exit(1)
}
console.log(`translations complete: ${Object.keys(ref).length} texts in ${readdirSync(dir).length} languages`)
