import type { TranslationKey } from '@/lib/i18n'
import { useI18n } from '@/lib/use-i18n'
import { apiErrorCode } from '../schedule.utils'

const messages: Record<string, TranslationKey> = {
  VENUE_NOT_SYNCED: 'schedule.error.notSynced',
  VERSION_CONFLICT: 'schedule.error.versionConflict',
  INVALID_OPERATING_HOURS: 'schedule.error.invalidHours',
  EXCEPTION_DATE_EXISTS: 'schedule.error.exceptionExists',
  PRICING_RULE_CONFLICT: 'schedule.error.ruleConflict',
  PRICE_NOT_CONFIGURED: 'schedule.error.priceNotConfigured',
  OUTSIDE_OPERATING_HOURS: 'schedule.error.outsideHours',
  INVALID_SLOT_ALIGNMENT: 'schedule.error.slotAlignment',
  COURT_TIME_UNAVAILABLE: 'schedule.error.courtTimeUnavailable',
  BOOKING_SLOT_UNAVAILABLE: 'schedule.error.slotTaken',
  IDEMPOTENCY_KEY_REUSED: 'schedule.error.generic',
  BLOCK_ALREADY_RELEASED: 'schedule.error.alreadyReleased',
  FORBIDDEN: 'schedule.error.forbidden',
  INVALID_REQUEST: 'schedule.error.invalid',
  DEPENDENCY_UNAVAILABLE: 'schedule.error.unavailable',
  DEPENDENCY_TIMEOUT: 'schedule.error.unavailable',
  PAYMENT_ACCOUNT_NOT_CONFIGURED: 'payment.error.accountMissing',
  BOOKING_NOT_PAYABLE: 'payment.error.notPayable',
  EVIDENCE_ALREADY_SUBMITTED: 'payment.error.alreadySubmitted',
  PAYMENT_NOT_REVIEWABLE: 'payment.error.notReviewable',
  IMAGE_INVALID: 'payment.image.invalid',
  COMMISSION_RULE_NOT_FOUND: 'commission.error.notFound'
}

interface ScheduleErrorProps {
  error: unknown
  /** Shown for retryable errors such as a venue that is still synchronizing. */
  onRetry?: () => void
  /** Shown when the data changed on the server since it was loaded. */
  onReload?: () => void
}

export function ScheduleError({ error, onRetry, onReload }: ScheduleErrorProps) {
  const { t } = useI18n()
  const code = apiErrorCode(error)
  const key = (code && messages[code]) || 'schedule.error.generic'
  const retryable = code === 'VENUE_NOT_SYNCED' || code === 'DEPENDENCY_UNAVAILABLE' || code === 'DEPENDENCY_TIMEOUT' || !code
  return (
    <div className="schedule-alert" role="alert">
      <p>{t(key)}</p>
      {code === 'VERSION_CONFLICT' && onReload && <button className="secondary-button" type="button" onClick={onReload}>{t('schedule.reload')}</button>}
      {retryable && onRetry && <button className="secondary-button" type="button" onClick={onRetry}>{t('user.retry')}</button>}
    </div>
  )
}
