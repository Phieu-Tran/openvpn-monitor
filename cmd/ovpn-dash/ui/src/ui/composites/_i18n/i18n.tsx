import { createContext, useContext, useMemo, type ReactNode } from 'react'
import { I18nProvider, useLocale } from '@heroui/react'
import { en, vi, type KitMessageKey, type KitMessages } from './messages'

export { en, vi, type KitMessageKey, type KitMessages }

/** Dictionaries shipped with the kit, by language (the part of the locale before "-"). */
export const KIT_MESSAGES: Record<string, KitMessages> = { en, vi }

interface KitI18n {
  messages?: Partial<KitMessages>
}
const Ctx = createContext<KitI18n | null>(null)

export interface KitI18nProviderProps {
  /**
   * BCP 47 locale, e.g. "vi-VN": the language of the kit's words, and (through HeroUI's I18nProvider) how dates,
   * numbers and calendars are written. Leave it out to keep the browser's locale.
   */
  locale?: string
  /** Your own words, or a language the kit does not ship: keys left out fall back to the locale's dictionary, then English. */
  messages?: Partial<KitMessages>
  children: ReactNode
}

/**
 * Sets the language of every kit component inside it. Without it the kit speaks English and formats dates and numbers
 * in the browser's locale, the way HeroUI and React Aria do.
 */
export function KitI18nProvider({ locale, messages, children }: KitI18nProviderProps) {
  const value = useMemo(() => ({ messages }), [messages])
  const inner = <Ctx.Provider value={value}>{children}</Ctx.Provider>
  return locale ? <I18nProvider locale={locale}>{inner}</I18nProvider> : inner
}

/**
 * First day of the week for a locale: Sunday where the locale says so (US and a few others, from Intl.Locale week
 * info), Monday everywhere else and when the browser cannot tell.
 */
export function weekStartOf(locale: string): 'mon' | 'sun' {
  try {
    const info = new Intl.Locale(locale) as Intl.Locale & { getWeekInfo?: () => { firstDay: number }; weekInfo?: { firstDay: number } }
    return (info.getWeekInfo?.().firstDay ?? info.weekInfo?.firstDay ?? 1) === 7 ? 'sun' : 'mon'
  } catch {
    return 'mon'
  }
}

/** Replaces {name} with vars.name. */
const fill = (s: string, vars?: Record<string, string | number>) => (vars ? s.replace(/\{(\w+)\}/g, (m, k: string) => (k in vars ? String(vars[k]) : m)) : s)

// Building an Intl formatter is slow (a calendar heatmap formats hundreds of dates a render), so each one is kept.
const formats = new Map<string, Intl.DateTimeFormat | Intl.NumberFormat>()
const numberFormat = (locale: string, opts?: Intl.NumberFormatOptions) => {
  const key = `n|${locale}|${JSON.stringify(opts ?? {})}`
  let f = formats.get(key) as Intl.NumberFormat | undefined
  if (!f) formats.set(key, (f = new Intl.NumberFormat(locale, opts)))
  return f
}
/** Like `toLocaleDateString` / `toLocaleTimeString`: with no date (or time) field asked for, the numeric ones are added. */
const dateFormat = (locale: string, opts: Intl.DateTimeFormatOptions, kind: 'date' | 'time') => {
  const key = `${kind}|${locale}|${JSON.stringify(opts)}`
  let f = formats.get(key) as Intl.DateTimeFormat | undefined
  if (!f) {
    const o: Intl.DateTimeFormatOptions = { ...opts }
    const has = (keys: (keyof Intl.DateTimeFormatOptions)[]) => keys.some((k) => o[k] !== undefined)
    if (!has(['dateStyle', 'timeStyle'])) {
      if (kind === 'date' && !has(['weekday', 'year', 'month', 'day'])) Object.assign(o, { year: 'numeric', month: 'numeric', day: 'numeric' })
      if (kind === 'time' && !has(['dayPeriod', 'hour', 'minute', 'second', 'fractionalSecondDigits'])) Object.assign(o, { hour: 'numeric', minute: 'numeric', second: 'numeric' })
    }
    formats.set(key, (f = new Intl.DateTimeFormat(locale, o)))
  }
  return f
}

/**
 * The kit's words and formatters for the current locale (React Aria's `useLocale`). `t(key, vars)` looks a word up;
 * `number`, `time` and `date` format in that locale (times on a 24-hour clock, as ops tools do).
 */
export function useKitI18n() {
  const { locale, direction } = useLocale()
  const ctx = useContext(Ctx)
  return useMemo(() => {
    // Outside a provider the words stay English, so an English app in a Vietnamese browser is not half translated.
    const base = ctx ? (KIT_MESSAGES[locale.split('-')[0]] ?? en) : en
    const t = (key: KitMessageKey, vars?: Record<string, string | number>) => fill(ctx?.messages?.[key] ?? base[key] ?? en[key], vars)
    const number = (v: number, opts?: Intl.NumberFormatOptions) => numberFormat(locale, opts).format(v)
    const time = (d: Date, opts: Intl.DateTimeFormatOptions = { hour: '2-digit', minute: '2-digit' }) => dateFormat(locale, { hourCycle: 'h23', ...opts }, 'time').format(d)
    const date = (d: Date, opts: Intl.DateTimeFormatOptions = { day: 'numeric', month: 'short', year: 'numeric' }) => dateFormat(locale, opts, 'date').format(d)
    // "5 min ago", "3 hr ago", "2 days ago" (in the locale's words), from a date and "now".
    const rtf = new Intl.RelativeTimeFormat(locale, { numeric: 'always', style: 'short' })
    const ago = (d: Date | number, now = Date.now()) => {
      const m = Math.round((now - (typeof d === 'number' ? d : d.getTime())) / 60000)
      return m < 60 ? rtf.format(-m, 'minute') : m < 1440 ? rtf.format(-Math.round(m / 60), 'hour') : rtf.format(-Math.round(m / 1440), 'day')
    }
    const weekStart = weekStartOf(locale)
    return { locale, direction, t, number, time, date, ago, weekStart }
  }, [locale, direction, ctx])
}
