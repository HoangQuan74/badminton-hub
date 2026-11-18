export const DayType = { Weekday: 'WEEKDAY', Weekend: 'WEEKEND' } as const
export type DayType = typeof DayType[keyof typeof DayType]

export const BlockReason = { Maintenance: 'MAINTENANCE', PrivateUse: 'PRIVATE_USE', Other: 'OTHER' } as const
export type BlockReason = typeof BlockReason[keyof typeof BlockReason]

/** Venue-local wall-clock time "HH:MM"; "24:00" only as a closing time. */
export type LocalTime = string

export interface OperatingDay {
  day_of_week: number
  opens: LocalTime
  closes: LocalTime
}

export interface ScheduleException {
  id: string
  date: string
  is_closed: boolean
  opens?: LocalTime
  closes?: LocalTime
  reason: string
}

export interface VenueSchedule {
  venue_id: string
  timezone: string
  version: number
  days: OperatingDay[]
  exceptions: ScheduleException[]
  cancellation_policy: { code: string }
}

export interface ScheduleExceptionPayload {
  date: string
  is_closed: boolean
  opens?: LocalTime
  closes?: LocalTime
  reason: string
}

export interface PricingRule {
  id?: string
  court_id: string | null
  day_type: DayType
  start: LocalTime
  end: LocalTime
  price_per_hour_vnd: number
  priority: number
}

export interface UncoveredRange {
  court_id: string | null
  day_type: DayType
  start: LocalTime
  end: LocalTime
}

export interface PricingRules {
  venue_id: string
  version: number
  rules: PricingRule[]
  uncovered: UncoveredRange[]
}

export interface PriceQuotePayload {
  court_id: string
  date: string
  start: LocalTime
  end: LocalTime
}

export interface PriceQuote {
  court_id: string
  date: string
  start: LocalTime
  end: LocalTime
  starts_at: string
  ends_at: string
  total_vnd: number
  lines: { rule_id: string; start: LocalTime; end: LocalTime; price_per_hour_vnd: number; amount_vnd: number }[]
}

export interface CourtBlock {
  id: string
  court_id: string
  venue_id: string
  date: string
  start: LocalTime
  end: LocalTime
  starts_at: string
  ends_at: string
  reason: BlockReason
  note: string
  active: boolean
  created_by: string
  created_at: string
  released_at: string | null
}

export interface CourtBlockPayload {
  date: string
  start: LocalTime
  end: LocalTime
  reason: BlockReason
  note: string
}

export interface TimeConflict {
  kind: 'BLOCK' | 'BOOKING'
  starts_at: string
  ends_at: string
}
