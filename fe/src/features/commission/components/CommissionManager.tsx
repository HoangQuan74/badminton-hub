import { useMemo, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Percent } from 'lucide-react'
import { ScheduleError } from '@/features/schedule/components/ScheduleError'
import { apiErrorCode, formatVND } from '@/features/schedule/schedule.utils'
import { tenantReviewApi } from '@/features/tenant/tenant-review.api'
import { venueReviewApi } from '@/features/venue/venue-review.api'
import { useI18n } from '@/lib/use-i18n'
import { commissionApi } from '../commission.api'
import { CommissionScope, type CommissionRule, type CommissionTerms } from '../commission.types'
import { commissionScopeKeys, describeTerms } from '../commission.utils'
import { CommissionTermsForm } from './CommissionTermsForm'

const RULES_KEY = ['commission-rules']
type OverrideScope = typeof CommissionScope.Organization | typeof CommissionScope.Venue

interface Target { id: string; name: string; organizationId?: string }

/** Platform admins set the default rate and per-organization or per-venue overrides. */
export function CommissionManager() {
  const { t } = useI18n()
  const rules = useQuery({ queryKey: RULES_KEY, queryFn: commissionApi.list })
  const organizations = useQuery({ queryKey: ['commission-organizations'], queryFn: () => tenantReviewApi.list('ACTIVE') })
  const venues = useQuery({
    queryKey: ['commission-venues'],
    queryFn: async () => (await Promise.all(['PUBLISHED', 'PENDING_APPROVAL'].map((status) => venueReviewApi.list(status)))).flat()
  })
  const organizationTargets = useMemo<Target[]>(() => (organizations.data ?? []).map((item) => ({ id: item.organization.id, name: item.organization.name })), [organizations.data])
  const venueTargets = useMemo<Target[]>(() => (venues.data ?? []).map((venue) => ({
    id: venue.id, organizationId: venue.organization_id, name: venue.organization_name ? `${venue.name} · ${venue.organization_name}` : venue.name
  })), [venues.data])
  const targetName = (rule: CommissionRule) => rule.scope === CommissionScope.Venue
    ? venueTargets.find((item) => item.id === rule.venue_id)?.name ?? rule.venue_id
    : organizationTargets.find((item) => item.id === rule.organization_id)?.name ?? rule.organization_id

  const platform = rules.data?.find((rule) => rule.scope === CommissionScope.Platform)
  const overrides = rules.data?.filter((rule) => rule.scope !== CommissionScope.Platform) ?? []

  return (
    <section className="portal-panel resource-manager" id="commission" aria-labelledby="commission-title">
      <h2 id="commission-title"><Percent size={20} /> {t('commission.title')}</h2>
      <p className="panel-muted">{t('commission.intro')}</p>
      {rules.isPending && <p className="panel-muted" role="status">{t('portal.loading')}</p>}
      {rules.isError && <ScheduleError error={rules.error} onRetry={() => void rules.refetch()} />}
      {rules.isSuccess && <>
        {platform ? <PlatformRule rule={platform} onReload={() => void rules.refetch()} />
          : <div className="portal-notice warning" role="status">{t('commission.platformMissing')}</div>}

        <h3>{t('commission.overrides')}</h3>
        <p className="panel-muted">{t('commission.overridesIntro')}</p>
        {overrides.length === 0 && <p className="panel-muted">{t('commission.noOverrides')}</p>}
        <ul className="commission-list">
          {overrides.map((rule) => <OverrideRule key={rule.id} rule={rule} name={targetName(rule)} onReload={() => void rules.refetch()} />)}
        </ul>
        <NewOverride organizations={organizationTargets} venues={venueTargets} existing={overrides}
          targetsError={organizations.isError || venues.isError} />
        <CommissionPreviewPanel venues={venueTargets} />
      </>}
    </section>
  )
}

function useSaveRule(onDone?: () => void) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: commissionApi.save,
    onSuccess: () => { onDone?.() },
    onSettled: () => queryClient.invalidateQueries({ queryKey: RULES_KEY })
  })
}

function RuleSummary({ rule }: { rule: CommissionRule }) {
  const { t, language } = useI18n()
  return <>
    <p><strong>{describeTerms(rule, language, t)}</strong></p>
    {rule.note && <p className="panel-muted">{rule.note}</p>}
    <p className="panel-muted">{t('commission.updated', { time: new Date(rule.updated_at).toLocaleString(language === 'vi' ? 'vi-VN' : 'en-GB'), version: rule.version })}</p>
  </>
}

function PlatformRule({ rule, onReload }: { rule: CommissionRule; onReload: () => void }) {
  const { t } = useI18n()
  const [editing, setEditing] = useState(false)
  const save = useSaveRule(() => setEditing(false))
  const stale = apiErrorCode(save.error) === 'VERSION_CONFLICT'
  return (
    <article className="commission-card">
      <div className="payment-review-head">
        <h3>{t('commission.scope.platform')}</h3>
        {!editing && <button className="secondary-button" type="button" onClick={() => { save.reset(); setEditing(true) }}>{t('commission.edit')}</button>}
      </div>
      {editing
        ? <CommissionTermsForm idPrefix="commission-platform" initial={rule} submitLabel={t('commission.save')} pending={save.isPending} error={save.error}
            onReload={stale ? () => { setEditing(false); onReload() } : undefined} onCancel={() => setEditing(false)}
            onSubmit={(terms, note) => save.mutate({ ...terms, scope: CommissionScope.Platform, note, version: rule.version })} />
        : <RuleSummary rule={rule} />}
      {save.isSuccess && !editing && <p className="form-success" role="status">{t('commission.saved')}</p>}
    </article>
  )
}

function OverrideRule({ rule, name, onReload }: { rule: CommissionRule; name: string; onReload: () => void }) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const [editing, setEditing] = useState(false)
  const save = useSaveRule(() => setEditing(false))
  const remove = useMutation({
    mutationFn: () => commissionApi.remove(rule),
    onSettled: () => queryClient.invalidateQueries({ queryKey: RULES_KEY })
  })
  const target = rule.scope === CommissionScope.Venue ? { venue_id: rule.venue_id } : { organization_id: rule.organization_id }
  const stale = apiErrorCode(save.error ?? remove.error) === 'VERSION_CONFLICT'
  return (
    <li className="commission-card">
      <div className="payment-review-head">
        <strong>{name}</strong>
        <span className="venue-badge">{t(commissionScopeKeys[rule.scope])}</span>
      </div>
      {editing
        ? <CommissionTermsForm idPrefix={`commission-${rule.id}`} initial={rule} submitLabel={t('commission.save')} pending={save.isPending} error={save.error}
            onReload={stale ? () => { setEditing(false); onReload() } : undefined} onCancel={() => setEditing(false)}
            onSubmit={(terms, note) => save.mutate({ ...terms, ...target, scope: rule.scope, note, version: rule.version })} />
        : <>
          <RuleSummary rule={rule} />
          {remove.isError && <ScheduleError error={remove.error} onReload={stale ? onReload : undefined} />}
          <div className="court-actions">
            <button className="secondary-button" type="button" disabled={remove.isPending} onClick={() => { save.reset(); setEditing(true) }}>{t('commission.edit')}</button>
            <button className="text-button" type="button" disabled={remove.isPending}
              onClick={() => { if (window.confirm(t('commission.confirmRemove', { name }))) remove.mutate() }}>{t('commission.remove')}</button>
          </div>
        </>}
    </li>
  )
}

function NewOverride({ organizations, venues, existing, targetsError }: { organizations: Target[]; venues: Target[]; existing: CommissionRule[]; targetsError: boolean }) {
  const { t } = useI18n()
  const [scope, setScope] = useState<OverrideScope>(CommissionScope.Organization)
  const [targetId, setTargetId] = useState('')
  const [formKey, setFormKey] = useState(0)
  const save = useSaveRule(() => { setTargetId(''); setFormKey((value) => value + 1) })
  const taken = new Set(existing.filter((rule) => rule.scope === scope).map((rule) => scope === CommissionScope.Venue ? rule.venue_id : rule.organization_id))
  const options = (scope === CommissionScope.Venue ? venues : organizations).filter((item) => !taken.has(item.id))

  const submit = (terms: CommissionTerms, note: string) => {
    if (!targetId) return
    const target = scope === CommissionScope.Venue ? { venue_id: targetId } : { organization_id: targetId }
    save.mutate({ ...terms, ...target, scope, note, version: 0 })
  }

  return (
    <div className="commission-card">
      <h3>{t('commission.add')}</h3>
      <div className="commission-fields">
        <div>
          <label className="field-label" htmlFor="commission-scope">{t('commission.scope')}</label>
          <select id="commission-scope" value={scope} disabled={save.isPending} onChange={(event) => { setScope(event.target.value as OverrideScope); setTargetId(''); save.reset() }}>
            <option value={CommissionScope.Organization}>{t('commission.scope.organization')}</option>
            <option value={CommissionScope.Venue}>{t('commission.scope.venue')}</option>
          </select>
        </div>
        <div>
          <label className="field-label" htmlFor="commission-target">{t(scope === CommissionScope.Venue ? 'commission.targetVenue' : 'commission.targetOrganization')}</label>
          <select id="commission-target" value={targetId} disabled={save.isPending} onChange={(event) => setTargetId(event.target.value)}>
            <option value="">{t('commission.chooseTarget')}</option>
            {options.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
          </select>
        </div>
      </div>
      {targetsError && <p className="form-error" role="alert">{t('commission.targetsError')}</p>}
      {!targetId && <p className="panel-muted">{t('commission.chooseTargetHint')}</p>}
      {targetId && <CommissionTermsForm key={`${formKey}-${scope}-${targetId}`} idPrefix="commission-new" submitLabel={t('commission.create')}
        pending={save.isPending} error={save.error} onSubmit={submit} />}
      {save.isSuccess && !targetId && <p className="form-success" role="status">{t('commission.saved')}</p>}
    </div>
  )
}

function CommissionPreviewPanel({ venues }: { venues: Target[] }) {
  const { t, language } = useI18n()
  const [venueId, setVenueId] = useState('')
  const [amount, setAmount] = useState('200000')
  const value = Number(amount.replace(/[.\s,]/g, ''))
  const valid = Number.isInteger(value) && value >= 0 && value <= 1_000_000_000
  const preview = useMutation({
    mutationFn: () => {
      const venue = venues.find((item) => item.id === venueId)
      return commissionApi.preview({ venue_id: venue?.id, organization_id: venue?.organizationId, amount_vnd: value })
    }
  })
  return (
    <div className="commission-card">
      <h3>{t('commission.preview')}</h3>
      <form className="commission-fields" onSubmit={(event) => { event.preventDefault(); if (valid) preview.mutate() }}>
        <div>
          <label className="field-label" htmlFor="commission-preview-venue">{t('commission.targetVenue')}</label>
          <select id="commission-preview-venue" value={venueId} onChange={(event) => { setVenueId(event.target.value); preview.reset() }}>
            <option value="">{t('commission.anyVenue')}</option>
            {venues.map((item) => <option key={item.id} value={item.id}>{item.name}</option>)}
          </select>
        </div>
        <div>
          <label className="field-label" htmlFor="commission-preview-amount">{t('commission.amount')}</label>
          <input id="commission-preview-amount" inputMode="numeric" value={amount} aria-invalid={!valid || undefined}
            onChange={(event) => { setAmount(event.target.value); preview.reset() }} />
        </div>
        <div className="commission-submit">
          <button className="secondary-button" type="submit" disabled={!valid || preview.isPending}>{preview.isPending ? t('portal.loading') : t('commission.calculate')}</button>
        </div>
      </form>
      {preview.isError && <ScheduleError error={preview.error} />}
      {preview.data && <p role="status">{t('commission.previewResult', {
        scope: t(commissionScopeKeys[preview.data.rule.scope]),
        fee: formatVND(preview.data.platform_fee_vnd, language),
        receivable: formatVND(preview.data.venue_receivable_vnd, language)
      })}</p>}
    </div>
  )
}
