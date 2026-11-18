import { lazy, Suspense } from 'react'
import { createBrowserRouter } from 'react-router'
import { ProtectedRoute } from './guards'
import { NotFoundPage } from '@/components/NotFoundPage'
import type { Portal } from '@/app/portal'

const LoginPage = lazy(() => import('@/features/auth/pages/LoginPage').then((module) => ({ default: module.LoginPage })))
const RegisterPage = lazy(() => import('@/features/auth/pages/RegisterPage').then((module) => ({ default: module.RegisterPage })))
const UserHomePage = lazy(() => import('@/features/user/pages/UserHomePage').then((module) => ({ default: module.UserHomePage })))
const TenantDashboardPage = lazy(() => import('@/features/tenant/pages/TenantDashboardPage').then((module) => ({ default: module.TenantDashboardPage })))
const TenantRegistrationPage = lazy(() => import('@/features/tenant/pages/TenantRegistrationPage').then((module) => ({ default: module.TenantRegistrationPage })))
const VenueSettingsPage = lazy(() => import('@/features/schedule/pages/VenueSettingsPage').then((module) => ({ default: module.VenueSettingsPage })))
const VenueDetailPage = lazy(() => import('@/features/booking/pages/VenueDetailPage').then((module) => ({ default: module.VenueDetailPage })))
const BookingDetailPage = lazy(() => import('@/features/booking/pages/BookingDetailPage').then((module) => ({ default: module.BookingDetailPage })))
const MyBookingsPage = lazy(() => import('@/features/booking/pages/MyBookingsPage').then((module) => ({ default: module.MyBookingsPage })))
const AdminDashboardPage = lazy(() => import('@/features/admin/pages/AdminDashboardPage').then((module) => ({ default: module.AdminDashboardPage })))

const fallback = <div className="route-loader">Loading…</div>

export function router(portal: Portal) {
  const protectedPage = portal === 'user'
    ? <Suspense fallback={fallback}><UserHomePage /></Suspense>
    : portal === 'tenant'
      ? <Suspense fallback={fallback}><TenantDashboardPage /></Suspense>
      : <Suspense fallback={fallback}><AdminDashboardPage /></Suspense>

  const routes = [
    { path: '/login', element: <Suspense fallback={fallback}><LoginPage /></Suspense> },
    ...(portal === 'user' ? [{ path: '/register', element: <Suspense fallback={fallback}><RegisterPage /></Suspense> }] : []),
    { element: <ProtectedRoute />, children: [{ path: '/', element: protectedPage }, ...(portal === 'user' ? [
      { path: '/tenant/register', element: <Suspense fallback={fallback}><TenantRegistrationPage /></Suspense> },
      { path: '/venues/:venueId', element: <Suspense fallback={fallback}><VenueDetailPage /></Suspense> },
      { path: '/bookings', element: <Suspense fallback={fallback}><MyBookingsPage /></Suspense> },
      { path: '/bookings/:bookingId', element: <Suspense fallback={fallback}><BookingDetailPage /></Suspense> }
    ] : []), ...(portal === 'tenant' ? [{ path: '/venues/:venueId/settings', element: <Suspense fallback={fallback}><VenueSettingsPage /></Suspense> }] : [])] },
    { path: '*', element: <NotFoundPage /> }
  ]

  return createBrowserRouter(routes)
}
