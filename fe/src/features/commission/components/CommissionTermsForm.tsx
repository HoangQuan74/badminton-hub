import { useState, type FormEvent } from 'react'
import { ScheduleError } from '@/features/schedule/components/ScheduleError'
import { formatVND } from '@/features/schedule/schedule.utils'
import { useI18n } from '@/lib/use-i18n'
import type { CommissionTerms } from '../commission.types'
import { bpsToPercent, estimateFee, percentToBps } from '../commission.utils'

const MAX_AMOUNT = 100_000_000
const EXAMPLE_AMOUNT = 200_000

interface CommissionTermsFormProps {
  idPrefix: string
  initial?: CommissionTerms & { note?: string }
  submitLabel: string
  pending: boolean
  error: unknown
  onSubmit: (terms: CommissionTerms, note: string) => void
  onCancel?: () => void
  onReload?: () => void
}

function parseAmount(value: string) {
  const digits = value.replace(/[.\s,]/g, '')
  if (!/^\d+$/.test(digits)) return Number.NaN
  const amount = Number(digits)
  return amount <= MAX_AMOUNT ? amount : Number.NaN
}

/** Rate, flat fee, floor and cap of one rule, with a live example. */
export function CommissionTermsForm({ idPrefix, initial, submitLabel, pending, error, onSubmit, onCancel, onReload }: CommissionTermsFormProps) {
  const { t, language } = useI18n()
  const [form, setForm] = useState({
    rate: initial ? bpsToPercent(initial.rate_bps) : '',
    fixed: String(initial?.fixed_fee_vnd ?? 0),
    min: String(initial?.min_fee_vnd ?? 0),
    max: initial?.max_fee_vnd == null ? '' : String(initial.max_fee_vnd),
    note: initial?.note ?? ''
  })
  const rate = percentToBps(form.rate)
  const fixed = parseAmount(form.fixed || '0')
  const min = parseAmount(form.min || '0')
  const max = form.max.trim() === '' ? null : parseAmount(form.max)
  const invalid = Number.isNaN(rate) || Number.isNaN(fixed) || Number.isNaN(min) || (max !== null && (Number.isNaN(max) || max < min))
  const terms: CommissionTerms = { rate_bps: rate, fixed_fee_vnd: fixed, min_fee_vnd: min, max_fee_vnd: max }
  const exampleFee = invalid ? 0 : estimateFee(terms, EXAMPLE_AMOUNT)

  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (!invalid && !pending) onSubmit(terms, form.note.trim())
  }
  const field = (key: keyof typeof form, label: string, extra: { inputMode?: 'decimal' | 'numeric'; placeholder?: string; invalid?: boolean } = {}) => (
    <div>
      <label className="field-label" htmlFor={`${idPrefix}-${key}`}>{label}</label>
      <input id={`${idPrefix}-${key}`} value={form[key]} disabled={pending} inputMode={extra.inputMode} placeholder={extra.placeholder}
        aria-invalid={extra.invalid || undefined} onChange={(event) => setForm({ ...form, [key]: event.target.value })} />
    </div>
  )

  return (
    <form className="schedule-form commission-form" onSubmit={submit}>
      <div className="commission-fields">
        {field('rate', t('commission.rate'), { inputMode: 'decimal', placeholder: '5', invalid: form.rate !== '' && Number.isNaN(rate) })}
        {field('fixed', t('commission.fixed'), { inputMode: 'numeric', invalid: Number.isNaN(fixed) })}
        {field('min', t('commission.minLabel'), { inputMode: 'numeric', invalid: Number.isNaN(min) })}
        {field('max', t('commission.maxLabel'), { inputMode: 'numeric', placeholder: t('commission.noCap'), invalid: max !== null && (Number.isNaN(max) || max < min) })}
      </div>
      <label className="field-label" htmlFor={`${idPrefix}-note`}>{t('commission.note')}</label>
      <input id={`${idPrefix}-note`} value={form.note} maxLength={500} disabled={pending} onChange={(event) => setForm({ ...form, note: event.target.value })} />
      <p className="panel-muted" role="status">
        {invalid ? t('commission.invalid') : t('commission.example', {
          amount: formatVND(EXAMPLE_AMOUNT, language), fee: formatVND(exampleFee, language), receivable: formatVND(EXAMPLE_AMOUNT - exampleFee, language)
        })}
      </p>
      {Boolean(error) && <ScheduleError error={error} onReload={onReload} />}
      <div className="court-actions">
        <button className="primary-button" type="submit" disabled={invalid || pending}>{pending ? t('portal.loading') : submitLabel}</button>
        {onCancel && <button className="text-button" type="button" disabled={pending} onClick={onCancel}>{t('commission.cancel')}</button>}
      </div>
    </form>
  )
}
