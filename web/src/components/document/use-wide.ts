import { useEffect, useState } from 'react'

const QUERY = '(min-width: 1024px)'

/** True from 1024 px up, where the side panels sit beside the page. Assumes wide without matchMedia. */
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
