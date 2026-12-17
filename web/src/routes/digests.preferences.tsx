// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, useRouterState } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { tokenFromHash } from '@/api/auth'
import { api, unwrap } from '@/api/client'
import type { DigestFrequency } from '@/api/schedules'
import { AuthLayout } from '@/components/auth/auth-layout'
import { FormError } from '@/components/auth/fields'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ensureSections } from '@/i18n/sections'

export const Route = createFileRoute('/digests/preferences')({
  loader: () => ensureSections('schedules'),
  component: DigestPreferencesPage,
})

type Action =
  | { action: 'unsubscribe' }
  | { action: 'resubscribe' }
  | { action: 'frequency'; frequency: DigestFrequency }

/**
 * The page behind the link in every digest. The token is in the URL
 * fragment, so it reaches neither server logs nor referrers; it only allows
 * these choices, never reading data. No sign-in is needed.
 */
function DigestPreferencesPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const hash = useRouterState({ select: (s) => s.location.hash })
  const token = tokenFromHash(hash)
  const key = ['digests', 'preferences', token]

  const prefs = useQuery({
    queryKey: key,
    enabled: token !== '',
    // POST keeps the token out of URLs and server logs.
    queryFn: async () =>
      unwrap(await api.POST('/api/v1/digests/preferences/lookup', { body: { token } })),
    retry: false,
    staleTime: Infinity,
  })
  const change = useMutation({
    mutationFn: async (c: Action) =>
      unwrap(await api.POST('/api/v1/digests/preferences', { body: { token, ...c } })),
    onSuccess: (next) => {
      queryClient.setQueryData(key, next)
    },
  })

  const title = t('digests.preferences.title')
  if (!token) {
    return (
      <AuthLayout title={title}>
        <p role="alert" className="text-sm">
          {t('digests.preferences.invalid')}
        </p>
      </AuthLayout>
    )
  }
  if (prefs.isPending) {
    return (
      <AuthLayout title={title}>
        <Skeleton className="h-32 w-full" />
      </AuthLayout>
    )
  }
  if (prefs.isError) {
    return (
      <AuthLayout title={title}>
        <p role="alert" className="text-sm">
          {t('digests.preferences.invalid')}
        </p>
      </AuthLayout>
    )
  }
  const p = prefs.data
  return (
    <AuthLayout title={title} description={p.name}>
      <div className="grid gap-4">
        {p.unsubscribed ? (
          <>
            <p role="status" className="text-sm">
              {t('digests.preferences.unsubscribed')}
            </p>
            <Button
              disabled={change.isPending}
              onClick={() => {
                change.mutate({ action: 'resubscribe' })
              }}
            >
              {t('digests.preferences.resubscribe')}
            </Button>
          </>
        ) : (
          <>
            <fieldset className="grid gap-2">
              <legend className="mb-1 text-sm font-medium">
                {t('digests.preferences.frequency')}
              </legend>
              {p.allowedFrequencies.map((f) => (
                <label key={f} className="flex items-center gap-2 text-sm">
                  <input
                    type="radio"
                    name="frequency"
                    value={f}
                    checked={p.frequency === f}
                    disabled={change.isPending}
                    onChange={() => {
                      change.mutate({ action: 'frequency', frequency: f })
                    }}
                  />
                  {t(`schedules.follows.frequencies.${f}`)}
                  {f === p.defaultFrequency && (
                    <span className="text-muted-foreground">
                      {t('digests.preferences.default')}
                    </span>
                  )}
                </label>
              ))}
            </fieldset>
            <Button
              variant="outline"
              disabled={change.isPending}
              onClick={() => {
                change.mutate({ action: 'unsubscribe' })
              }}
            >
              {t('digests.preferences.unsubscribe')}
            </Button>
          </>
        )}
        <FormError error={change.error} />
      </div>
    </AuthLayout>
  )
}
