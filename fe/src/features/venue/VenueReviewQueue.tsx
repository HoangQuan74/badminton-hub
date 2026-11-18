import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { VenueStatus } from '@/constants/domain'
import { useI18n } from '@/lib/use-i18n'
import { venueReviewApi } from './venue-review.api'

/** Platform admins publish submitted venues or return them to the owner. */
export function VenueReviewQueue() {
  const { t } = useI18n()
  const queryClient = useQueryClient()
  const [status, setStatus] = useState<string>(VenueStatus.PendingApproval)
  const [notes, setNotes] = useState<Record<string, string>>({})
  const query = useQuery({ queryKey: ['venue-reviews', status], queryFn: () => venueReviewApi.list(status) })
  const review = useMutation({
    mutationFn: ({ id, decision }: { id: string; decision: 'publish' | 'return' }) => venueReviewApi.review(id, decision, notes[id] ?? ''),
    onSettled: async () => { await queryClient.invalidateQueries({ queryKey: ['venue-reviews'] }) }
  })

  return <section className="portal-panel resource-manager" id="venue-reviews">
    <h2>{t('venueReview.title')}</h2>
    <label>{t('crud.status')} <select value={status} onChange={(event) => { setStatus(event.target.value); review.reset() }}>
      <option value={VenueStatus.PendingApproval}>{t('venueReview.status.pending')}</option>
      <option value={VenueStatus.Published}>{t('venueReview.status.published')}</option>
      <option value={VenueStatus.Draft}>{t('venueReview.status.draft')}</option>
    </select></label>
    {query.isPending && <p role="status">{t('portal.loading')}</p>}
    {query.isError && <div role="alert"><p>{t('crud.loadError')}</p><button className="secondary-button" type="button" onClick={() => void query.refetch()}>{t('user.retry')}</button></div>}
    {query.isSuccess && query.data.length === 0 && <p>{t('venueReview.empty')}</p>}
    {review.isError && <p role="alert" className="form-error">{t('venueReview.error')}</p>}
    <div className="registration-grid">
      {query.data?.map((venue) => <article className="portal-panel" key={venue.id}>
        <h3>{venue.name}</h3>
        <p>{venue.organization_name ?? venue.organization_id}</p>
        <p>{venue.address} · {venue.timezone}</p>
        <p className="panel-muted">{venue.slug} · {venue.status}</p>
        {venue.status === VenueStatus.PendingApproval && <>
          <label className="resource-note">{t('review.note')}<textarea maxLength={1000} value={notes[venue.id] ?? ''} disabled={review.isPending} onChange={(event) => setNotes({ ...notes, [venue.id]: event.target.value })} /></label>
          <div className="resource-actions">
            <button className="primary-button" type="button" disabled={review.isPending} onClick={() => { if (window.confirm(t('venueReview.confirmPublish', { name: venue.name }))) review.mutate({ id: venue.id, decision: 'publish' }) }}>{t('venueReview.publish')}</button>
            <button className="secondary-button" type="button" disabled={review.isPending} onClick={() => { if (window.confirm(t('venueReview.confirmReturn', { name: venue.name }))) review.mutate({ id: venue.id, decision: 'return' }) }}>{t('venueReview.return')}</button>
          </div>
        </>}
      </article>)}
    </div>
  </section>
}
