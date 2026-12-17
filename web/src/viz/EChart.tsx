// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { EChartsOption } from 'echarts'
import { useEffect, useRef } from 'react'

import { init, type EChartsType } from './echarts'

export interface EChartProps {
  option: EChartsOption
  height: number
  /** Canvas suits large data; SVG suits print, export and tests. */
  renderer?: 'canvas' | 'svg'
  className?: string
  /** Called when a mark (a bar, point or slice) is clicked or tapped. */
  onMarkClick?: (mark: MarkClick) => void
}

/** The mark that was clicked: its category or name, and its position in the data. */
export interface MarkClick {
  name: string
  dataIndex: number
}

let canvasSupport: boolean | undefined

/** Whether 2D canvas works here; it does not in jsdom or some locked-down browsers. */
function canvasWorks(): boolean {
  if (canvasSupport === undefined) {
    try {
      canvasSupport =
        typeof HTMLCanvasElement !== 'undefined' &&
        !/jsdom/i.test(navigator.userAgent) &&
        document.createElement('canvas').getContext('2d') !== null
    } catch {
      canvasSupport = false
    }
  }
  return canvasSupport
}

/** Mounts one ECharts instance, keeps it sized to its box and disposes it on unmount. */
export default function EChart({
  option,
  height,
  renderer = 'canvas',
  className,
  onMarkClick,
}: EChartProps) {
  const ref = useRef<HTMLDivElement>(null)
  const chart = useRef<EChartsType | null>(null)
  const onMark = useRef(onMarkClick)
  const heightRef = useRef(height)
  useEffect(() => {
    onMark.current = onMarkClick
    heightRef.current = height
  })

  useEffect(() => {
    const el = ref.current
    if (!el) return
    // Fall back to SVG where canvas is unavailable.
    const instance = init(el, undefined, {
      renderer: renderer === 'canvas' && !canvasWorks() ? 'svg' : renderer,
      height: heightRef.current,
    })
    chart.current = instance
    instance.on('click', (p: unknown) => {
      const e = p as { name?: unknown; dataIndex?: unknown }
      onMark.current?.({
        name: typeof e.name === 'string' || typeof e.name === 'number' ? String(e.name) : '',
        dataIndex: typeof e.dataIndex === 'number' ? e.dataIndex : -1,
      })
    })
    const observer =
      typeof ResizeObserver === 'undefined'
        ? null
        : new ResizeObserver(() => {
            instance.resize()
          })
    observer?.observe(el)
    return () => {
      observer?.disconnect()
      instance.dispose()
      chart.current = null
    }
  }, [renderer])

  // A new height resizes the live chart. Recreating it would dispose the chart
  // in the middle of the click that caused the change (drill bar appearing).
  useEffect(() => {
    chart.current?.resize({ height })
  }, [height])

  useEffect(() => {
    chart.current?.setOption(option, { notMerge: true })
  }, [option, renderer, height])

  return <div ref={ref} className={className} style={{ height, width: '100%' }} />
}
