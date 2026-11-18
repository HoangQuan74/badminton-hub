import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { Court } from '@/features/catalog/catalog.api'
import { ScheduleError } from '@/features/schedule/components/ScheduleError'
import { formatVND } from '@/features/schedule/schedule.utils'
import { useI18n } from '@/lib/use-i18n'
import { paymentApi, paymentFileUrl } from '../payment.api'
import { PaymentStatus, type Payment } from '../payment.types'
import { paymentStatusKeys } from '../payment.utils'
import { AuthImage } from './AuthImage'

const filters: (PaymentStatus | '')[] = [PaymentStatus.PendingReview, PaymentStatus.Succeeded, PaymentStatus.Failed, '']

interface PaymentReviewBoardProps {
  venueId: string
  courts: Court[]
}

/** Owners and staff match evidence with the bank statement, then approve or reject. */
export function PaymentReviewBoard({ venueId, courts }: PaymentReviewBoardProps) {
  const { t } = useI18n()
  const [status, setStatus] = useState<PaymentStatus | ''>(PaymentStatus.PendingReview)
  const payments = useQuery({
    queryKey: ['venue-payments', venueId, status],
    queryFn: () => paymentApi.listForVenue(venueId, status),
    // New transfers arrive while the page is open.
    refetchInterval: status === PaymentStatus.PendingReview ? 30_000 : false
  })
  const courtName = (id: string) => courts.find((court) => court.id === id)?.name ?? t('payment.review.unknownCourt')

  return (
    <div>
      <label className="field-label" htmlFor="payment-filter">{t('payment.review.filter')}</label>
      <select id="payment-filter" value={status} onChange={(event) => setStatus(event.target.value as PaymentStatus | '')}>
        {filters.map((value) => <option key={value || 'all'} value={value}>{value ? t(paymentStatusKeys[value]) : t('payment.review.all')}</option>)}
      </select>
      {payments.isPending && <p className="panel-muted" role="status">{t('portal.loading')}</p>}
      {payments.isError && <ScheduleError error={payments.error} onRetry={() => void payments.refetch()} />}
      {payments.data?.length === 0 && <p className="panel-muted">{t(status === PaymentStatus.PendingReview ? 'payment.review.emptyQueue' : 'payment.review.empty')}</p>}
      <ul className="payment-review-list">
        {payments.data?.map((payment) => <PaymentReviewItem key={payment.id} venueId={venueId} payment={payment} courtName={courtName(payment.court_id)} />)}
      </ul>
    </div>
  )
}

function PaymentReviewItem({ venueId, payment, courtName }: { venueId: string; payment: Payment; courtName: string }) {
  const { t, language } = useI18n()
  const queryClient = useQueryClient()
  const [showEvidence, setShowEvidence] = useState(false)
  const [note, setNote] = useState('')
  const [rejecting, setRejecting] = useState(false)
  const review = useMutation({
    mutationFn: (approve: boolean) => paymentApi.review(payment.id, approve, note.trim()),
    onSettled: () => queryClient.invalidateQueries({ queryKey: ['venue-payments', venueId] })
  })
  const reviewable = payment.status === PaymentStatus.PendingReview

  return (
    <li className="payment-review-item">
      <div className="payment-review-head">
        <strong>{payment.transfer_reference}</strong>
        <span className="venue-badge">{t(paymentStatusKeys[payment.status])}</span>
      </div>
      <p>{formatVND(payment.amount_vnd, language)} · {courtName} · {payment.date} {payment.start} – {payment.end}</p>
      <p className="panel-muted">{t('payment.review.payee', { bank: payment.payee.bank_name, number: payment.payee.account_number })}</p>
      {payment.submitted_at && <p className="panel-muted">{t('payment.review.submitted', { time: new Date(payment.submitted_at).toLocaleString(language === 'vi' ? 'vi-VN' : 'en-GB') })}</p>}
      {payment.review_note && <p className="panel-muted">{t('payment.review.note', { note: payment.review_note })}</p>}
      {!payment.booking_synced && <div className="portal-notice warning" role="status">{t('payment.review.syncing')}</div>}
      {payment.has_evidence && (showEvidence
        ? <AuthImage url={paymentFileUrl.tenantEvidence(payment.id)} alt={t('payment.evidence')} />
        : <button className="text-button" type="button" onClick={() => setShowEvidence(true)}>{t('payment.review.showEvidence')}</button>)}
      {review.isError && <ScheduleError error={review.error} />}
      {reviewable && <div className="court-actions">
        <button className="primary-button" type="button" disabled={review.isPending} onClick={() => review.mutate(true)}>{t('payment.review.approve')}</button>
        {!rejecting && <button className="secondary-button" type="button" disabled={review.isPending} onClick={() => setRejecting(true)}>{t('payment.review.reject')}</button>}
      </div>}
      {reviewable && rejecting && <form onSubmit={(event) => { event.preventDefault(); if (note.trim()) review.mutate(false) }}>
        <label className="field-label" htmlFor={`reject-${payment.id}`}>{t('payment.review.rejectReason')}</label>
        <input id={`reject-${payment.id}`} value={note} maxLength={500} required disabled={review.isPending} onChange={(event) => setNote(event.target.value)} />
        <div className="court-actions">
          <button className="secondary-button" type="submit" disabled={!note.trim() || review.isPending}>{t('payment.review.confirmReject')}</button>
          <button className="text-button" type="button" disabled={review.isPending} onClick={() => setRejecting(false)}>{t('payment.review.cancel')}</button>
        </div>
      </form>}
    </li>
  )
}
