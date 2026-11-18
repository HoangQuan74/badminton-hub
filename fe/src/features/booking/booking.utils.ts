import type { TranslationKey } from '@/lib/i18n'
import { BookingStatus } from './booking.types'

export const statusKeys: Record<BookingStatus, TranslationKey> = {
  PENDING_PAYMENT: 'booking.status.PENDING_PAYMENT',
  PAYMENT_REVIEW: 'booking.status.PAYMENT_REVIEW',
  CONFIRMED: 'booking.status.CONFIRMED',
  PAYMENT_FAILED: 'booking.status.PAYMENT_FAILED',
  EXPIRED: 'booking.status.EXPIRED',
  CHECKED_IN: 'booking.status.CHECKED_IN',
  COMPLETED: 'booking.status.COMPLETED',
  CANCELLED: 'booking.status.CANCELLED'
}

/** Search presets for the home form; minutes are venue-local. */
export const timePresets = {
  any: { start: '', end: '' },
  morning: { start: '05:00', end: '12:00' },
  afternoon: { start: '12:00', end: '17:00' },
  evening: { start: '17:00', end: '22:00' }
} as const
export type TimePreset = keyof typeof timePresets

/** Remaining whole seconds until an ISO instant (never negative). */
export function secondsUntil(iso: string | null, now: number) {
  if (!iso) return 0
  return Math.max(0, Math.floor((new Date(iso).getTime() - now) / 1000))
}

export function formatCountdown(seconds: number) {
  return `${Math.floor(seconds / 60)}:${String(seconds % 60).padStart(2, '0')}`
}
