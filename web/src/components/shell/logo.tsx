// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { cn } from '@/lib/utils'

/** The Kpivia mark (same drawing as public/favicon.svg), in the brand colour. */
export function Logo({ className }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 32 32"
      aria-hidden="true"
      focusable="false"
      className={cn('size-7 shrink-0', className)}
    >
      <rect width="32" height="32" rx="7" className="fill-brand" />
      <path
        d="M8 24V8h3v6.5L17 8h3.8l-6.4 7 6.8 9h-3.7l-5-6.9-1.5 1.6V24z"
        className="fill-brand-foreground"
      />
      <rect x="21" y="18" width="3" height="6" className="fill-chart-3" />
    </svg>
  )
}
