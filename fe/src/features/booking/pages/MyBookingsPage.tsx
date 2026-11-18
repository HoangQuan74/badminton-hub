import { useInfiniteQuery } from '@tanstack/react-query'
import { Link } from 'react-router'
import { ScheduleError } from '@/features/schedule/components/ScheduleError'
import { formatVND } from '@/features/schedule/schedule.utils'
import { useI18n } from '@/lib/use-i18n'
import { bookingApi } from '../booking.api'
import { statusKeys } from '../booking.utils'
import { UserShell } from '../components/UserShell'

export function MyBookingsPage() {
  const { t, language } = useI18n()
  const bookings = useInfiniteQuery({
    queryKey: ['my-bookings'],
    queryFn: ({ pageParam }) => bookingApi.list(pageParam),
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (page) => page.nextCursor
  })
  const items = bookings.data?.pages.flatMap((page) => page.items) ?? []

  return (
    <UserShell>
      <section className="content-section">
        <p className="eyebrow">{t('user.nav.bookings')}</p>
        <h1>{t('booking.history.title')}</h1>
        {bookings.isPending && <p className="panel-muted" role="status">{t('portal.loading')}</p>}
        {bookings.isError && <ScheduleError error={bookings.error} onRetry={() => void bookings.refetch()} />}
        {bookings.isSuccess && items.length === 0 && <div className="portal-empty"><p>{t('user.noBookings')}</p><Link className="primary-button" to="/">{t('user.exploreVenues')}</Link></div>}
        <ul className="resource-list">
          {items.map((booking) => <li key={booking.id}>
            <div>
              <strong>{booking.date} · {booking.start} – {booking.end}</strong>
              <p>{t(statusKeys[booking.status])} · {formatVND(booking.total_vnd, language)}</p>
            </div>
            <Link className="secondary-button" to={`/bookings/${booking.id}`}>{t('booking.history.view')}</Link>
          </li>)}
        </ul>
        {bookings.hasNextPage && <button className="secondary-button" type="button" disabled={bookings.isFetchingNextPage} onClick={() => void bookings.fetchNextPage()}>{bookings.isFetchingNextPage ? t('portal.loading') : t('booking.history.more')}</button>}
      </section>
    </UserShell>
  )
}
