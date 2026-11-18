export const PaymentStatus = {
  AwaitingTransfer: 'AWAITING_TRANSFER', PendingReview: 'PENDING_REVIEW', Succeeded: 'SUCCEEDED', Failed: 'FAILED', Expired: 'EXPIRED'
} as const
export type PaymentStatus = typeof PaymentStatus[keyof typeof PaymentStatus]

export interface PaymentAccount {
  venue_id: string
  bank_name: string
  account_number: string
  account_name: string
  has_qr: boolean
  version: number
  updated_at: string | null
}

export interface PaymentAccountResponse {
  configured: boolean
  account: PaymentAccount
}

export interface PaymentAccountPayload {
  bank_name: string
  account_number: string
  account_name: string
  version: number
}

export interface Payment {
  id: string
  booking_id: string
  venue_id: string
  court_id: string
  status: PaymentStatus
  method: 'MANUAL_TRANSFER'
  amount_vnd: number
  transfer_reference: string
  payee: PaymentAccount
  has_evidence: boolean
  expires_at: string
  submitted_at: string | null
  reviewed_at: string | null
  review_note: string
  booking_synced: boolean
  date: string
  start: string
  end: string
  starts_at: string
  created_at: string
}
