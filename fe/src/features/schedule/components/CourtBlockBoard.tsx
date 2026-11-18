import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import type { Court } from '@/features/catalog/catalog.api'
import type { TranslationKey } from '@/lib/i18n'
import { useI18n } from '@/lib/use-i18n'
import { courtBlockApi } from '../schedule.api'
import { BlockReason, type CourtBlockPayload } from '../schedule.types'
import { apiConflicts, apiErrorCode, formatVenueTime, isRange, newIdempotencyKey } from '../schedule.utils'
import { ScheduleError } from './ScheduleError'
import { TimeSelect } from './TimeSelect'

const reasonKeys: Record<BlockReason, TranslationKey> = {
  MAINTENANCE: 'schedule.block.reason.MAINTENANCE',
  PRIVATE_USE: 'schedule.block.reason.PRIVATE_USE',
  OTHER: 'schedule.block.reason.OTHER'
}

interface CourtBlockBoardProps {
  venueId: string
  timezone: string
  courts: Court[]
  date: string
  onDateChange: (date: string) => void
}

export function CourtBlockBoard({ venueId, timezone, courts, date, onDateChange }: CourtBlockBoardProps) {
  const { t, language } = useI18n()
  const queryClient = useQueryClient()
  const blocks = useQuery({ queryKey: ['court-blocks', venueId, date], queryFn: () => courtBlockApi.list(venueId, date) })
  const [form, setForm] = useState<Omit<CourtBlockPayload, 'date'> & { courtId: string }>({ courtId: '', start: '08:00', end: '10:00', reason: BlockReason.Maintenance, note: '' })
  // One key per distinct request: retries of the same body reuse it, any edit gets a new one.
  const [idempotencyKey, setIdempotencyKey] = useState(newIdempotencyKey)
  const courtId = courts.some((court) => court.id === form.courtId) ? form.courtId : courts[0]?.id ?? ''
  const invalidRange = !isRange(form.start, form.end)
  const refresh = () => queryClient.invalidateQueries({ queryKey: ['court-blocks', venueId] })

  const edit = (change: Partial<typeof form>) => {
    setForm((current) => ({ ...current, ...change }))
    setIdempotencyKey(newIdempotencyKey())
  }
  const create = useMutation({
    mutationFn: () => courtBlockApi.create(courtId, { date, start: form.start, end: form.end, reason: form.reason, note: form.note.trim() }, idempotencyKey),
    onSuccess: async () => {
      setForm((current) => ({ ...current, note: '' }))
      setIdempotencyKey(newIdempotencyKey())
      await refresh()
    }
  })
  const release = useMutation({ mutationFn: courtBlockApi.release, onSuccess: refresh })

  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (courtId && !invalidRange) create.mutate()
  }
  const conflicts = apiConflicts(create.error)
  const courtName = (id: string) => courts.find((court) => court.id === id)?.name ?? id

  return (
    <div>
      <label className="field-label" htmlFor="block-date">{t('schedule.date')}</label>
      <input id="block-date" className="date-input" type="date" value={date} onChange={(event) => { onDateChange(event.target.value); setIdempotencyKey(newIdempotencyKey()) }} />

      {courts.length === 0 ? <p className="panel-muted">{t('schedule.quote.noCourts')}</p> : <form className="resource-form" onSubmit={submit}>
        <fieldset disabled={create.isPending}>
          <legend>{t('schedule.block.add')}</legend>
          <label><span>{t('schedule.pricing.court')}</span><select value={courtId} onChange={(event) => edit({ courtId: event.target.value })}>{courts.map((court) => <option key={court.id} value={court.id}>{court.name}</option>)}</select></label>
          <label><span>{t('schedule.block.reason')}</span><select value={form.reason} onChange={(event) => edit({ reason: event.target.value as BlockReason })}>
            {Object.values(BlockReason).map((reason) => <option key={reason} value={reason}>{t(reasonKeys[reason])}</option>)}
          </select></label>
          <span className="hours-range">
            <TimeSelect label={t('schedule.pricing.start')} value={form.start} onChange={(value) => edit({ start: value })} />
            <span aria-hidden="true">–</span>
            <TimeSelect label={t('schedule.pricing.end')} value={form.end} allowMidnightEnd onChange={(value) => edit({ end: value })} />
          </span>
          <label><span>{t('schedule.block.note')}</span><input maxLength={500} value={form.note} onChange={(event) => edit({ note: event.target.value })} /></label>
          {invalidRange && <p className="form-error" role="alert">{t('schedule.hours.invalidRange')}</p>}
          <div className="resource-actions"><button className="primary-button" type="submit" disabled={invalidRange}>{create.isPending ? t('crud.busy') : t('schedule.block.add')}</button></div>
        </fieldset>
        {create.isError && <ScheduleError error={create.error} onRetry={() => create.mutate()} />}
        {apiErrorCode(create.error) === 'COURT_TIME_UNAVAILABLE' && conflicts.length > 0 && <ul className="conflict-list">
          {conflicts.map((conflict) => <li key={conflict.starts_at}>{t(conflict.kind === 'BOOKING' ? 'schedule.block.conflictBooking' : 'schedule.block.conflictBlock')}: {formatVenueTime(conflict.starts_at, timezone, language)} – {formatVenueTime(conflict.ends_at, timezone, language)}</li>)}
        </ul>}
      </form>}

      {blocks.isPending && <p className="panel-muted" role="status">{t('portal.loading')}</p>}
      {blocks.isError && <ScheduleError error={blocks.error} onRetry={() => void blocks.refetch()} />}
      {blocks.isSuccess && blocks.data.length === 0 && <p className="panel-muted">{t('schedule.block.empty')}</p>}
      <ul className="resource-list">
        {blocks.data?.map((block) => (
          <li key={block.id} className={block.active ? '' : 'released'}>
            <div>
              <strong>{courtName(block.court_id)} · {block.start} – {block.end}</strong>
              <p>{t(reasonKeys[block.reason])}{block.note && ` · ${block.note}`}{!block.active && ` · ${t('schedule.block.released')}`}</p>
            </div>
            {block.active && <button className="text-button" type="button" disabled={release.isPending}
              onClick={() => { if (window.confirm(t('schedule.block.releaseConfirm', { court: courtName(block.court_id), start: block.start, end: block.end }))) release.mutate(block.id) }}>
              {t('schedule.block.release')}
            </button>}
          </li>
        ))}
      </ul>
      {release.isError && <ScheduleError error={release.error} onRetry={() => void refresh()} />}
    </div>
  )
}
