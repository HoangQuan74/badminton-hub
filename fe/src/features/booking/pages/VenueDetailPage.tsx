import { useMemo, useState } from 'react'
import { useMutation, useQuery } from '@tanstack/react-query'
import { MapPin } from 'lucide-react'
import { useNavigate, useParams, useSearchParams } from 'react-router'
import { catalogApi } from '@/features/catalog/catalog.api'
import { PublicVenueHours } from '@/features/schedule/components/PublicVenueHours'
import { ScheduleError } from '@/features/schedule/components/ScheduleError'
import { formatVND, newIdempotencyKey, venueToday } from '@/features/schedule/schedule.utils'
import { useI18n } from '@/lib/use-i18n'
import { bookingApi } from '../booking.api'
import type { AvailableSlot } from '../booking.types'
import { UserShell } from '../components/UserShell'

export function VenueDetailPage() {
  const { t, language } = useI18n()
  const { venueId = '' } = useParams()
  const [params, setParams] = useSearchParams()
  const navigate = useNavigate()
  const venue = useQuery({ queryKey: ['public-venue', venueId], queryFn: () => catalogApi.getPublicVenue(venueId) })
  const timezone = venue.data?.timezone ?? 'Asia/Ho_Chi_Minh'
  const date = params.get('date') ?? venueToday(timezone)
  const duration = Number(params.get('duration') ?? 60)
  const availability = useQuery({ queryKey: ['availability', venueId, date, duration], queryFn: () => bookingApi.availability(venueId, date, duration), enabled: venue.isSuccess })
  const [selected, setSelected] = useState<AvailableSlot | null>(null)
  // One key per selected slot so a retry after a network error cannot double-book.
  const [idempotencyKey, setIdempotencyKey] = useState(newIdempotencyKey)

  const byCourt = useMemo(() => {
    const groups = new Map<string, AvailableSlot[]>()
    for (const slot of availability.data?.slots ?? []) groups.set(slot.court_name, [...(groups.get(slot.court_name) ?? []), slot])
    return [...groups.entries()]
  }, [availability.data])

  const hold = useMutation({
    mutationFn: (slot: AvailableSlot) => bookingApi.createHold({ court_id: slot.court_id, date, start: slot.start, end: slot.end }, idempotencyKey),
    onSuccess: (booking) => navigate(`/bookings/${booking.id}`),
    onError: () => void availability.refetch()
  })
  const choose = (slot: AvailableSlot) => { setSelected(slot); setIdempotencyKey(newIdempotencyKey()); hold.reset() }
  const update = (key: string, value: string) => setParams((current) => { current.set(key, value); return current }, { replace: true })

  return (
    <UserShell>
      {venue.isPending && <p className="panel-muted" role="status">{t('portal.loading')}</p>}
      {venue.isError && <div className="portal-empty"><h3>{t('booking.venue.notFound')}</h3></div>}
      {venue.data && <>
        <section className="content-section">
          <p className="eyebrow">{t('booking.venue.eyebrow')}</p>
          <h1>{venue.data.name}</h1>
          <p><MapPin size={15} /> {venue.data.address}</p>
          <PublicVenueHours venueId={venueId} />
        </section>

        <section className="content-section portal-panel">
          <div className="availability-filters">
            <label><span>{t('schedule.date')}</span><input type="date" min={venueToday(timezone)} value={date} onChange={(event) => { update('date', event.target.value); setSelected(null) }} /></label>
            <label><span>{t('booking.venue.duration')}</span><select value={duration} onChange={(event) => { update('duration', event.target.value); setSelected(null) }}>
              {[60, 90, 120].map((minutes) => <option key={minutes} value={minutes}>{t('booking.venue.minutes', { count: minutes })}</option>)}
            </select></label>
          </div>
          {availability.isPending && <p className="panel-muted" role="status">{t('portal.loading')}</p>}
          {availability.isError && <ScheduleError error={availability.error} onRetry={() => void availability.refetch()} />}
          {availability.isSuccess && byCourt.length === 0 && <div className="portal-empty"><p>{t('booking.venue.noSlots')}</p></div>}
          {byCourt.map(([court, slots]) => <div className="slot-court" key={court}>
            <h3>{court}</h3>
            <div className="slot-grid" role="group" aria-label={court}>
              {slots.map((slot) => {
                const active = selected?.court_id === slot.court_id && selected.start === slot.start
                return <button key={`${slot.court_id}-${slot.start}`} type="button" className={`slot-button${active ? ' selected' : ''}`} aria-pressed={active} onClick={() => choose(slot)}>
                  <strong>{slot.start} – {slot.end}</strong><span>{formatVND(slot.total_vnd, language)}</span>
                </button>
              })}
            </div>
          </div>)}
        </section>

        {selected && <section className="content-section portal-panel hold-summary" aria-live="polite">
          <div>
            <p className="eyebrow">{t('booking.venue.selected')}</p>
            <h2>{selected.court_name} · {date} · {selected.start} – {selected.end}</h2>
            <p>{t('booking.venue.total')}: <strong>{formatVND(selected.total_vnd, language)}</strong></p>
            <p className="panel-muted">{t('booking.venue.holdNotice')}</p>
          </div>
          <button className="primary-button" type="button" disabled={hold.isPending} onClick={() => hold.mutate(selected)}>{hold.isPending ? t('crud.busy') : t('booking.venue.hold')}</button>
          {hold.isError && <ScheduleError error={hold.error} onRetry={() => hold.mutate(selected)} />}
        </section>}
      </>}
    </UserShell>
  )
}
