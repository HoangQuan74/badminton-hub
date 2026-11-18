import type { TranslationKey } from '@/lib/i18n'
import type { Language } from '@/lib/i18n'
import { formatVND } from '@/features/schedule/schedule.utils'
import { CommissionScope, type CommissionTerms } from './commission.types'

export const commissionScopeKeys: Record<CommissionScope, TranslationKey> = {
  [CommissionScope.Platform]: 'commission.scope.platform',
  [CommissionScope.Organization]: 'commission.scope.organization',
  [CommissionScope.Venue]: 'commission.scope.venue'
}

/** 500 bps -> "5%", 250 -> "2.5%". */
export function formatRate(bps: number, language: Language) {
  return new Intl.NumberFormat(language === 'vi' ? 'vi-VN' : 'en-US', { style: 'percent', maximumFractionDigits: 2 }).format(bps / 10000)
}

/** Percent typed by a person ("2,5" or "2.5") to basis points; NaN when invalid. */
export function percentToBps(value: string) {
  const normalized = value.trim().replace(',', '.')
  if (!/^\d{1,3}(\.\d{1,2})?$/.test(normalized)) return Number.NaN
  const bps = Math.round(Number(normalized) * 100)
  return bps <= 10000 ? bps : Number.NaN
}

export function bpsToPercent(bps: number) {
  return String(bps / 100)
}

/**
 * Display-only copy of the server formula, for examples on screen. Bookings
 * always use the amount Booking computed and snapshotted.
 */
export function estimateFee(terms: CommissionTerms, amount: number) {
  if (amount <= 0) return 0
  let fee = Math.floor((amount * terms.rate_bps + 5000) / 10000) + terms.fixed_fee_vnd
  if (terms.max_fee_vnd !== null && fee > terms.max_fee_vnd) fee = terms.max_fee_vnd
  if (fee < terms.min_fee_vnd) fee = terms.min_fee_vnd
  return Math.min(fee, amount)
}

/** "5% + 2.000 ₫, min 1.000 ₫, max 20.000 ₫" */
export function describeTerms(terms: CommissionTerms, language: Language, t: (key: TranslationKey, values?: Record<string, string | number>) => string) {
  const parts = [formatRate(terms.rate_bps, language)]
  if (terms.fixed_fee_vnd > 0) parts.push(`+ ${formatVND(terms.fixed_fee_vnd, language)}`)
  let text = parts.join(' ')
  if (terms.min_fee_vnd > 0) text += `, ${t('commission.min', { amount: formatVND(terms.min_fee_vnd, language) })}`
  if (terms.max_fee_vnd !== null) text += `, ${t('commission.max', { amount: formatVND(terms.max_fee_vnd, language) })}`
  return text
}
