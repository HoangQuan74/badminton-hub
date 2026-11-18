export const BookingStatus = {
  PendingPayment: 'PENDING_PAYMENT', PaymentReview: 'PAYMENT_REVIEW', Confirmed: 'CONFIRMED', PaymentFailed: 'PAYMENT_FAILED', Expired: 'EXPIRED',
  CheckedIn: 'CHECKED_IN', Completed: 'COMPLETED', Cancelled: 'CANCELLED'
} as const
export type BookingStatus = typeof BookingStatus[keyof typeof BookingStatus]

export interface VenueSearchItem {
  id: string
  organization_id: string
  name: string
  slug: string
  address: string
  timezone: string
  available_slots: number | null
  min_price_vnd: number | null
}

export interface VenueSearchFilters {
  q: string
  date: string
  start: string
  end: string
  duration: number
  maxPrice: number
}

export interface AvailableSlot {
  court_id: string
  court_name: string
  start: string
  end: string
  starts_at: string
  ends_at: string
  total_vnd: number
}

export interface Availability {
  venue_id: string
  timezone: string
  date: string
  slots: AvailableSlot[]
}

export interface Booking {
  id: string
  court_id: string
  venue_id: string
  status: BookingStatus
  date: string
  start: string
  end: string
  timezone: string
  starts_at: string
  ends_at: string
  hold_expires_at: string | null
  total_vnd: number
  price_lines: { start: string; end: string; price_per_hour_vnd: number; amount_vnd: number }[]
  cancellation_policy: string
  created_at: string
}

export interface HoldPayload {
  court_id: string
  date: string
  start: string
  end: string
}
