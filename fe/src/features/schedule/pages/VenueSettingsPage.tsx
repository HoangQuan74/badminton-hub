import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Building2, CalendarDays, Landmark, LayoutDashboard } from 'lucide-react'
import { Link, useNavigate, useParams, useSearchParams } from 'react-router'
import { BuiltinRole } from '@/constants/domain'
import { authApi } from '@/features/auth/auth.api'
import { tokenStorage } from '@/features/auth/auth.storage'
import { useAuthStore } from '@/features/auth/auth.store'
import { catalogApi } from '@/features/catalog/catalog.api'
import { PortalShell } from '@/features/portals/components/PortalShell'
import type { TranslationKey } from '@/lib/i18n'
import { useI18n } from '@/lib/use-i18n'
import { PaymentAccountEditor } from '@/features/payment/components/PaymentAccountEditor'
import { PaymentReviewBoard } from '@/features/payment/components/PaymentReviewBoard'
import { VenueCommissionNotice } from '@/features/commission/components/VenueCommissionNotice'
import { CourtBlockBoard } from '../components/CourtBlockBoard'
import { PricingRulesEditor } from '../components/PricingRulesEditor'
import { ScheduleError } from '../components/ScheduleError'
import { ScheduleExceptionList } from '../components/ScheduleExceptionList'
import { WeeklyHoursEditor } from '../components/WeeklyHoursEditor'
import { pricingApi, scheduleApi } from '../schedule.api'
import { venueToday } from '../schedule.utils'

const tabs = ['hours', 'exceptions', 'pricing', 'blocks', 'payments', 'account'] as const
type Tab = typeof tabs[number]
const tabKeys: Record<Tab, TranslationKey> = {
  hours: 'schedule.tab.hours', exceptions: 'schedule.tab.exceptions', pricing: 'schedule.tab.pricing', blocks: 'schedule.tab.blocks',
  payments: 'schedule.tab.payments', account: 'schedule.tab.account'
}

export function VenueSettingsPage() {
  const { t } = useI18n()
  const { venueId = '' } = useParams()
  const [params, setParams] = useSearchParams()
  const user = useAuthStore((state) => state.user)!
  const reset = useAuthStore((state) => state.reset)
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  // Hours and pricing are owner decisions; staff manage day-to-day blocks.
  const isOwner = user.roles?.includes(BuiltinRole.TenantOwner) ?? false
  const tab: Tab = (tabs as readonly string[]).includes(params.get('tab') ?? '') ? params.get('tab') as Tab : 'hours'

  const venues = useQuery({ queryKey: ['tenant-venues'], queryFn: catalogApi.listTenantVenues })
  const venue = venues.data?.find((item) => item.id === venueId)
  const courts = useQuery({ queryKey: ['tenant-courts', venueId], queryFn: () => catalogApi.listTenantCourts(venueId), enabled: Boolean(venue) })
  const hours = useQuery({ queryKey: ['venue-hours', venueId], queryFn: () => scheduleApi.getHours(venueId), enabled: Boolean(venue) })
  const pricing = useQuery({ queryKey: ['venue-pricing', venueId], queryFn: () => pricingApi.getRules(venueId), enabled: Boolean(venue) && tab === 'pricing' })
  const activeCourts = courts.data?.filter((court) => court.status === 'ACTIVE') ?? []
  const timezone = hours.data?.timezone ?? venue?.timezone ?? 'Asia/Ho_Chi_Minh'
  const date = params.get('date') ?? venueToday(timezone)

  const logout = useMutation({
    mutationFn: authApi.logout,
    onSettled: () => { tokenStorage.clear(); queryClient.clear(); reset(); navigate('/login', { replace: true }) }
  })
  const select = (next: Tab) => setParams((current) => { current.set('tab', next); return current })
  const setDate = (value: string) => setParams((current) => { current.set('date', value); return current })

  return (
    <PortalShell
      portal="Tenant"
      title={t('portal.tenantTitle')}
      navigation={[
        { label: t('portal.overview'), href: '/', icon: LayoutDashboard },
        { label: t('portal.venuesAndCourts'), href: '/#venues', icon: Building2 },
        { label: t('portal.schedule'), href: `/venues/${venueId}/settings?tab=blocks`, icon: CalendarDays },
        { label: t('schedule.tab.payments'), href: `/venues/${venueId}/settings?tab=payments`, icon: Landmark }
      ]}
      userName={user.full_name}
      onLogout={() => logout.mutate()}
      logoutPending={logout.isPending}
    >
      <Link className="panel-link" to="/#venues"><ArrowLeft size={16} /> {t('schedule.back')}</Link>
      <section className="portal-intro">
        <div>
          <p className="eyebrow">{t('schedule.eyebrow')}</p>
          <h1>{venue?.name ?? t('schedule.title')}</h1>
          {venue && <p>{venue.address} · {timezone}</p>}
        </div>
      </section>

      {venues.isPending && <p className="panel-muted" role="status">{t('portal.loading')}</p>}
      {venues.isError && <ScheduleError error={venues.error} onRetry={() => void venues.refetch()} />}
      {venues.isSuccess && !venue && <div className="portal-empty"><h3>{t('schedule.venueNotFound')}</h3><Link className="secondary-button" to="/">{t('schedule.back')}</Link></div>}

      {venue && <section className="portal-panel">
        <div className="schedule-tabs" role="tablist" aria-label={t('schedule.title')}>
          {tabs.map((item) => (
            <button key={item} id={`tab-${item}`} role="tab" type="button" aria-selected={tab === item} aria-controls={`panel-${item}`}
              className={tab === item ? 'active' : ''} onClick={() => select(item)}>{t(tabKeys[item])}</button>
          ))}
        </div>

        <div id={`panel-${tab}`} role="tabpanel" aria-labelledby={`tab-${tab}`}>
          {(tab === 'hours' || tab === 'exceptions') && <>
            {hours.isPending && <p className="panel-muted" role="status">{t('portal.loading')}</p>}
            {hours.isError && <ScheduleError error={hours.error} onRetry={() => void hours.refetch()} />}
            {hours.data && tab === 'hours' && <WeeklyHoursEditor key={hours.data.version} venueId={venueId} schedule={hours.data} canEdit={isOwner} onReload={() => void hours.refetch()} />}
            {hours.data && tab === 'exceptions' && <ScheduleExceptionList venueId={venueId} schedule={hours.data} canEdit={isOwner} />}
            {hours.data && <p className="panel-muted">{t('schedule.cancellationPolicy')}</p>}
          </>}

          {tab === 'pricing' && <>
            {(pricing.isPending || courts.isPending) && <p className="panel-muted" role="status">{t('portal.loading')}</p>}
            {pricing.isError && <ScheduleError error={pricing.error} onRetry={() => void pricing.refetch()} />}
            {courts.isError && <ScheduleError error={courts.error} onRetry={() => void courts.refetch()} />}
            {pricing.data && courts.data && <PricingRulesEditor key={pricing.data.version} venueId={venueId} timezone={timezone} pricing={pricing.data}
              courts={activeCourts} canEdit={isOwner} onReload={() => void pricing.refetch()} />}
          </>}

          {tab === 'blocks' && <>
            {courts.isPending && <p className="panel-muted" role="status">{t('portal.loading')}</p>}
            {courts.isError && <ScheduleError error={courts.error} onRetry={() => void courts.refetch()} />}
            {courts.data && <CourtBlockBoard venueId={venueId} timezone={timezone} courts={activeCourts} date={date} onDateChange={setDate} />}
          </>}

          {tab === 'payments' && <PaymentReviewBoard venueId={venueId} courts={courts.data ?? []} />}
          {tab === 'account' && <>
            <PaymentAccountEditor venueId={venueId} canEdit={isOwner} />
            <VenueCommissionNotice venueId={venueId} />
          </>}
        </div>
      </section>}
    </PortalShell>
  )
}
