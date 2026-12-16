// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

interface Matrix {
  size: number
  path: string
}

const QUIET_ZONE = 4

/**
 * Draws `text` as a QR code in an inline SVG (one path, no inline styles or
 * scripts, so the strict CSP is happy). The encoder is lazy-loaded: it is
 * only fetched on the screen that enrols an authenticator app.
 */
export function QrCode({ text, className }: { text: string; className?: string }) {
  const { t } = useTranslation()
  const [matrix, setMatrix] = useState<Matrix>()

  useEffect(() => {
    let cancelled = false
    void import('qrcode').then(({ create }) => {
      if (cancelled) return
      const { size, data } = create(text, { errorCorrectionLevel: 'M' }).modules
      let path = ''
      for (let y = 0; y < size; y++) {
        for (let x = 0; x < size; x++) {
          if (data[y * size + x])
            path += `M${String(x + QUIET_ZONE)} ${String(y + QUIET_ZONE)}h1v1h-1z`
        }
      }
      setMatrix({ size, path })
    })
    return () => {
      cancelled = true
    }
  }, [text])

  if (!matrix) {
    return (
      <p role="status" className="text-sm text-muted-foreground">
        {t('mfa.qr.loading')}
      </p>
    )
  }
  const full = matrix.size + QUIET_ZONE * 2
  return (
    <svg
      role="img"
      aria-label={t('mfa.qr.alt')}
      viewBox={`0 0 ${String(full)} ${String(full)}`}
      className={className ?? 'size-48 rounded-md bg-white'}
      shapeRendering="crispEdges"
    >
      <path d={matrix.path} fill="#000" />
    </svg>
  )
}
