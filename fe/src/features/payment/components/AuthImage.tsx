import { useEffect, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { useI18n } from '@/lib/use-i18n'
import { paymentApi } from '../payment.api'

interface AuthImageProps {
  url: string
  alt: string
  /** Changes when the image behind the same URL changes (e.g. account version). */
  version?: string | number
  className?: string
}

/** Loads a protected image with the session token and shows load and error states. */
export function AuthImage({ url, alt, version, className }: AuthImageProps) {
  const { t } = useI18n()
  const image = useQuery({ queryKey: ['auth-image', url, version], queryFn: () => paymentApi.image(url), staleTime: Infinity, retry: 1 })
  const [source, setSource] = useState<string>()

  useEffect(() => {
    if (!image.data) return
    const objectUrl = URL.createObjectURL(image.data)
    setSource(objectUrl)
    return () => URL.revokeObjectURL(objectUrl)
  }, [image.data])

  if (image.isPending) return <p className="panel-muted" role="status">{t('payment.image.loading')}</p>
  if (image.isError) return <p className="panel-muted" role="alert">{t('payment.image.error')} <button className="text-button" type="button" onClick={() => void image.refetch()}>{t('user.retry')}</button></p>
  return source ? <a href={source} target="_blank" rel="noreferrer"><img className={className ?? 'payment-image'} src={source} alt={alt} /></a> : null
}
