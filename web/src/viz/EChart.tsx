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

/** Mounts one ECharts instance, keeps it sized to its box and disposes it on unmount. */
export default function EChart({ option, height, renderer = 'canvas', className }: EChartProps) {
  const ref = useRef<HTMLDivElement>(null)
  const chart = useRef<EChartsType | null>(null)

  useEffect(() => {
    const el = ref.current
    if (!el) return
    const instance = init(el, undefined, { renderer, height })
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
