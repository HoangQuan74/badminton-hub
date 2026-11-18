import type { ReactNode } from 'react'
import { useMutation } from '@tanstack/react-query'
import { LogOut, UserRound } from 'lucide-react'
import { Link, NavLink, useNavigate } from 'react-router'
import { LanguageSwitcher } from '@/components/LanguageSwitcher'
import { authApi } from '@/features/auth/auth.api'
import { tokenStorage } from '@/features/auth/auth.storage'
import { useAuthStore } from '@/features/auth/auth.store'
import { queryClient } from '@/lib/query-client'
import { useI18n } from '@/lib/use-i18n'

/** Header and footer shared by customer pages. */
export function UserShell({ children }: { children: ReactNode }) {
  const { t } = useI18n()
  const user = useAuthStore((state) => state.user)!
  const reset = useAuthStore((state) => state.reset)
  const navigate = useNavigate()
  const logout = useMutation({
    mutationFn: authApi.logout,
    onSettled: () => { tokenStorage.clear(); queryClient.clear(); reset(); navigate('/login', { replace: true }) }
  })
  return (
    <div className="home-page">
      <header className="site-header">
        <Link className="brand" to="/"><span className="brand-mark">B</span><span>BadmintonHub</span></Link>
        <nav aria-label={t('user.nav.discover')}>
          <NavLink to="/" end>{t('user.nav.discover')}</NavLink>
          <NavLink to="/bookings">{t('user.nav.bookings')}</NavLink>
        </nav>
        <div className="header-actions">
          <LanguageSwitcher />
          <span className="avatar-button"><UserRound size={18} /><span>{user.full_name}</span></span>
          <button className="icon-button bordered" type="button" onClick={() => logout.mutate()} disabled={logout.isPending} aria-label={t('user.logout')}><LogOut size={18} /></button>
        </div>
      </header>
      <main className="booking-main">{children}</main>
      <footer><span>© 2026 BadmintonHub</span><span>{t('user.footer')}</span></footer>
    </div>
  )
}
