import { http } from '@/lib/http'
import type { CommissionPreview, CommissionRule, CommissionRuleInput, VenueCommission } from './commission.types'

/** Admin Gateway: platform admins manage the rules. */
export const commissionApi = {
  async list() {
    const { data } = await http.get<{ items?: CommissionRule[] }>('/api/v1/admin/commission-rules')
    return data.items ?? []
  },
  async save(input: CommissionRuleInput) {
    const { data } = await http.put<{ rule: CommissionRule }>('/api/v1/admin/commission-rules', input)
    return data.rule
  },
  async remove(rule: Pick<CommissionRule, 'id' | 'version'>) {
    await http.delete(`/api/v1/admin/commission-rules/${rule.id}`, { params: { version: rule.version } })
  },
  async preview(input: { organization_id?: string; venue_id?: string; amount_vnd: number }) {
    const { data } = await http.post<CommissionPreview>('/api/v1/admin/commission-rules/preview', input)
    return data
  }
}

/** User Gateway: the venue's owner and staff read their effective rule. */
export const venueCommissionApi = {
  async get(venueId: string) {
    const { data } = await http.get<{ commission: VenueCommission }>(`/api/v1/tenant/venues/${venueId}/commission`)
    return data.commission
  }
}
