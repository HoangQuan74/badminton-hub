import { useEffect, useId, useState } from 'react'
import { useI18n } from '@/lib/use-i18n'
import { isPaymentImage, PAYMENT_IMAGE_TYPES } from '../payment.api'

interface ImagePickerProps {
  label: string
  file: File | null
  onChange: (file: File | null) => void
  disabled?: boolean
}

/** File input with a local preview; rejects non-images and files over 5 MiB before upload. */
export function ImagePicker({ label, file, onChange, disabled }: ImagePickerProps) {
  const { t } = useI18n()
  const id = useId()
  const [invalid, setInvalid] = useState(false)
  const [preview, setPreview] = useState<string>()

  useEffect(() => {
    if (!file) { setPreview(undefined); return }
    const objectUrl = URL.createObjectURL(file)
    setPreview(objectUrl)
    return () => URL.revokeObjectURL(objectUrl)
  }, [file])

  return (
    <div className="image-picker">
      <label className="field-label" htmlFor={id}>{label}</label>
      <input id={id} type="file" accept={PAYMENT_IMAGE_TYPES.join(',')} disabled={disabled}
        aria-describedby={`${id}-hint`}
        onChange={(event) => {
          const next = event.target.files?.[0] ?? null
          const ok = !next || isPaymentImage(next)
          setInvalid(!ok)
          onChange(ok ? next : null)
        }} />
      <p id={`${id}-hint`} className={invalid ? 'field-error' : 'panel-muted'}>{t(invalid ? 'payment.image.invalid' : 'payment.image.hint')}</p>
      {preview && <img className="payment-image" src={preview} alt={t('payment.image.preview')} />}
    </div>
  )
}
