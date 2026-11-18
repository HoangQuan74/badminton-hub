import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, Landmark } from 'lucide-react'
import { ScheduleError } from '@/features/schedule/components/ScheduleError'
import { formatVND } from '@/features/schedule/schedule.utils'
import { useI18n } from '@/lib/use-i18n'
import { paymentApi, paymentFileUrl } from '../payment.api'
import { PaymentStatus, type Payment } from '../payment.types'
import { AuthImage } from './AuthImage'
import { ImagePicker } from './ImagePicker'

interface BookingPaymentPanelProps {
  bookingId: string
  /** True while the booking hold is alive (PENDING_PAYMENT and not expired). */
  payable: boolean
  /** Booking status changes after evidence or a decision. */
  onBookingChanged: () => void
}

function CopyValue({ label, value }: { label: string; value: string }) {
  const { t } = useI18n()
  const [copied, setCopied] = useState(false)
  return (
    <div className="payee-row">
      <dt>{label}</dt>
      <dd>
        <strong>{value}</strong>
        <button className="icon-button" type="button" aria-label={t('payment.copy', { label })}
          onClick={() => void navigator.clipboard?.writeText(value).then(() => { setCopied(true); window.setTimeout(() => setCopied(false), 1500) })}>
          <Copy size={16} />
        </button>
        {copied && <span className="panel-muted" role="status">{t('payment.copied')}</span>}
      </dd>
    </div>
  )
}

/** Manual bank transfer: account details, QR, transfer note and evidence upload. */
export function BookingPaymentPanel({ bookingId, payable, onBookingChanged }: BookingPaymentPanelProps) {
  const { t, language } = useI18n()
  const queryClient = useQueryClient()
  const key = ['booking-payment', bookingId]
  const payment = useQuery({ queryKey: key, queryFn: () => paymentApi.getForBooking(bookingId) })
  const [file, setFile] = useState<File | null>(null)
  const update = (value: Payment) => queryClient.setQueryData(key, value)

  const start = useMutation({ mutationFn: () => paymentApi.start(bookingId), onSuccess: update })
  const submit = useMutation({
    mutationFn: () => paymentApi.submitEvidence(bookingId, file!),
    onSuccess: (value) => { update(value); setFile(null); onBookingChanged() },
    onError: () => void payment.refetch()
  })

  if (payment.isPending) return <p className="panel-muted" role="status">{t('portal.loading')}</p>
  if (payment.isError) return <ScheduleError error={payment.error} onRetry={() => void payment.refetch()} />
  const current = payment.data

  if (!current || (current.status === PaymentStatus.Expired && payable)) {
    if (!payable) return null
    return (
      <section className="payment-panel" aria-labelledby="payment-title">
        <h2 id="payment-title"><Landmark size={20} /> {t('payment.title')}</h2>
        <p className="panel-muted">{t('payment.intro')}</p>
        {start.isError && <ScheduleError error={start.error} />}
        <button className="primary-button" type="button" disabled={start.isPending} onClick={() => start.mutate()}>
          {start.isPending ? t('portal.loading') : t('payment.start')}
        </button>
      </section>
    )
  }

  return (
    <section className="payment-panel" aria-labelledby="payment-title">
      <h2 id="payment-title"><Landmark size={20} /> {t('payment.title')}</h2>
      {current.status === PaymentStatus.AwaitingTransfer && <>
        <p>{t('payment.instructions')}</p>
        <dl className="payee-list">
          <CopyValue label={t('payment.bank')} value={current.payee.bank_name} />
          <CopyValue label={t('payment.accountNumber')} value={current.payee.account_number} />
          <CopyValue label={t('payment.accountName')} value={current.payee.account_name} />
          <CopyValue label={t('payment.amount')} value={String(current.amount_vnd)} />
          <CopyValue label={t('payment.reference')} value={current.transfer_reference} />
        </dl>
        <p className="panel-muted">{t('payment.amountHint', { amount: formatVND(current.amount_vnd, language), reference: current.transfer_reference })}</p>
        {current.payee.has_qr && <AuthImage url={paymentFileUrl.bookingQR(bookingId)} alt={t('payment.qrAlt')} className="payment-qr" />}
        {payable ? <form onSubmit={(event) => { event.preventDefault(); if (file) submit.mutate() }}>
          <ImagePicker label={t('payment.evidence')} file={file} onChange={setFile} disabled={submit.isPending} />
          {submit.isError && <ScheduleError error={submit.error} />}
          <button className="primary-button" type="submit" disabled={!file || submit.isPending}>
            {submit.isPending ? t('payment.sending') : t('payment.sendEvidence')}
          </button>
        </form> : <div className="portal-notice warning" role="status">{t('payment.tooLate')}</div>}
      </>}

      {current.status === PaymentStatus.PendingReview && <>
        <div className="portal-notice" role="status">{t('payment.inReview', { reference: current.transfer_reference })}</div>
        <AuthImage url={paymentFileUrl.bookingEvidence(bookingId)} alt={t('payment.evidence')} />
      </>}
      {current.status === PaymentStatus.Succeeded && <div className="portal-notice success" role="status">{t('payment.approved')}</div>}
      {current.status === PaymentStatus.Failed && <div className="portal-notice warning" role="status">{t('payment.rejected', { note: current.review_note })}</div>}
      {current.status === PaymentStatus.Expired && <div className="portal-notice warning" role="status">{t('payment.expired')}</div>}
    </section>
  )
}
