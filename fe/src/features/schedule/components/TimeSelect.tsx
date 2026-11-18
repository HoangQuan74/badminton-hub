import { TIME_OPTIONS } from '../schedule.utils'

interface TimeSelectProps {
  id?: string
  label: string
  value: string
  onChange: (value: string) => void
  /** Closing times may be "24:00"; opening times may not. */
  allowMidnightEnd?: boolean
  disabled?: boolean
}

export function TimeSelect({ id, label, value, onChange, allowMidnightEnd = false, disabled }: TimeSelectProps) {
  const options = allowMidnightEnd ? TIME_OPTIONS.slice(1) : TIME_OPTIONS.slice(0, -1)
  return (
    <select id={id} aria-label={label} value={value} disabled={disabled} onChange={(event) => onChange(event.target.value)}>
      {options.map((option) => <option key={option} value={option}>{option}</option>)}
    </select>
  )
}
