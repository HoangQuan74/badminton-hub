import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Clock3 } from 'lucide-react'
import { Link, useParams } from 'react-router'
import { BookingPaymentPanel } from '@/features/payment/components/BookingPaymentPanel'
import { ScheduleError } from '@/features/schedule/components/ScheduleError'
import { formatVND } from '@/features/schedule/schedule.utils'
import { useI18n } from '@/lib/use-i18n'
import { bookingApi } from '../booking.api'
import { BookingStatus } from '../booking.types'
import { formatCountdown, secondsUntil, statusKeys } from '../booking.utils'
import { UserShell } from '../components/UserShell'

export function BookingDetailPage() {
  const { t, language } = useI18n()
  const { bookingId = '' } = useParams()
  const booking = useQuery({
    queryKey: ['booking', bookingId],
    queryFn: () => bookingApi.get(bookingId),
    // While the venue checks the transfer, pick up its decision.
    refetchInterval: (query) => query.state.data?.status === BookingStatus.PaymentReview ? 20_000 : false
  })
  const [now, setNow] = useState(() => Date.now())
  const pending = booking.data?.status === BookingStatus.PendingPayment
  const remaining = secondsUntil(booking.data?.hold_expires_at ?? null, now)
  const expiredLocally = pending && remaining === 0

  useEffect(() => {
    if (!pending) return
    const timer = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(timer)
  }, [pending])
  // When the countdown ends, read the server state; Cron expires the hold.
  useEffect(() => {
    if (expiredLocally) void booking.refetch()
  }, [expiredLocally]) // eslint-disable-line react-hooks/exhaustive-deps

  return (
    <UserShell>
      <section className="content-section">
        <Link className="panel-link" to="/bookings">← {t('booking.history.title')}</Link>
        {booking.isPending && <p className="panel-muted" role="status">{t('portal.loading')}</p>}
        {booking.isError && <ScheduleError error={booking.error} onRetry={() => void booking.refetch()} />}
        {booking.data && <article className="portal-panel booking-card">
          <p className="eyebrow">{t(statusKeys[booking.data.status])}</p>
          <h1>{booking.data.date} · {booking.data.start} – {booking.data.end}</h1>
          <p className="panel-muted">{booking.data.timezone}</p>
          {pending && !expiredLocally && <div className="hold-timer" role="timer" aria-live="off">
            <Clock3 size={18} /> {t('booking.detail.holdFor', { time: formatCountdown(remaining) })}
          </div>}
          {(expiredLocally || booking.data.status === BookingStatus.Expired) && <div className="portal-notice warning" role="status">{t('booking.detail.expired')} <Link to={`/venues/${booking.data.venue_id}?date=${booking.data.date}`}>{t('booking.detail.pickAgain')}</Link></div>}
          <ul className="price-lines">
            {booking.data.price_lines.map((line) => <li key={line.start}><span>{line.start} – {line.end} · {formatVND(line.price_per_hour_vnd, language)}/h</span><span>{formatVND(line.amount_vnd, language)}</span></li>)}
          </ul>
          <p className="booking-total">{t('booking.venue.total')}: <strong>{formatVND(booking.data.total_vnd, language)}</strong></p>
          {booking.data.status === BookingStatus.PaymentReview && <div className="portal-notice" role="status">{t('booking.detail.inReview')}</div>}
          <BookingPaymentPanel bookingId={booking.data.id} payable={pending && !expiredLocally} onBookingChanged={() => void booking.refetch()} />
          <p className="panel-muted">{t('schedule.cancellationPolicy')}</p>
        </article>}
      </section>
    </UserShell>
  )
}
