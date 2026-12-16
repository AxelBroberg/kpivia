// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation } from '@tanstack/react-query'
import { Eye } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { previewReport, type ReportDefinition, type ReportPreview } from '@/api/reports'
import { QueryError } from '@/components/admin/common'
import { Button } from '@/components/ui/button'

/** Pixels per millimetre of the on-screen preview. */
const SCALE = 3
/** Millimetres per typographic point. */
const MM_PER_PT = 0.3528

type PreviewPage = ReportPreview['pages'][number]

/** A laid-out page: the engine's positioned primitives drawn to scale. */
export function PreviewPageView({ page }: { page: PreviewPage }) {
  const { t } = useTranslation()
  return (
    <div
      role="img"
      aria-label={t('reports.preview.page', { n: page.number })}
      className="relative mx-auto shrink-0 bg-white text-black shadow-sm ring-1 ring-border"
      style={{ width: page.width * SCALE, height: page.height * SCALE }}
      data-testid="preview-page"
    >
      {page.items.map((it, i) => {
        const box = {
          left: it.x * SCALE,
          top: it.y * SCALE,
          width: it.w * SCALE,
          height: it.h * SCALE,
        }
        if (it.kind === 'text') {
          return (
            <span
              key={i}
              className="absolute overflow-hidden whitespace-nowrap"
              style={{
                ...box,
                textAlign: it.align === 'right' || it.align === 'center' ? it.align : 'left',
                fontWeight: it.bold ? 700 : 400,
                fontSize: (it.size ?? 10) * MM_PER_PT * SCALE,
                lineHeight: `${String(box.height)}px`,
              }}
            >
              {it.text}
            </span>
          )
        }
        return (
          <span
            key={i}
            className={it.kind === 'box' ? 'absolute border border-black' : 'absolute bg-black'}
            style={it.kind === 'line' ? { ...box, height: Math.max(1, box.height) } : box}
          />
        )
      })}
    </div>
  )
}

/** Runs the current design against real data and shows the pages it produces. */
export function ReportPreviewPanel({
  definition,
  params,
}: {
  definition: ReportDefinition
  params: Record<string, string>
}) {
  const { t } = useTranslation()
  const preview = useMutation({ mutationFn: previewReport })
  return (
    <section className="space-y-3" aria-label={t('reports.preview.title')}>
      <Button
        variant="outline"
        className="min-h-11"
        disabled={preview.isPending}
        onClick={() => {
          preview.mutate({ definition, params })
        }}
      >
        <Eye aria-hidden="true" />
        {preview.isPending ? t('reports.preview.running') : t('reports.preview.run')}
      </Button>
      {preview.isError && (
        <QueryError
          error={preview.error}
          icon={Eye}
          title={t('reports.preview.title')}
          permission="query.builder"
        />
      )}
      {preview.data && (
        <>
          {preview.data.truncated && (
            <p role="status" className="text-xs text-muted-foreground">
              {t('reports.preview.truncated')}
            </p>
          )}
          {preview.data.pages.length === 0 && (
            <p className="text-sm text-muted-foreground">{t('reports.preview.empty')}</p>
          )}
          <div className="grid gap-4 overflow-auto rounded-lg border bg-muted/40 p-4">
            {preview.data.pages.map((pg) => (
              <PreviewPageView key={pg.number} page={pg} />
            ))}
          </div>
        </>
      )}
    </section>
  )
}
