// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { ArrowUpCircle, ShieldAlert, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { api, unwrap } from '@/api/client'
import { myPermissionsQueryOptions } from '@/api/access'
import { Button } from '@/components/ui/button'

const updateStatusQueryOptions = {
  queryKey: ['update-status'],
  queryFn: async ({ signal }: { signal: AbortSignal }) =>
    unwrap(await api.GET('/api/v1/admin/update', { signal })),
  staleTime: 60 * 60 * 1000,
  retry: false,
}

const DISMISS_KEY = 'kpivia-update-dismissed'

function dismissedVersion() {
  try {
    return localStorage.getItem(DISMISS_KEY)
  } catch {
    return null
  }
}

/**
 * Tells administrators that a newer release exists, with the upgrade
 * commands. People without the settings permission get a 403 and see
 * nothing. A security release cannot be dismissed.
 */
export function UpdateNotice() {
  const { t } = useTranslation()
  const canManage = useQuery(myPermissionsQueryOptions).data?.includes('settings.manage') === true
  const status = useQuery({ ...updateStatusQueryOptions, enabled: canManage })
  const [dismissed, setDismissed] = useState(dismissedVersion)
  const data = status.data
  if (!data?.updateAvailable) return null
  if (!data.security && dismissed === data.latestVersion) return null

  const Icon = data.security ? ShieldAlert : ArrowUpCircle
  return (
    <section
      aria-label={t('updates.region')}
      className={`mb-3 rounded-lg border px-3 py-2 ${data.security ? 'border-destructive/50 bg-destructive/5' : 'bg-card'}`}
    >
      <div className="flex items-start gap-3">
        <Icon aria-hidden="true" className="mt-0.5 size-5 shrink-0" />
        <div className="min-w-0 flex-1 space-y-2">
          <p className="font-medium">
            {t(data.security ? 'updates.securityTitle' : 'updates.title', {
              latest: data.latestVersion,
              current: data.currentVersion,
            })}
          </p>
          <details className="text-sm">
            <summary className="cursor-pointer text-muted-foreground">{t('updates.howTo')}</summary>
            <p className="mt-2">{t('updates.compose')}</p>
            <pre className="mt-1 overflow-x-auto rounded-md bg-muted p-2 text-xs">
              docker compose pull &amp;&amp; docker compose up -d --wait
            </pre>
            <p className="mt-2">{t('updates.helm')}</p>
            <pre className="mt-1 overflow-x-auto rounded-md bg-muted p-2 text-xs">
              {`helm upgrade kpivia deploy/helm/kpivia -n kpivia --reuse-values --set image.tag=${data.latestVersion}`}
            </pre>
            <p className="mt-2 text-muted-foreground">{t('updates.backup')}</p>
            {data.notes ? (
              <pre className="mt-2 max-h-48 overflow-auto text-xs whitespace-pre-wrap">
                {data.notes}
              </pre>
            ) : null}
          </details>
          {data.releaseUrl ? (
            <Button asChild variant="outline" size="sm">
              <a href={data.releaseUrl} target="_blank" rel="noreferrer noopener">
                {t('updates.releaseNotes')}
              </a>
            </Button>
          ) : null}
        </div>
        {data.security ? null : (
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t('updates.dismiss')}
            onClick={() => {
              try {
                localStorage.setItem(DISMISS_KEY, data.latestVersion)
              } catch {
                // Not persisted.
              }
              setDismissed(data.latestVersion)
            }}
          >
            <X aria-hidden="true" />
          </Button>
        )}
      </div>
    </section>
  )
}
