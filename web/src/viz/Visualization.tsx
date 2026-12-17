// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Table2, BarChart3 } from 'lucide-react'
import { lazy, Suspense, useEffect, useMemo, useState, useSyncExternalStore } from 'react'

import { Button } from '@/components/ui/button'

import { autoVisualization } from './auto'
import { ChartErrorBoundary } from './ChartErrorBoundary'
import { createVizContext } from './context'
import type { ThemeMode } from './palette'
import { loadVisualization } from './registry'
import type { VizSettings, VizType } from './settings'
import { useFormatRegion } from '@/lib/format-region'
import { withLabels } from './result'
import type { QueryResult } from './types'
import type { MarkClick } from './EChart'
import type { Visualization as VizImpl, VizContext } from './visualization'

const EChart = lazy(() => import('./EChart'))

export interface VisualizationProps {
  result: QueryResult
  /** Chart type; picked from the result's shape when omitted. */
  type?: VizType
  settings?: VizSettings
  height?: number
  /** Overrides the app theme (stories, exports). */
  theme?: ThemeMode
  locale?: string
  /** Patterned fills for colour-blind readers and print. */
  decal?: boolean
  renderer?: 'canvas' | 'svg'
  /** Offer a "show as table" toggle (on by default). */
  tableToggle?: boolean
  className?: string
  /** Called when a mark of an ECharts chart is clicked or tapped. */
  onMarkClick?: (mark: MarkClick) => void
}

function subscribeTheme(cb: () => void) {
  const obs = new MutationObserver(cb)
  obs.observe(document.documentElement, { attributes: true, attributeFilter: ['class', 'lang'] })
  return () => {
    obs.disconnect()
  }
}
const themeSnapshot = (): ThemeMode =>
  document.documentElement.classList.contains('dark') ? 'dark' : 'light'

type LoadState =
  | { status: 'loading' }
  | { status: 'ready'; impl: VizImpl; key: string }
  | { status: 'error'; message: string }

/**
 * Renders a query result as a chart, table or KPI. The implementation for
 * the chosen type (and ECharts itself) is lazy-loaded on first use.
 */
export function Visualization({
  result,
  type,
  settings,
  height = 320,
  theme,
  locale,
  decal,
  renderer = 'canvas',
  tableToggle = true,
  className,
  onMarkClick,
}: VisualizationProps) {
  const region = useFormatRegion()
  const appTheme = useSyncExternalStore(subscribeTheme, themeSnapshot, () => 'light' as const)
  const mode = theme ?? appTheme
  const picked = useMemo(
    () => (type ? { type, settings: settings ?? {} } : autoVisualization(result)),
    [type, settings, result],
  )
  const [asTable, setAsTable] = useState(false)
  const effectiveType: VizType = asTable ? 'table' : picked.type
  const labelled = useMemo(
    () => withLabels(result, (type ? picked.settings : { ...picked.settings, ...settings }).labels),
    [result, picked.settings, type, settings],
  )
  const ctx: VizContext = useMemo(
    () =>
      createVizContext(
        labelled,
        { ...picked.settings, ...(type ? {} : settings) },
        { theme: mode, locale, formatLocale: locale ?? (region || undefined), decal },
      ),
    [labelled, picked.settings, type, settings, mode, locale, decal, region],
  )

  const [state, setState] = useState<LoadState>({ status: 'loading' })
  // A new result, settings, theme or type gets a fresh try after an error.
  const resetKey = useMemo(() => ({ ctx, effectiveType }), [ctx, effectiveType])
  const loadKey = `${effectiveType}|${mode}`
  useEffect(() => {
    const run = { cancelled: false }
    void (async () => {
      try {
        const impl = await loadVisualization(effectiveType)
        if (impl.kind === 'echarts' && impl.prepare) await impl.prepare(ctx)
        if (!run.cancelled) setState({ status: 'ready', impl, key: loadKey })
      } catch (err) {
        if (!run.cancelled)
          setState({ status: 'error', message: err instanceof Error ? err.message : String(err) })
      }
    })()
    return () => {
      run.cancelled = true
    }
    // ctx is only needed for prepare(), which depends on the type alone.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [effectiveType, loadKey])

  const body = (() => {
    if (!result.rowCount) {
      return <Empty height={height}>{ctx.t('viz.empty')}</Empty>
    }
    if (state.status === 'error') {
      return (
        <Empty height={height} role="alert">
          {ctx.t('viz.error', { message: state.message })}
        </Empty>
      )
    }
    if (state.status === 'loading' || state.impl.type !== effectiveType) {
      return (
        <Empty height={height} aria-busy="true">
          {ctx.t('viz.loading')}
        </Empty>
      )
    }
    const impl = state.impl
    const problems = impl.validate?.(ctx) ?? []
    if (problems.length) {
      return (
        <Empty height={height} role="alert">
          {problems.join(' ')}
        </Empty>
      )
    }
    if (impl.kind === 'component') {
      const C = impl.Component
      return <C ctx={ctx} height={height} />
    }
    return (
      <EChartsBody
        impl={impl}
        ctx={ctx}
        height={height}
        renderer={renderer}
        onMarkClick={onMarkClick}
      />
    )
  })()

  const canToggle = tableToggle && picked.type !== 'table' && picked.type !== 'pivot'
  return (
    <div className={className}>
      {canToggle && (
        <div className="mb-1 flex justify-end">
          <Button
            variant="ghost"
            size="sm"
            aria-pressed={asTable}
            onClick={() => {
              setAsTable((v) => !v)
            }}
          >
            {asTable ? <BarChart3 aria-hidden="true" /> : <Table2 aria-hidden="true" />}
            {asTable ? ctx.t('viz.viewChart') : ctx.t('viz.viewTable')}
          </Button>
        </div>
      )}
      <ChartErrorBoundary
        resetKey={resetKey}
        fallback={(message) => (
          <Empty height={height} role="alert">
            {ctx.t('viz.error', { message })}
          </Empty>
        )}
      >
        <Suspense
          fallback={
            <Empty height={height} aria-busy="true">
              {ctx.t('viz.loading')}
            </Empty>
          }
        >
          {body}
        </Suspense>
      </ChartErrorBoundary>
    </div>
  )
}

function EChartsBody({
  impl,
  ctx,
  height,
  renderer,
  onMarkClick,
}: {
  impl: Extract<VizImpl, { kind: 'echarts' }>
  ctx: VizContext
  height: number
  renderer: 'canvas' | 'svg'
  onMarkClick?: ((mark: MarkClick) => void) | undefined
}) {
  const built = useMemo(() => {
    try {
      return { option: impl.buildOption(ctx), error: null }
    } catch (err) {
      return { option: null, error: err instanceof Error ? err.message : String(err) }
    }
  }, [impl, ctx])
  if (!built.option) {
    return (
      <Empty height={height} role="alert">
        {ctx.t('viz.error', { message: built.error })}
      </Empty>
    )
  }
  return (
    <EChart option={built.option} height={height} renderer={renderer} onMarkClick={onMarkClick} />
  )
}

function Empty({
  height,
  children,
  ...rest
}: { height: number; children: React.ReactNode } & React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div
      {...rest}
      className="flex items-center justify-center rounded-md border border-dashed text-sm text-muted-foreground"
      style={{ height }}
    >
      {children}
    </div>
  )
}
