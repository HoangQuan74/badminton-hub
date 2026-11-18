import { http } from '@/lib/http'

export interface ReviewVenue {
  id: string
  organization_id: string
  organization_name?: string
  name: string
  slug: string
  address: string
  timezone: string
  status: string
}

export const venueReviewApi = {
  async list(status: string) {
    const { data } = await http.get<{ items?: ReviewVenue[] }>('/api/v1/admin/venues', { params: { status } })
    return data.items ?? []
  },
  async review(id: string, decision: 'publish' | 'return', note: string) {
    const { data } = await http.post<{ venue: ReviewVenue }>(`/api/v1/admin/venues/${id}/${decision}`, { note })
    return data.venue
  }
}
