// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createFileRoute } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { AUTO_SAMPLES, SAMPLES } from '@/viz/__fixtures__/samples'
import { autoVisualization } from '@/viz/auto'
import { createTranslator } from '@/viz/i18n'
import { Visualization } from '@/viz/Visualization'

export const Route = createFileRoute('/charts')({
  component: ChartsGallery,
})

/** Shows every chart type at once, with the samples used by stories and visual tests. */
function ChartsGallery() {
  const { t, i18n } = useTranslation()
  const [decal, setDecal] = useState(false)
  const vt = createTranslator(i18n.language)

  return (
    <>
      <PageHeader
        title={t('pages.charts.title')}
        description={t('pages.charts.description')}
        actions={
          <Button
            variant="outline"
            size="sm"
            aria-pressed={decal}
            onClick={() => {
              setDecal((d) => !d)
            }}
          >
            {t('pages.charts.patterns')}
          </Button>
        }
      />

      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2 2xl:grid-cols-3">
        {SAMPLES.map((s) => (
          <article
            key={s.id}
            aria-labelledby={`chart-${s.id}`}
            className={`rounded-lg border bg-card p-4 ${s.type === 'table' ? 'col-span-full' : ''}`}
          >
            <h2 id={`chart-${s.id}`} className="mb-2 text-sm font-medium">
              {s.title}
            </h2>
            <Visualization
              result={s.result}
              type={s.type}
              settings={s.settings}
              height={s.height ?? 300}
              decal={decal}
            />
          </article>
        ))}
      </div>

      <div className="mt-10 mb-4 space-y-1.5">
        <h2 className="text-xl font-semibold tracking-tight">{t('pages.charts.autoTitle')}</h2>
        <p className="text-sm text-muted-foreground">{t('pages.charts.autoDescription')}</p>
      </div>
      <div className="grid grid-cols-1 gap-4 lg:grid-cols-2 2xl:grid-cols-3">
        {AUTO_SAMPLES.map((s) => {
          const pick = autoVisualization(s.result)
          return (
            <article
              key={s.id}
              aria-labelledby={`auto-${s.id}`}
              className="rounded-lg border bg-card p-4"
            >
              <h3 id={`auto-${s.id}`} className="text-sm font-medium">
                {s.title}
              </h3>
              <p className="mb-2 text-xs text-muted-foreground">
                {vt(`viz.type.${pick.type}`)}: {pick.reason}
              </p>
              <Visualization result={s.result} height={260} decal={decal} />
            </article>
          )
        })}
      </div>
    </>
  )
}
