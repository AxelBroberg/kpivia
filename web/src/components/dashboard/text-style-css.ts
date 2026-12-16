// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { CSSProperties } from 'react'

import type { components } from '@/api/schema.gen'

export type TextStyle = NonNullable<components['schemas']['DashboardCard']['textStyle']>

const SIZES: Record<NonNullable<TextStyle['size']>, string> = {
  small: '0.8125rem',
  normal: '1rem',
  large: '1.25rem',
  xlarge: '1.75rem',
}

/** The inline style of a text card; unset fields keep the theme's look. */
export function textStyleCss(style: TextStyle | undefined): CSSProperties {
  if (!style) return {}
  return {
    textAlign: style.align === 'centre' ? 'center' : style.align,
    fontSize: style.size ? SIZES[style.size] : undefined,
    color: style.colour,
    backgroundColor: style.background,
  }
}
