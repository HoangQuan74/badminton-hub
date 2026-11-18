import { Link } from 'react-router'
import { useMutation, useQuery } from '@tanstack/react-query'
import { CalendarDays, ChevronRight, LogOut, MapPin, UserRound } from 'lucide-react'
import { useNavigate } from 'react-router'
import { authApi } from '@/features/auth/auth.api'
import { tokenStorage } from '@/features/auth/auth.storage'
import { useAuthStore } from '@/features/auth/auth.store'
import { catalogApi } from '@/features/catalog/catalog.api'
import { PublicVenueHours } from '@/features/schedule/components/PublicVenueHours'
import { VenueSearch } from '@/features/booking/components/VenueSearch'
import { queryClient } from '@/lib/query-client'
import { LanguageSwitcher } from '@/components/LanguageSwitcher'
import { useI18n } from '@/lib/use-i18n'

export function UserHomePage() {
  const { t } = useI18n()
  const venuesQuery = useQuery({ queryKey: ['public-venues'], queryFn: catalogApi.listPublicVenues })
  const user = useAuthStore((state) => state.user)!
  const reset = useAuthStore((state) => state.reset)
  const navigate = useNavigate()
  const logout = useMutation({
    mutationFn: authApi.logout,
    onSettled: () => {
      tokenStorage.clear()
      queryClient.clear()
      reset()
      navigate('/login', { replace: true })
    }
  })
  const firstName = user.full_name.trim().split(/\s+/).at(-1) || 'bạn'

  return (
    <div className="home-page">
      <header className="site-header">
        <a className="brand" href="/"><span className="brand-mark">B</span><span>BadmintonHub</span></a>
        <nav aria-label={t('user.nav.discover')}><a className="active" href="#discover">{t('user.nav.discover')}</a><Link to="/bookings">{t('user.nav.bookings')}</Link><a href="#favorites">{t('user.nav.favorites')}</a></nav>
        <div className="header-actions">
          <LanguageSwitcher />
          <button className="avatar-button" type="button" aria-label={t('user.account')}><UserRound size={18} /><span>{user.full_name}</span></button>
          <button className="icon-button bordered" type="button" onClick={() => logout.mutate()} disabled={logout.isPending} aria-label={t('user.logout')}><LogOut size={18} /></button>
        </div>
      </header>

      <main>
        <section className="hero" id="discover">
          <div className="hero-copy">
            <p className="eyebrow light">{t('user.greeting', { name: firstName })}</p>
            <h1>{t('user.heroTitle')}<br /><em>{t('user.heroEmphasis')}</em></h1>
            <p>{t('user.heroDescription')}</p>
          </div>
          <VenueSearch />
        </section>

        <section className="content-section">
          <div className="section-heading"><div><p className="eyebrow">{t('user.nearby')}</p><h2>{t('user.popularVenues')}</h2></div><button className="text-button" type="button">{t('user.seeAll')} <ChevronRight size={17} /></button></div>
          {venuesQuery.isLoading && <div className="portal-empty" role="status"><p>{t('user.venuesLoading')}</p></div>}
          {venuesQuery.isError && <div className="portal-empty" role="alert"><p>{t('user.venuesError')}</p><button className="secondary-button" type="button" onClick={() => venuesQuery.refetch()}>{t('user.retry')}</button></div>}
          {!venuesQuery.isLoading && !venuesQuery.isError && venuesQuery.data?.length === 0 && <div className="portal-empty"><p>{t('user.noVenues')}</p></div>}
          <div className="venue-grid">
            {venuesQuery.data?.map((venue, index) => (
              <article className="venue-card" key={venue.name}>
                <div className={`venue-visual ${index % 2 === 0 ? 'lime' : 'blue'}`}><span className="court-lines" aria-hidden="true" /><span className="venue-badge">{t('user.courtsCount', { count: venue.courts.length })}</span><span className="venue-number">0{index + 1}</span></div>
                <div className="venue-info"><div className="venue-topline"><h3><Link to={`/venues/${venue.id}`}>{venue.name}</Link></h3></div><p><MapPin size={15} /> {venue.address}</p><div className="venue-footer"><span>{t('user.activeCourts')} <strong>{venue.courts.length}</strong></span><Link to={`/venues/${venue.id}`} aria-label={t('user.viewVenue', { name: venue.name })}><ChevronRight size={18} /></Link></div><div className="court-list">{venue.courts.map((court) => <span className="court-chip" key={court.id}>{court.name}</span>)}</div><PublicVenueHours venueId={venue.id} /></div>
              </article>
            ))}
          </div>
        </section>

        <section className="content-section"><Link className="primary-button" to="/tenant/register">{t('registration.title')}</Link></section>
        <section className="quick-strip" id="bookings"><div><span className="quick-icon"><CalendarDays /></span><div><p className="eyebrow">{t('user.upcoming')}</p><h2>{t('user.noBookings')}</h2><p>{t('user.noBookingsDescription')}</p></div></div><Link className="secondary-button" to="/bookings">{t('booking.history.title')}</Link></section>
      </main>
      <footer><span>© 2026 BadmintonHub</span><span>{t('user.footer')}</span></footer>
    </div>
  )
}
