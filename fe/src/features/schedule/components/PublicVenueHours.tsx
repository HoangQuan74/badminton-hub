import { useQuery } from '@tanstack/react-query'
import { Clock } from 'lucide-react'
import { useI18n } from '@/lib/use-i18n'
import { scheduleApi } from '../schedule.api'
import { dayKeys, WEEK_ORDER } from '../schedule.utils'

/** Read-only opening hours and cancellation policy on public venue cards. */
export function PublicVenueHours({ venueId }: { venueId: string }) {
  const { t } = useI18n()
  const hours = useQuery({ queryKey: ['public-venue-hours', venueId], queryFn: () => scheduleApi.getPublicHours(venueId), retry: false, staleTime: 5 * 60_000 })
  if (hours.isPending) return null
  if (hours.isError || hours.data.days.length === 0) return <p className="venue-hours muted"><Clock size={14} /> {t('schedule.public.noHours')}</p>
  return (
    <div className="venue-hours">
      <ul aria-label={t('schedule.tab.hours')}>
        {WEEK_ORDER.map((day) => {
          const current = hours.data.days.find((item) => item.day_of_week === day)
          return <li key={day}><span>{t(dayKeys[day])}</span><span>{current ? `${current.opens} – ${current.closes}` : t('schedule.closed')}</span></li>
        })}
      </ul>
      <p className="muted">{t('schedule.cancellationPolicy')}</p>
    </div>
  )
}
