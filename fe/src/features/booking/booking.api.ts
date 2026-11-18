import { http, publicHttp } from '@/lib/http'
import type { Availability, Booking, HoldPayload, VenueSearchFilters, VenueSearchItem } from './booking.types'

export const bookingApi = {
  async searchVenues(filters: VenueSearchFilters) {
    const params: Record<string, string | number> = {}
    if (filters.q.trim()) params.q = filters.q.trim()
    if (filters.date) {
      params.date = filters.date
      if (filters.start) params.start = filters.start
      if (filters.end) params.end = filters.end
      if (filters.duration) params.duration = filters.duration
      if (filters.maxPrice) params.max_price = filters.maxPrice
    }
    const { data } = await publicHttp.get<{ items?: VenueSearchItem[] }>('/api/v1/venue-search', { params })
    return data.items ?? []
  },
  async availability(venueId: string, date: string, duration: number) {
    const { data } = await publicHttp.get<Availability>(`/api/v1/venues/${venueId}/availability`, { params: { date, duration } })
    return data
  },
  /** Reuse the same idempotency key when retrying the same hold. */
  async createHold(payload: HoldPayload, idempotencyKey: string) {
    const { data } = await http.post<{ booking: Booking }>('/api/v1/bookings', payload, { headers: { 'Idempotency-Key': idempotencyKey } })
    return data.booking
  },
  async get(bookingId: string) {
    const { data } = await http.get<{ booking: Booking }>(`/api/v1/bookings/${bookingId}`)
    return data.booking
  },
  async list(cursor?: string) {
    const { data } = await http.get<{ items?: Booking[]; next_cursor: string | null }>('/api/v1/bookings', { params: cursor ? { cursor, limit: 20 } : { limit: 20 } })
    return { items: data.items ?? [], nextCursor: data.next_cursor ?? undefined }
  }
}
