import { http, publicHttp } from '@/lib/http'
import type {
  CourtBlock, CourtBlockPayload, OperatingDay, PriceQuote, PriceQuotePayload, PricingRule, PricingRules,
  ScheduleException, ScheduleExceptionPayload, VenueSchedule
} from './schedule.types'

export const scheduleApi = {
  async getHours(venueId: string) {
    const { data } = await http.get<VenueSchedule>(`/api/v1/tenant/venues/${venueId}/operating-hours`)
    return data
  },
  async replaceHours(venueId: string, version: number, days: OperatingDay[]) {
    const { data } = await http.put<VenueSchedule>(`/api/v1/tenant/venues/${venueId}/operating-hours`, { version, days })
    return data
  },
  async createException(venueId: string, payload: ScheduleExceptionPayload) {
    const { data } = await http.post<{ exception: ScheduleException }>(`/api/v1/tenant/venues/${venueId}/operating-hour-exceptions`, payload)
    return data.exception
  },
  async deleteException(exceptionId: string) {
    await http.delete(`/api/v1/tenant/operating-hour-exceptions/${exceptionId}`)
  },
  async getPublicHours(venueId: string) {
    const { data } = await publicHttp.get<VenueSchedule>(`/api/v1/venues/${venueId}/operating-hours`)
    return data
  }
}

export const pricingApi = {
  async getRules(venueId: string) {
    const { data } = await http.get<PricingRules>(`/api/v1/tenant/venues/${venueId}/pricing-rules`)
    return data
  },
  async replaceRules(venueId: string, version: number, rules: PricingRule[]) {
    const payload = rules.map(({ court_id, day_type, start, end, price_per_hour_vnd, priority }) => ({ court_id, day_type, start, end, price_per_hour_vnd, priority }))
    const { data } = await http.put<PricingRules>(`/api/v1/tenant/venues/${venueId}/pricing-rules`, { version, rules: payload })
    return data
  },
  async quote(venueId: string, payload: PriceQuotePayload) {
    const { data } = await http.post<PriceQuote>(`/api/v1/tenant/venues/${venueId}/price-quotes`, payload)
    return data
  }
}

export const courtBlockApi = {
  async list(venueId: string, date: string) {
    const { data } = await http.get<{ items?: CourtBlock[] }>(`/api/v1/tenant/venues/${venueId}/court-blocks`, { params: { date } })
    return data.items ?? []
  },
  /** The same idempotency key must be reused when retrying the same request. */
  async create(courtId: string, payload: CourtBlockPayload, idempotencyKey: string) {
    const { data } = await http.post<{ block: CourtBlock }>(`/api/v1/tenant/courts/${courtId}/blocks`, payload, { headers: { 'Idempotency-Key': idempotencyKey } })
    return data.block
  },
  async release(blockId: string) {
    const { data } = await http.delete<{ block: CourtBlock }>(`/api/v1/tenant/court-blocks/${blockId}`)
    return data.block
  }
}
