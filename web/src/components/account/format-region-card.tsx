// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { saveFormatRegion } from '@/api/auth'

import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import {
  FORMAT_REGIONS,
  regionExample,
  setFormatRegion,
  useFormatRegion,
} from '@/lib/format-region'
import { interfaceLocale } from '@/viz/i18n'

function regionName(region: string, uiLanguage: string): string {
  try {
    const dn = new Intl.DisplayNames(uiLanguage, { type: 'region' })
    const code = region.split('-')[1] ?? ''
    const lang = new Intl.DisplayNames(uiLanguage, { type: 'language' }).of(
      region.split('-')[0] ?? '',
    )
    return `${lang ?? region} (${dn.of(code) ?? code})`
  } catch {
    return region
  }
}

/** Chooses which country's conventions format numbers, currencies and dates. */
export function FormatRegionCard() {
  const { t, i18n } = useTranslation()
  const region = useFormatRegion()
  const effective = region || interfaceLocale()
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('account.formatRegion.title')}</CardTitle>
        <CardDescription>{t('account.formatRegion.description')}</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3">
        <div className="grid gap-1">
          <Label htmlFor="format-region">{t('account.formatRegion.label')}</Label>
          <NativeSelect
            id="format-region"
            value={region}
            onChange={(e) => {
              const next = e.target.value
              const previous = region
              setFormatRegion(next)
              saveFormatRegion(next).catch(() => {
                setFormatRegion(previous)
                toast.error(t('account.formatRegion.saveFailed'))
              })
            }}
          >
            <option value="">{t('account.formatRegion.followLanguage')}</option>
            {FORMAT_REGIONS.map((r) => (
              <option key={r} value={r}>
                {regionName(r, i18n.language)}
              </option>
            ))}
          </NativeSelect>
        </div>
        <p className="text-sm text-muted-foreground" aria-live="polite">
          {t('account.formatRegion.example')}{' '}
          <span className="tabular-nums">{regionExample(effective)}</span>
        </p>
      </CardContent>
    </Card>
  )
}
