// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { ShieldAlert } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Skeleton } from '@/components/ui/skeleton'
import { useDocumentTitle } from '@/lib/use-document-title'

import { useEmbed } from './connection'

/** Shows the page once the embed has a session; otherwise progress or why not. */
export function EmbedGate({ children }: { children: React.ReactNode }) {
  const { t } = useTranslation()
  const { status } = useEmbed()
  // Frames need a title for assistive technology; pages refine it.
  useDocumentTitle('Kpivia')
  if (status.state === 'ready') return <>{children}</>
  if (status.state === 'connecting') {
    return (
      <div role="status" aria-label={t('embed.connecting')} className="space-y-3 p-4">
        <Skeleton className="h-6 w-48" />
        <Skeleton className="h-40 w-full" />
      </div>
    )
  }
  return (
    <div role="alert" className="flex items-start gap-3 p-4 text-sm">
      <ShieldAlert aria-hidden="true" className="mt-0.5 size-5 shrink-0 text-destructive" />
      <div>
        <p className="font-medium">{t('embed.errorTitle')}</p>
        <p className="text-muted-foreground">{t(`embed.error.${status.code}`)}</p>
      </div>
    </div>
  )
}
