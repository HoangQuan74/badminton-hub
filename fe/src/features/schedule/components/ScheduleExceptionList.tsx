import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Trash2 } from 'lucide-react'
import { useI18n } from '@/lib/use-i18n'
import { scheduleApi } from '../schedule.api'
import type { VenueSchedule } from '../schedule.types'
import { isRange, venueToday } from '../schedule.utils'
import { ScheduleError } from './ScheduleError'
import { TimeSelect } from './TimeSelect'

interface ScheduleExceptionListProps {
  venueId: string
  schedule: VenueSchedule
  canEdit: boolean
}

const emptyForm = { date: '', isClosed: true, opens: '08:00', closes: '20:00', reason: '' }

export function ScheduleExceptionList({ venueId, schedule, canEdit }: ScheduleExceptionListProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const [form, setForm] = useState(emptyForm)
  const today = venueToday(schedule.timezone)
  const invalidRange = !form.isClosed && !isRange(form.opens, form.closes)
  const refresh = () => queryClient.invalidateQueries({ queryKey: ['venue-hours', venueId] })

  const create = useMutation({
    mutationFn: () => scheduleApi.createException(venueId, {
      date: form.date,
      is_closed: form.isClosed,
      reason: form.reason.trim(),
      ...(form.isClosed ? {} : { opens: form.opens, closes: form.closes })
    }),
    onSuccess: async () => { setForm(emptyForm); await refresh() }
  })
  const remove = useMutation({ mutationFn: scheduleApi.deleteException, onSuccess: refresh })

  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (form.date && !invalidRange) create.mutate()
  }

  return (
    <div>
      {canEdit && <form className="resource-form" onSubmit={submit}>
        <fieldset disabled={create.isPending}>
          <legend>{t('schedule.exception.add')}</legend>
          <label><span>{t('schedule.date')}</span><input type="date" required min={today} value={form.date} onChange={(event) => setForm({ ...form, date: event.target.value })} /></label>
          <label><span>{t('schedule.exception.reason')}</span><input maxLength={200} value={form.reason} onChange={(event) => setForm({ ...form, reason: event.target.value })} /></label>
          <label className="hours-toggle"><input type="checkbox" checked={form.isClosed} onChange={(event) => setForm({ ...form, isClosed: event.target.checked })} /><span>{t('schedule.exception.closedAllDay')}</span></label>
          {!form.isClosed && <span className="hours-range">
            <TimeSelect label={t('schedule.opens')} value={form.opens} onChange={(value) => setForm({ ...form, opens: value })} />
            <span aria-hidden="true">–</span>
            <TimeSelect label={t('schedule.closes')} value={form.closes} allowMidnightEnd onChange={(value) => setForm({ ...form, closes: value })} />
          </span>}
          {invalidRange && <p className="form-error" role="alert">{t('schedule.hours.invalidRange')}</p>}
          <div className="resource-actions"><button className="primary-button" type="submit" disabled={!form.date || invalidRange}>{create.isPending ? t('crud.busy') : t('schedule.exception.add')}</button></div>
        </fieldset>
        {create.isError && <ScheduleError error={create.error} onRetry={() => create.mutate()} />}
      </form>}

      {schedule.exceptions.length === 0 && <p className="panel-muted">{t('schedule.exception.empty')}</p>}
      <ul className="resource-list">
        {schedule.exceptions.map((exception) => (
          <li key={exception.id}>
            <div>
              <strong>{exception.date}</strong>
              <p>{exception.is_closed ? t('schedule.closed') : `${exception.opens} – ${exception.closes}`}{exception.reason && ` · ${exception.reason}`}</p>
            </div>
            {canEdit && <button className="icon-button bordered" type="button" disabled={remove.isPending} aria-label={t('schedule.exception.delete')}
              onClick={() => { if (window.confirm(t('schedule.exception.deleteConfirm', { date: exception.date }))) remove.mutate(exception.id) }}>
              <Trash2 size={16} />
            </button>}
          </li>
        ))}
      </ul>
      {remove.isError && <ScheduleError error={remove.error} onRetry={() => void refresh()} />}
    </div>
  )
}
