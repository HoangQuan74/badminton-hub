import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { useI18n } from '@/lib/use-i18n'
import { scheduleApi } from '../schedule.api'
import type { OperatingDay, VenueSchedule } from '../schedule.types'
import { dayKeys, isRange, WEEK_ORDER } from '../schedule.utils'
import { ScheduleError } from './ScheduleError'
import { TimeSelect } from './TimeSelect'

interface DayDraft { open: boolean; opens: string; closes: string }

function toDraft(schedule: VenueSchedule): Record<number, DayDraft> {
  const draft: Record<number, DayDraft> = {}
  for (const day of WEEK_ORDER) {
    const current = schedule.days.find((item) => item.day_of_week === day)
    draft[day] = current ? { open: true, opens: current.opens, closes: current.closes } : { open: false, opens: '06:00', closes: '22:00' }
  }
  return draft
}

interface WeeklyHoursEditorProps {
  venueId: string
  schedule: VenueSchedule
  canEdit: boolean
  onReload: () => void
}

/** Keyed by schedule version in the parent so a reload resets the draft. */
export function WeeklyHoursEditor({ venueId, schedule, canEdit, onReload }: WeeklyHoursEditorProps) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const [draft, setDraft] = useState(() => toDraft(schedule))
  const [dirty, setDirty] = useState(false)
  const invalidDays = WEEK_ORDER.filter((day) => draft[day].open && !isRange(draft[day].opens, draft[day].closes))

  const save = useMutation({
    mutationFn: () => {
      const days: OperatingDay[] = WEEK_ORDER.filter((day) => draft[day].open).map((day) => ({ day_of_week: day, opens: draft[day].opens, closes: draft[day].closes }))
      return scheduleApi.replaceHours(venueId, schedule.version, days)
    },
    onSuccess: (saved) => {
      setDirty(false)
      queryClient.setQueryData(['venue-hours', venueId], saved)
      void queryClient.invalidateQueries({ queryKey: ['venue-pricing', venueId] })
    }
  })

  const update = (day: number, change: Partial<DayDraft>) => {
    setDraft((current) => ({ ...current, [day]: { ...current[day], ...change } }))
    setDirty(true)
  }
  const copyMondayToAll = () => {
    setDraft((current) => Object.fromEntries(WEEK_ORDER.map((day) => [day, { ...current[1] }])))
    setDirty(true)
  }
  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (invalidDays.length === 0) save.mutate()
  }

  return (
    <form className="schedule-form" onSubmit={submit}>
      {schedule.days.length === 0 && <p className="portal-notice warning" role="status">{t('schedule.hours.empty')}</p>}
      <fieldset disabled={!canEdit || save.isPending}>
        <legend className="sr-only">{t('schedule.tab.hours')}</legend>
        <div className="hours-grid">
          {WEEK_ORDER.map((day) => (
            <div className={`hours-row${invalidDays.includes(day) ? ' invalid' : ''}`} key={day}>
              <label className="hours-toggle">
                <input type="checkbox" checked={draft[day].open} onChange={(event) => update(day, { open: event.target.checked })} />
                <span>{t(dayKeys[day])}</span>
              </label>
              {draft[day].open ? <span className="hours-range">
                <TimeSelect label={t('schedule.opens')} value={draft[day].opens} onChange={(value) => update(day, { opens: value })} />
                <span aria-hidden="true">–</span>
                <TimeSelect label={t('schedule.closes')} value={draft[day].closes} allowMidnightEnd onChange={(value) => update(day, { closes: value })} />
              </span> : <span className="panel-muted">{t('schedule.closed')}</span>}
            </div>
          ))}
        </div>
        {invalidDays.length > 0 && <p className="form-error" role="alert">{t('schedule.hours.invalidRange')}</p>}
        {canEdit && <div className="resource-actions">
          <button className="secondary-button" type="button" onClick={copyMondayToAll}>{t('schedule.hours.copyMonday')}</button>
          <button className="primary-button" type="submit" disabled={!dirty || invalidDays.length > 0}>{save.isPending ? t('crud.busy') : t('crud.save')}</button>
        </div>}
      </fieldset>
      {!canEdit && <p className="panel-muted">{t('schedule.readOnly')}</p>}
      {save.isSuccess && !dirty && <p className="form-success" role="status">{t('schedule.saved')}</p>}
      {save.isError && <ScheduleError error={save.error} onRetry={() => save.mutate()} onReload={onReload} />}
    </form>
  )
}
