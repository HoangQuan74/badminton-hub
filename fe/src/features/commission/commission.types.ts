export const CommissionScope = {
  Platform: 'PLATFORM',
  Organization: 'ORGANIZATION',
  Venue: 'VENUE'
} as const
export type CommissionScope = typeof CommissionScope[keyof typeof CommissionScope]

/** Shared terms of a rule; the fee formula lives on the server. */
export interface CommissionTerms {
  rate_bps: number
  fixed_fee_vnd: number
  min_fee_vnd: number
  /** null means no cap. */
  max_fee_vnd: number | null
}

export interface CommissionRule extends CommissionTerms {
  id: string
  scope: CommissionScope
  organization_id: string
  venue_id: string
  note: string
  version: number
  updated_by: string
  updated_at: string
}

export interface CommissionRuleInput extends CommissionTerms {
  scope: CommissionScope
  organization_id?: string
  venue_id?: string
  note: string
  /** 0 creates the rule. */
  version: number
}

export interface CommissionPreview {
  rule: CommissionRule
  amount_vnd: number
  platform_fee_vnd: number
  venue_receivable_vnd: number
}

/** What a venue's owner and staff see: terms without rule IDs or admin notes. */
export interface VenueCommission extends CommissionTerms {
  scope: CommissionScope
  updated_at: string
}
