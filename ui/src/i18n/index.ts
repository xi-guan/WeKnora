import { ref } from 'vue'
import { chat } from './messages/chat'
import { common } from './messages/common'
import { feedback } from './messages/feedback'
import { library } from './messages/library'
import { process } from './messages/process'

export type Locale = 'en' | 'sv' | 'zh'

// in the order the switch shows them; English is the default
export const LOCALES: { id: Locale; short: string; name: string; tag: string }[] = [
  { id: 'en', short: 'En', name: 'English', tag: 'en-GB' },
  { id: 'sv', short: 'Sv', name: 'Svenska', tag: 'sv-SE' },
  { id: 'zh', short: '中', name: '中文', tag: 'zh-CN' },
]

const KEY = 'ui_locale'
const isLocale = (v: unknown): v is Locale => LOCALES.some((l) => l.id === v)
const stored = typeof localStorage === 'undefined' ? null : localStorage.getItem(KEY)

export const locale = ref<Locale>(isLocale(stored) ? stored : 'en')

// tag is the BCP 47 tag for Intl and <html lang>
export const tag = () => LOCALES.find((l) => l.id === locale.value)!.tag

export function setLocale(l: Locale) {
  locale.value = l
  if (typeof localStorage !== 'undefined') localStorage.setItem(KEY, l)
  if (typeof document !== 'undefined') document.documentElement.lang = tag()
}

const areas = { common, chat, process, library, feedback }
type Areas = typeof areas
export type Key = { [A in keyof Areas]: `${A}.${keyof Areas[A]['en'] & string}` }[keyof Areas]
export type Vars = Record<string, string | number>

// t looks a message up in the current language; "{x}" takes vars.x, and "one|other" picks by vars.n
export function t(key: Key, vars?: Vars): string {
  const dot = key.indexOf('.')
  const area = areas[key.slice(0, dot) as keyof Areas] as unknown as Record<Locale, Record<string, string>>
  const name = key.slice(dot + 1)
  let s = area[locale.value][name] ?? area.en[name] ?? key
  if (typeof vars?.n === 'number' && s.includes('|')) {
    const [one, other] = s.split('|')
    s = (vars.n === 1 ? one : other ?? one)!
  }
  return vars ? s.replace(/\{(\w+)\}/g, (m, k: string) => (k in vars ? String(vars[k]) : m)) : s
}
