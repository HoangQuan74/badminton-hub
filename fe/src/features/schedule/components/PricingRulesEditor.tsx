import { useEffect, useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Plus, Trash2 } from 'lucide-react'
import type { Court } from '@/features/catalog/catalog.api'
import { useI18n } from '@/lib/use-i18n'
import { pricingApi } from '../schedule.api'
import { DayType, type PricingRule, type PricingRules } from '../schedule.types'
import { formatVND, isRange, venueToday } from '../schedule.utils'
import { ScheduleError } from './ScheduleError'
import { TimeSelect } from './TimeSelect'

interface PricingRulesEditorProps {
  venueId: string
  timezone: string
  pricing: PricingRules
  courts: Court[]
  canEdit: boolean
  onReload: () => void
}

const newRule = (): PricingRule => ({ court_id: null, day_type: DayType.Weekday, start: '06:00', end: '22:00', price_per_hour_vnd: 100_000, priority: 0 })

function validRule(rule: PricingRule) {
  return isRange(rule.start, rule.end) && Number.isInteger(rule.price_per_hour_vnd) && rule.price_per_hour_vnd > 0 &&
    rule.price_per_hour_vnd <= 100_000_000 && Number.isInteger(rule.priority) && rule.priority >= 0 && rule.priority <= 100
}

/** Keyed by pricing version in the parent so a reload resets the draft. */
export function PricingRulesEditor({ venueId, timezone, pricing, courts, canEdit, onReload }: PricingRulesEditorProps) {
  const { t, language } = useI18n()
  const queryClient = useQueryClient()
  const [rules, setRules] = useState<PricingRule[]>(pricing.rules)
  const [dirty, setDirty] = useState(false)
  const invalid = rules.some((rule) => !validRule(rule))
  const courtName = (id: string | null) => (id ? courts.find((court) => court.id === id)?.name ?? id : t('schedule.pricing.allCourts'))

  useEffect(() => {
    if (!dirty) return
    const warn = (event: BeforeUnloadEvent) => { event.preventDefault() }
    window.addEventListener('beforeunload', warn)
    return () => window.removeEventListener('beforeunload', warn)
  }, [dirty])

  const save = useMutation({
    mutationFn: () => pricingApi.replaceRules(venueId, pricing.version, rules),
    onSuccess: (saved) => { setDirty(false); queryClient.setQueryData(['venue-pricing', venueId], saved) }
  })
  const update = (index: number, change: Partial<PricingRule>) => {
    setRules((current) => current.map((rule, position) => (position === index ? { ...rule, ...change } : rule)))
    setDirty(true)
  }
  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (!invalid) save.mutate()
  }

  return (
    <div>
      {pricing.uncovered.length > 0 && <div className="portal-notice warning" role="status">
        <div>
          <strong>{t('schedule.pricing.uncovered')}</strong>
          <ul className="uncovered-list">
            {pricing.uncovered.map((range) => <li key={`${range.court_id}-${range.day_type}-${range.start}`}>
              {courtName(range.court_id)} · {t(range.day_type === DayType.Weekday ? 'schedule.pricing.weekday' : 'schedule.pricing.weekend')} · {range.start} – {range.end}
            </li>)}
          </ul>
        </div>
      </div>}

      <form onSubmit={submit}>
        <fieldset className="pricing-fieldset" disabled={!canEdit || save.isPending}>
          <legend className="sr-only">{t('schedule.tab.pricing')}</legend>
          <div className="pricing-table" role="table" aria-label={t('schedule.tab.pricing')}>
            <div className="pricing-row pricing-head" role="row">
              <span role="columnheader">{t('schedule.pricing.court')}</span>
              <span role="columnheader">{t('schedule.pricing.dayType')}</span>
              <span role="columnheader">{t('schedule.pricing.time')}</span>
              <span role="columnheader">{t('schedule.pricing.price')}</span>
              <span role="columnheader">{t('schedule.pricing.priority')}</span>
              <span />
            </div>
            {rules.length === 0 && <p className="panel-muted">{t('schedule.pricing.empty')}</p>}
            {rules.map((rule, index) => (
              <div className={`pricing-row${validRule(rule) ? '' : ' invalid'}`} role="row" key={index}>
                <select aria-label={t('schedule.pricing.court')} value={rule.court_id ?? ''} onChange={(event) => update(index, { court_id: event.target.value || null })}>
                  <option value="">{t('schedule.pricing.allCourts')}</option>
                  {courts.map((court) => <option key={court.id} value={court.id}>{court.name}</option>)}
                </select>
                <select aria-label={t('schedule.pricing.dayType')} value={rule.day_type} onChange={(event) => update(index, { day_type: event.target.value as DayType })}>
                  <option value={DayType.Weekday}>{t('schedule.pricing.weekday')}</option>
                  <option value={DayType.Weekend}>{t('schedule.pricing.weekend')}</option>
                </select>
                <span className="hours-range">
                  <TimeSelect label={t('schedule.pricing.start')} value={rule.start} onChange={(value) => update(index, { start: value })} />
                  <span aria-hidden="true">–</span>
                  <TimeSelect label={t('schedule.pricing.end')} value={rule.end} allowMidnightEnd onChange={(value) => update(index, { end: value })} />
                </span>
                <input aria-label={t('schedule.pricing.price')} type="number" min={1000} step={1000} max={100_000_000} value={rule.price_per_hour_vnd}
                  onChange={(event) => update(index, { price_per_hour_vnd: Number(event.target.value) })} />
                <input aria-label={t('schedule.pricing.priority')} type="number" min={0} max={100} value={rule.priority}
                  onChange={(event) => update(index, { priority: Number(event.target.value) })} />
                {canEdit ? <button className="icon-button bordered" type="button" aria-label={t('schedule.pricing.remove')}
                  onClick={() => { setRules((current) => current.filter((_, position) => position !== index)); setDirty(true) }}><Trash2 size={16} /></button> : <span />}
              </div>
            ))}
          </div>
          <p className="panel-muted">{t('schedule.pricing.help')}</p>
          {invalid && <p className="form-error" role="alert">{t('schedule.pricing.invalid')}</p>}
          {canEdit && <div className="resource-actions">
            <button className="secondary-button" type="button" disabled={rules.length >= 200} onClick={() => { setRules((current) => [...current, newRule()]); setDirty(true) }}><Plus size={16} /> {t('schedule.pricing.add')}</button>
            <button className="primary-button" type="submit" disabled={!dirty || invalid}>{save.isPending ? t('crud.busy') : t('crud.save')}</button>
          </div>}
        </fieldset>
        {!canEdit && <p className="panel-muted">{t('schedule.readOnly')}</p>}
        {save.isSuccess && !dirty && <p className="form-success" role="status">{t('schedule.saved')}</p>}
        {save.isError && <ScheduleError error={save.error} onRetry={() => save.mutate()} onReload={onReload} />}
      </form>

      <PriceQuotePreview venueId={venueId} timezone={timezone} courts={courts} formatPrice={(value) => formatVND(value, language)} disabled={dirty} />
    </div>
  )
}

interface PriceQuotePreviewProps {
  venueId: string
  timezone: string
  courts: Court[]
  formatPrice: (value: number) => string
  /** Quotes use saved rules, so previews wait for pending edits to be saved. */
  disabled: boolean
}

function PriceQuotePreview({ venueId, timezone, courts, formatPrice, disabled }: PriceQuotePreviewProps) {
  const { t } = useI18n()
  const [form, setForm] = useState({ courtId: courts[0]?.id ?? '', date: venueToday(timezone), start: '17:00', end: '18:00' })
  const quote = useMutation({ mutationFn: () => pricingApi.quote(venueId, { court_id: form.courtId, date: form.date, start: form.start, end: form.end }) })
  const courtId = courts.some((court) => court.id === form.courtId) ? form.courtId : courts[0]?.id ?? ''

  if (courts.length === 0) return <p className="panel-muted">{t('schedule.quote.noCourts')}</p>
  return (
    <form className="resource-form quote-form" onSubmit={(event) => { event.preventDefault(); if (courtId !== form.courtId) setForm({ ...form, courtId }); quote.mutate() }}>
      <fieldset disabled={disabled || quote.isPending}>
        <legend>{t('schedule.quote.title')}</legend>
        <label><span>{t('schedule.pricing.court')}</span><select value={courtId} onChange={(event) => setForm({ ...form, courtId: event.target.value })}>{courts.map((court) => <option key={court.id} value={court.id}>{court.name}</option>)}</select></label>
        <label><span>{t('schedule.date')}</span><input type="date" required value={form.date} onChange={(event) => setForm({ ...form, date: event.target.value })} /></label>
        <span className="hours-range">
          <TimeSelect label={t('schedule.pricing.start')} value={form.start} onChange={(value) => setForm({ ...form, start: value })} />
          <span aria-hidden="true">–</span>
          <TimeSelect label={t('schedule.pricing.end')} value={form.end} allowMidnightEnd onChange={(value) => setForm({ ...form, end: value })} />
        </span>
        <div className="resource-actions"><button className="secondary-button" type="submit">{quote.isPending ? t('crud.busy') : t('schedule.quote.run')}</button></div>
      </fieldset>
      {disabled && <p className="panel-muted">{t('schedule.quote.saveFirst')}</p>}
      {quote.isError && <ScheduleError error={quote.error} />}
      {quote.data && !quote.isPending && <div className="quote-result" role="status">
        <strong>{t('schedule.quote.total')}: {formatPrice(quote.data.total_vnd)}</strong>
        <ul>{quote.data.lines.map((line) => <li key={`${line.rule_id}-${line.start}`}>{line.start} – {line.end}: {formatPrice(line.price_per_hour_vnd)}/h → {formatPrice(line.amount_vnd)}</li>)}</ul>
      </div>}
    </form>
  )
}
