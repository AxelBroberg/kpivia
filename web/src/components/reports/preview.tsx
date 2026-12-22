// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation } from '@tanstack/react-query'
import { Eye } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { previewReport, type ReportDefinition, type ReportPreview } from '@/api/reports'
import { QueryError } from '@/components/admin/common'
import { Button } from '@/components/ui/button'
import { STATUS_ICON } from '@/viz/conditional'

/** Pixels per millimetre of the on-screen preview. */
const DEFAULT_SCALE = 3
/** Millimetres per typographic point. */
const MM_PER_PT = 0.3528

type PreviewPage = ReportPreview['pages'][number]

/** A laid-out page: the engine's positioned primitives drawn to scale. */
export function PreviewPageView({
  page,
  scale: SCALE = DEFAULT_SCALE,
}: {
  page: PreviewPage
  scale?: number
}) {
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
        const edge = `1px solid ${it.borderColour ?? '#000'}`
        const sides = it.border ?? ''
        if (it.kind === 'text') {
          return (
            <span
              key={i}
              className="absolute box-border overflow-hidden whitespace-nowrap"
              style={{
                ...box,
                textAlign: it.align === 'right' ? 'right' : centred(it.align),
                fontWeight: it.bold ? 700 : 400,
                fontStyle: it.italic ? 'italic' : undefined,
                fontSize: (it.size ?? 10) * MM_PER_PT * SCALE,
                lineHeight: `${String(box.height)}px`,
                paddingInline: SCALE,
                color: it.colour,
                backgroundColor: it.fill,
                borderLeft: sides.includes('l') ? edge : undefined,
                borderTop: sides.includes('t') ? edge : undefined,
                borderRight: sides.includes('r') ? edge : undefined,
                borderBottom: sides.includes('b') ? edge : undefined,
              }}
            >
              {it.icon && (
                <span className="mr-1">
                  <span aria-hidden="true">{STATUS_ICON[it.icon]}</span>
                  <span className="sr-only">{it.icon}: </span>
                </span>
              )}
              {it.text}
            </span>
          )
        }
        if (it.kind === 'wedge') {
          return <Wedge key={i} item={it} box={box} />
        }
        return (
          <span
            key={i}
            className="absolute"
            style={
              it.kind === 'line'
                ? {
                    ...box,
                    height: Math.max(1, box.height),
                    backgroundColor: it.borderColour ?? '#000',
                  }
                : { ...box, border: edge, backgroundColor: it.fill }
            }
          />
        )
      })}
    </div>
  )
}

// The engine spells it "centre"; reports written by hand may say "center".
const centred = (align: string | undefined) => (align?.startsWith('cent') ? 'center' : 'left')

/** A pie or donut slice, with angles clockwise from twelve o'clock. */
function Wedge({
  item,
  box,
}: {
  item: PreviewPage['items'][number]
  box: { left: number; top: number; width: number; height: number }
}) {
  const r = Math.min(box.width, box.height) / 2
  const start = item.start ?? 0
  const sweep = (item.end ?? 0) - start
  if (r <= 0 || sweep <= 0) return null
  const at = (deg: number, radius: number) => {
    const a = (deg * Math.PI) / 180
    return `${String(box.width / 2 + radius * Math.sin(a))},${String(box.height / 2 - radius * Math.cos(a))}`
  }
  const steps = Math.max(Math.ceil(sweep / 3), 1)
  const angles = Array.from({ length: steps + 1 }, (_, i) => start + (sweep * i) / steps)
  const points = angles.map((a) => at(a, r))
  if (item.inner) points.push(...angles.reverse().map((a) => at(a, r * (item.inner ?? 0))))
  else if (sweep < 360) points.push(at(0, 0))
  return (
    <svg className="absolute" style={box} aria-hidden="true">
      <polygon
        points={points.join(' ')}
        fill={item.fill ?? 'none'}
        stroke={item.borderColour ?? 'none'}
      />
    </svg>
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
