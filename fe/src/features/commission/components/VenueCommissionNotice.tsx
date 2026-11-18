import { useQuery } from '@tanstack/react-query'
import { Percent } from 'lucide-react'
import { ScheduleError } from '@/features/schedule/components/ScheduleError'
import { formatVND } from '@/features/schedule/schedule.utils'
import { useI18n } from '@/lib/use-i18n'
import { venueCommissionApi } from '../commission.api'
import { describeTerms, estimateFee } from '../commission.utils'

const EXAMPLE_AMOUNT = 100_000

/** Shows the venue's owner and staff the platform fee on online bookings. */
export function VenueCommissionNotice({ venueId }: { venueId: string }) {
  const { t, language } = useI18n()
  const commission = useQuery({ queryKey: ['venue-commission', venueId], queryFn: () => venueCommissionApi.get(venueId) })
  return (
    <section className="commission-card" aria-labelledby="venue-commission-title">
      <h3 id="venue-commission-title"><Percent size={18} /> {t('commission.venue.title')}</h3>
      {commission.isPending && <p className="panel-muted" role="status">{t('portal.loading')}</p>}
      {commission.isError && <ScheduleError error={commission.error} onRetry={() => void commission.refetch()} />}
      {commission.data && <>
        <p><strong>{describeTerms(commission.data, language, t)}</strong></p>
        <p className="panel-muted">{t('commission.venue.example', {
          amount: formatVND(EXAMPLE_AMOUNT, language),
          fee: formatVND(estimateFee(commission.data, EXAMPLE_AMOUNT), language)
        })}</p>
        <p className="panel-muted">{t('commission.venue.explain')}</p>
      </>}
    </section>
  )
}
