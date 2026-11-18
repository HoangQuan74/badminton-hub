import axios from 'axios'
import type { Language, TranslationKey } from '@/lib/i18n'
import type { TimeConflict } from './schedule.types'

/** Monday first, matching how Vietnamese venues usually list opening hours. */
export const WEEK_ORDER = [1, 2, 3, 4, 5, 6, 0] as const

export const dayKeys: Record<number, TranslationKey> = {
  0: 'schedule.day.0', 1: 'schedule.day.1', 2: 'schedule.day.2', 3: 'schedule.day.3', 4: 'schedule.day.4', 5: 'schedule.day.5', 6: 'schedule.day.6'
}

/** Every 15-minute step of a day, including the closing-only "24:00". */
export const TIME_OPTIONS: string[] = Array.from({ length: 97 }, (_, index) => {
  const minutes = index * 15
  return `${String(Math.floor(minutes / 60)).padStart(2, '0')}:${String(minutes % 60).padStart(2, '0')}`
})

export function toMinutes(value: string) {
  const [hours, minutes] = value.split(':').map(Number)
  return hours * 60 + minutes
}

export function isRange(start: string, end: string) {
  return toMinutes(start) < toMinutes(end)
}

export function formatVND(value: number, language: Language) {
  return new Intl.NumberFormat(language === 'vi' ? 'vi-VN' : 'en-US', { style: 'currency', currency: 'VND', maximumFractionDigits: 0 }).format(value)
}

/** Renders an instant as wall-clock time in the venue timezone, not the browser's. */
export function formatVenueTime(iso: string, timeZone: string, language: Language) {
  return new Intl.DateTimeFormat(language === 'vi' ? 'vi-VN' : 'en-GB', { timeZone, hour: '2-digit', minute: '2-digit', hourCycle: 'h23' }).format(new Date(iso))
}

/** Today's date (YYYY-MM-DD) in the venue timezone. */
export function venueToday(timeZone: string) {
  const parts = new Intl.DateTimeFormat('en-CA', { timeZone, year: 'numeric', month: '2-digit', day: '2-digit' }).formatToParts(new Date())
  const value = (type: string) => parts.find((part) => part.type === type)?.value ?? ''
  return `${value('year')}-${value('month')}-${value('day')}`
}

interface ApiErrorBody {
  error?: { code?: string; details?: { conflicts?: TimeConflict[] } }
}

export function apiErrorCode(error: unknown) {
  if (!axios.isAxiosError(error)) return undefined
  return (error.response?.data as ApiErrorBody | undefined)?.error?.code
}

export function apiConflicts(error: unknown): TimeConflict[] {
  if (!axios.isAxiosError(error)) return []
  return (error.response?.data as ApiErrorBody | undefined)?.error?.details?.conflicts ?? []
}

export function newIdempotencyKey() {
  return crypto.randomUUID()
}
