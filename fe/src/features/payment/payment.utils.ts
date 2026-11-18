import type { TranslationKey } from '@/lib/i18n'
import type { PaymentStatus } from './payment.types'

export const paymentStatusKeys: Record<PaymentStatus, TranslationKey> = {
  AWAITING_TRANSFER: 'payment.status.AWAITING_TRANSFER',
  PENDING_REVIEW: 'payment.status.PENDING_REVIEW',
  SUCCEEDED: 'payment.status.SUCCEEDED',
  FAILED: 'payment.status.FAILED',
  EXPIRED: 'payment.status.EXPIRED'
}
