import { useState, type FormEvent } from 'react'
import { useQuery } from '@tanstack/react-query'
import { CalendarDays, Clock3, MapPin, Search, Wallet } from 'lucide-react'
import { Link, useSearchParams } from 'react-router'
import { formatVND, venueToday } from '@/features/schedule/schedule.utils'
import { ScheduleError } from '@/features/schedule/components/ScheduleError'
import { useI18n } from '@/lib/use-i18n'
import { bookingApi } from '../booking.api'
import type { VenueSearchFilters } from '../booking.types'
import { timePresets, type TimePreset } from '../booking.utils'

/** Search state lives in the URL so results survive reloads and sharing. */
export function VenueSearch() {
  const { t, language } = useI18n()
  const [params, setParams] = useSearchParams()
  const preset = (params.get('time') ?? 'any') as TimePreset
  const filters: VenueSearchFilters = {
    q: params.get('q') ?? '',
    date: params.get('date') ?? '',
    start: timePresets[preset]?.start ?? '',
    end: timePresets[preset]?.end ?? '',
    duration: Number(params.get('duration') ?? 60),
    maxPrice: Number(params.get('max_price') ?? 0)
  }
  const searched = params.has('searched')
  const [draft, setDraft] = useState({ q: filters.q, date: filters.date, time: preset, duration: String(filters.duration), maxPrice: filters.maxPrice ? String(filters.maxPrice) : '' })
  const results = useQuery({ queryKey: ['venue-search', filters], queryFn: () => bookingApi.searchVenues(filters), enabled: searched })

  const submit = (event: FormEvent) => {
    event.preventDefault()
    const next = new URLSearchParams({ searched: '1' })
    if (draft.q.trim()) next.set('q', draft.q.trim())
    if (draft.date) next.set('date', draft.date)
    if (draft.time !== 'any') next.set('time', draft.time)
    next.set('duration', draft.duration)
    if (draft.maxPrice) next.set('max_price', draft.maxPrice)
    setParams(next)
  }

  return (
    <>
      <form className="search-panel" onSubmit={submit} role="search">
        <label><span><MapPin size={16} /> {t('user.area')}</span><input maxLength={100} placeholder={t('user.areaPlaceholder')} value={draft.q} onChange={(event) => setDraft({ ...draft, q: event.target.value })} /></label>
        <label><span><CalendarDays size={16} /> {t('user.playDate')}</span><input type="date" min={venueToday('Asia/Ho_Chi_Minh')} value={draft.date} onChange={(event) => setDraft({ ...draft, date: event.target.value })} /></label>
        <label><span><Clock3 size={16} /> {t('user.timeSlot')}</span><select value={draft.time} onChange={(event) => setDraft({ ...draft, time: event.target.value as TimePreset })}>
          <option value="any">{t('booking.search.anyTime')}</option>
          <option value="morning">{t('booking.search.morning')}</option>
          <option value="afternoon">{t('booking.search.afternoon')}</option>
          <option value="evening">{t('booking.search.evening')}</option>
        </select></label>
        <label><span><Wallet size={16} /> {t('booking.search.maxPrice')}</span><input type="number" min={0} step={10000} placeholder="200000" value={draft.maxPrice} onChange={(event) => setDraft({ ...draft, maxPrice: event.target.value })} /></label>
        <button type="submit" disabled={results.isFetching}><Search size={19} /> {t('user.search')}</button>
      </form>

      {searched && <section className="content-section search-results" aria-live="polite">
        <div className="section-heading"><div><p className="eyebrow">{t('booking.search.results')}</p><h2>{filters.date ? t('booking.search.availableOn', { date: filters.date }) : t('booking.search.matching')}</h2></div></div>
        {results.isPending && <p className="panel-muted" role="status">{t('portal.loading')}</p>}
        {results.isError && <ScheduleError error={results.error} onRetry={() => void results.refetch()} />}
        {results.isSuccess && results.data.length === 0 && <div className="portal-empty"><p>{t('booking.search.empty')}</p></div>}
        <ul className="resource-list">
          {results.data?.map((venue) => <li key={venue.id}>
            <div>
              <strong>{venue.name}</strong>
              <p><MapPin size={14} /> {venue.address}</p>
              {venue.available_slots !== null && <p className="panel-muted">{t('booking.search.slots', { count: venue.available_slots })} · {t('booking.search.from', { price: formatVND(venue.min_price_vnd ?? 0, language) })}</p>}
            </div>
            <Link className="primary-button" to={`/venues/${venue.id}${filters.date ? `?date=${filters.date}` : ''}`}>{t('booking.search.view')}</Link>
          </li>)}
        </ul>
      </section>}
    </>
  )
}
