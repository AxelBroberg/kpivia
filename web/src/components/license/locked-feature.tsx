// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { Lock } from 'lucide-react'
import type { ReactNode } from 'react'
import { useTranslation } from 'react-i18next'

import { licenseQueryOptions } from '@/api/license'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card'

interface Props {
  /** Feature identifier, as in the `features` of GET /api/v1/license. */
  feature: string
  /** Plan that includes the feature. */
  requiredPlan: 'business' | 'enterprise'
  /** Human-readable, translated name of the feature. */
  featureName: string
  /** The feature's UI; shown only when the feature is on. */
  children: ReactNode
}

/**
 * Shows `children` when the installation's license includes `feature`, and
 * otherwise a locked-feature card that says which edition has it and how to
 * unlock it. Only for features that are not yet released: released features
 * stay free. While the license loads (or when it cannot be read) nothing is
 * shown, so the feature does not flash. The server enforces the same check.
 */
export function LockedFeature({ feature, requiredPlan, featureName, children }: Props) {
  const { t, i18n } = useTranslation()
  const license = useQuery(licenseQueryOptions)
  if (!license.data) return null
  const { status, features, graceEnds } = license.data
  if (features.includes(feature)) {
    return (
      <>
        {status === 'grace' && graceEnds ? (
          <p
            role="status"
            className="mb-4 rounded-md border border-warning/25 bg-warning/10 p-3 text-sm"
          >
            {t('license.grace', {
              date: new Intl.DateTimeFormat(i18n.language, { dateStyle: 'long' }).format(
                new Date(graceEnds),
              ),
            })}
          </p>
        ) : null}
        {children}
      </>
    )
  }

  const reason =
    status === 'expired'
      ? t('license.expired')
      : status === 'not_yet_valid'
        ? t('license.notYetValid')
        : status === 'invalid'
          ? t('license.invalid')
          : t('license.hint')
  return (
    <section aria-label={t('license.region')}>
      <Card>
        <CardHeader>
          <CardTitle className="flex items-center gap-2 text-base">
            <Lock aria-hidden="true" className="size-4" />
            <span>{t('license.title', { feature: featureName })}</span>
            <Badge variant="secondary">{t('license.badge')}</Badge>
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-2 text-sm">
          <p>{t(`license.needsPlan_${requiredPlan}`)}</p>
          <p className="text-muted-foreground">{reason}</p>
        </CardContent>
      </Card>
    </section>
  )
}
