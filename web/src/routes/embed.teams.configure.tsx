// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { contentListOptions } from '@/api/dashboards'
import { Skeleton } from '@/components/ui/skeleton'

export const Route = createFileRoute('/embed/teams/configure')({
  component: ConfigureTeamsTab,
})

/**
 * The configuration page of the Teams channel tab: the person picks which
 * dashboard the tab shows. Teams stores the tab's address and shows it from
 * then on; nothing is stored in Kpivia.
 */
function ConfigureTeamsTab() {
  const { t } = useTranslation()
  const list = useQuery(contentListOptions('dashboard'))
  const [picked, setPicked] = useState<string>()

  useEffect(() => {
    const flag: { cancelled: boolean } = { cancelled: false }
    void (async () => {
      const teams = await import('@microsoft/teams-js')
      if (flag.cancelled) return
      teams.pages.config.setValidityState(picked !== undefined)
      const item = list.data?.find((d) => d.id === picked)
      if (!item) return
      teams.pages.config.registerOnSaveHandler((saveEvent) => {
        const origin = globalThis.location.origin
        teams.pages.config
          .setConfig({
            entityId: item.id,
            contentUrl: `${origin}/embed/dashboards/${item.id}?host=teams`,
            websiteUrl: `${origin}/dashboards/${item.id}`,
            suggestedDisplayName: item.name,
          })
          .then(
            () => {
              saveEvent.notifySuccess()
            },
            () => {
              saveEvent.notifyFailure(t('embed.configure.saveFailed'))
            },
          )
      })
    })()
    return () => {
      flag.cancelled = true
    }
  }, [picked, list.data, t])

  if (list.isPending) return <Skeleton className="h-40 w-full" />
  return (
    <fieldset className="grid gap-2">
      <legend className="mb-2 text-lg font-semibold">{t('embed.configure.title')}</legend>
      <p className="mb-2 text-sm text-muted-foreground">{t('embed.configure.description')}</p>
      {list.data?.length === 0 && <p className="text-sm">{t('embed.home.emptyBody')}</p>}
      {list.data?.map((d) => (
        <label key={d.id} className="flex items-center gap-2 rounded-md border p-2 text-sm">
          <input
            type="radio"
            name="dashboard"
            value={d.id}
            checked={picked === d.id}
            onChange={() => {
              setPicked(d.id)
            }}
          />
          <span>{d.name}</span>
        </label>
      ))}
    </fieldset>
  )
}
