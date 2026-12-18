// UI language. Write every string as t('English text'), with {name} placeholders for values;
// translations live in locales/<lang>.ts keyed by the English text.
import { tr } from './locales/tr'
import { ptBR } from './locales/pt-BR'

const dictionaries: Record<string, Record<string, string>> = { tr, 'pt-BR': ptBR }
export const languages = [
  { id: 'en', name: 'English' },
  { id: 'tr', name: 'Türkçe' },
  { id: 'pt-BR', name: 'Português do Brasil' },
]

function initial(): string {
  const saved = localStorage.getItem('hz-lang')
  if (saved) return saved
  return navigator.language.toLowerCase().startsWith('tr') ? 'tr' : 'en'
}

export const lang = $state({ id: initial() })
document.documentElement.lang = lang.id

export function setLang(id: string) {
  lang.id = id
  localStorage.setItem('hz-lang', id)
  document.documentElement.lang = id
}

// Keys with placeholders also translate text the server built, such as "Create pool tank".
const patterns: Record<string, { re: RegExp; names: string[]; out: string }[]> = {}
function byPattern(id: string, text: string): string | undefined {
  if (!patterns[id]) {
    patterns[id] = Object.entries(dictionaries[id] || {}).filter(([k]) => k.includes('{')).map(([k, out]) => {
      const names: string[] = []
      const src = k.trim().split(/(\{\w+\})/).map(part => {
        const m = part.match(/^\{(\w+)\}$/)
        if (m) { names.push(m[1]); return '(.+?)' }
        return part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
      }).join('')
      return { re: new RegExp('^' + src + '$'), names, out }
    })
  }
  for (const p of patterns[id]) {
    const m = text.match(p.re)
    if (m) return p.names.reduce((s, n, i) => s.replaceAll('{' + n + '}', m[i + 1]), p.out)
  }
  return undefined
}

export function t(text: string, vars?: Record<string, string | number>): string {
  const d = dictionaries[lang.id]
  let s = (d && d[text]) || (d && !vars && byPattern(lang.id, text)) || text
  if (vars) for (const [k, v] of Object.entries(vars)) s = s.replaceAll('{' + k + '}', String(v))
  return s
}
