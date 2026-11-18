import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ScheduleError } from '@/features/schedule/components/ScheduleError'
import { apiErrorCode } from '@/features/schedule/schedule.utils'
import { useI18n } from '@/lib/use-i18n'
import { paymentApi, paymentFileUrl } from '../payment.api'
import type { PaymentAccountResponse } from '../payment.types'
import { AuthImage } from './AuthImage'
import { ImagePicker } from './ImagePicker'

const ACCOUNT_NUMBER = /^[0-9A-Za-z]{4,30}$/

interface PaymentAccountEditorProps {
  venueId: string
  /** Only the venue owner changes where customers send money. */
  canEdit: boolean
}

export function PaymentAccountEditor({ venueId, canEdit }: PaymentAccountEditorProps) {
  const { t } = useI18n()
  const account = useQuery({ queryKey: ['payment-account', venueId], queryFn: () => paymentApi.getAccount(venueId) })
  if (account.isPending) return <p className="panel-muted" role="status">{t('portal.loading')}</p>
  if (account.isError) return <ScheduleError error={account.error} onRetry={() => void account.refetch()} />
  return <AccountForm key={account.data.account.version} venueId={venueId} data={account.data} canEdit={canEdit} onReload={() => void account.refetch()} />
}

function AccountForm({ venueId, data, canEdit, onReload }: { venueId: string; data: PaymentAccountResponse; canEdit: boolean; onReload: () => void }) {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const [form, setForm] = useState({ bank_name: data.account.bank_name, account_number: data.account.account_number, account_name: data.account.account_name })
  const [qr, setQR] = useState<File | null>(null)
  const saved = (value: PaymentAccountResponse) => queryClient.setQueryData(['payment-account', venueId], value)

  const save = useMutation({ mutationFn: () => paymentApi.saveAccount(venueId, { ...form, version: data.account.version }), onSuccess: saved })
  const upload = useMutation({ mutationFn: () => paymentApi.uploadQR(venueId, qr!), onSuccess: (value) => { setQR(null); saved(value) } })

  const number = form.account_number.replace(/\s+/g, '')
  const invalid = !form.bank_name.trim() || !form.account_name.trim() || !ACCOUNT_NUMBER.test(number)
  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (!invalid) save.mutate()
  }

  return (
    <div className="payment-account">
      <p className="panel-muted">{t(canEdit ? 'payment.account.intro' : 'payment.account.ownerOnly')}</p>
      {!data.configured && <div className="portal-notice warning" role="status">{t('payment.account.missing')}</div>}
      <form className="schedule-form" onSubmit={submit}>
        <label className="field-label" htmlFor="pay-bank">{t('payment.bank')}</label>
        <input id="pay-bank" value={form.bank_name} maxLength={100} disabled={!canEdit || save.isPending} placeholder="Vietcombank"
          onChange={(event) => setForm({ ...form, bank_name: event.target.value })} />
        <label className="field-label" htmlFor="pay-number">{t('payment.accountNumber')}</label>
        <input id="pay-number" value={form.account_number} inputMode="numeric" disabled={!canEdit || save.isPending}
          aria-invalid={Boolean(form.account_number) && !ACCOUNT_NUMBER.test(number)}
          onChange={(event) => setForm({ ...form, account_number: event.target.value })} />
        <label className="field-label" htmlFor="pay-name">{t('payment.accountName')}</label>
        <input id="pay-name" value={form.account_name} maxLength={100} disabled={!canEdit || save.isPending}
          onChange={(event) => setForm({ ...form, account_name: event.target.value })} />
        {save.isError && <ScheduleError error={save.error} onReload={apiErrorCode(save.error) === 'VERSION_CONFLICT' ? onReload : undefined} />}
        {save.isSuccess && <p className="form-success" role="status">{t('payment.account.saved')}</p>}
        {canEdit && <button className="primary-button" type="submit" disabled={invalid || save.isPending}>{save.isPending ? t('portal.loading') : t('payment.account.save')}</button>}
      </form>

      <h3>{t('payment.qr')}</h3>
      {data.account.has_qr ? <AuthImage url={paymentFileUrl.venueQR(venueId)} version={data.account.version} alt={t('payment.qrAlt')} className="payment-qr" />
        : <p className="panel-muted">{t('payment.account.noQR')}</p>}
      {canEdit && data.configured && <form onSubmit={(event) => { event.preventDefault(); if (qr) upload.mutate() }}>
        <ImagePicker label={t('payment.account.uploadQR')} file={qr} onChange={setQR} disabled={upload.isPending} />
        {upload.isError && <ScheduleError error={upload.error} />}
        <button className="secondary-button" type="submit" disabled={!qr || upload.isPending}>{upload.isPending ? t('portal.loading') : t('payment.account.saveQR')}</button>
      </form>}
    </div>
  )
}
