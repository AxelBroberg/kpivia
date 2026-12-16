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
export default function EChart({ option, height, renderer = 'canvas', className }: EChartProps) {
  const ref = useRef<HTMLDivElement>(null)
  const chart = useRef<EChartsType | null>(null)

  useEffect(() => {
    const el = ref.current
    if (!el) return
    // Fall back to SVG where canvas is unavailable.
    const instance = init(el, undefined, {
      renderer: renderer === 'canvas' && !canvasWorks() ? 'svg' : renderer,
      height,
    })
    chart.current = instance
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
  }, [renderer, height])

  useEffect(() => {
    chart.current?.setOption(option, { notMerge: true, lazyUpdate: true })
  }, [option, renderer, height])

  return <div ref={ref} className={className} style={{ height, width: '100%' }} />
}
