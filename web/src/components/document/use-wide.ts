// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useEffect, useState } from 'react'

const QUERY = '(min-width: 1280px)'

/** True from 1280 px up, where the side panels can sit beside the page (collapsible); below it they live in a bottom sheet. Assumes wide without matchMedia. */
export function useWide(): boolean {
  const [wide, setWide] = useState(() =>
    typeof globalThis.matchMedia === 'function' ? globalThis.matchMedia(QUERY).matches : true,
  )
  useEffect(() => {
    if (typeof globalThis.matchMedia !== 'function') return
    const mq = globalThis.matchMedia(QUERY)
    const on = () => {
      setWide(mq.matches)
    }
    on()
    mq.addEventListener('change', on)
    return () => {
      mq.removeEventListener('change', on)
    }
  }, [])
  return wide
}
