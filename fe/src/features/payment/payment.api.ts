import axios from 'axios'
import { http } from '@/lib/http'
import type { Payment, PaymentAccountPayload, PaymentAccountResponse, PaymentStatus } from './payment.types'

/** Accepted by the server; it checks the bytes, the browser only pre-checks. */
export const PAYMENT_IMAGE_TYPES = ['image/jpeg', 'image/png', 'image/webp']
export const PAYMENT_IMAGE_MAX_BYTES = 5 * 1024 * 1024

export function isPaymentImage(file: File) {
  return PAYMENT_IMAGE_TYPES.includes(file.type) && file.size > 0 && file.size <= PAYMENT_IMAGE_MAX_BYTES
}

function imageForm(file: File) {
  const form = new FormData()
  form.append('file', file)
  return form
}

export const paymentFileUrl = {
  bookingQR: (bookingId: string) => `/api/v1/bookings/${bookingId}/payment/qr`,
  bookingEvidence: (bookingId: string) => `/api/v1/bookings/${bookingId}/payment/evidence`,
  venueQR: (venueId: string) => `/api/v1/tenant/venues/${venueId}/payment-account/qr`,
  tenantEvidence: (paymentId: string) => `/api/v1/tenant/payments/${paymentId}/evidence`
}

export const paymentApi = {
  /** The booking's latest payment, or null before the customer starts one. */
  async getForBooking(bookingId: string) {
    try {
      const { data } = await http.get<{ payment: Payment }>(`/api/v1/bookings/${bookingId}/payment`)
      return data.payment
    } catch (error) {
      if (axios.isAxiosError(error) && error.response?.status === 404) return null
      throw error
    }
  },
  /** Returns the open payment or starts one; safe to repeat. */
  async start(bookingId: string) {
    const { data } = await http.post<{ payment: Payment }>(`/api/v1/bookings/${bookingId}/payment`)
    return data.payment
  },
  async submitEvidence(bookingId: string, file: File) {
    const { data } = await http.post<{ payment: Payment }>(`/api/v1/bookings/${bookingId}/payment/evidence`, imageForm(file), { timeout: 60_000 })
    return data.payment
  },
  async getAccount(venueId: string) {
    const { data } = await http.get<PaymentAccountResponse>(`/api/v1/tenant/venues/${venueId}/payment-account`)
    return data
  },
  async saveAccount(venueId: string, payload: PaymentAccountPayload) {
    const { data } = await http.put<PaymentAccountResponse>(`/api/v1/tenant/venues/${venueId}/payment-account`, payload)
    return data
  },
  async uploadQR(venueId: string, file: File) {
    const { data } = await http.put<PaymentAccountResponse>(`/api/v1/tenant/venues/${venueId}/payment-account/qr`, imageForm(file), { timeout: 60_000 })
    return data
  },
  async listForVenue(venueId: string, status: PaymentStatus | '') {
    const { data } = await http.get<{ items?: Payment[] }>(`/api/v1/tenant/venues/${venueId}/payments`, { params: status ? { status } : {} })
    return data.items ?? []
  },
  async review(paymentId: string, approve: boolean, note: string) {
    const { data } = await http.post<{ payment: Payment }>(`/api/v1/tenant/payments/${paymentId}/${approve ? 'approve' : 'reject'}`, { note })
    return data.payment
  },
  /** Images need the bearer token, so they load as blobs rather than <img src>. */
  async image(url: string) {
    const { data } = await http.get<Blob>(url, { responseType: 'blob', timeout: 60_000 })
    return data
  }
}
