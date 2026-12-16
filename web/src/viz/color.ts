// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Colour science used to validate the chart palette and to pick readable
 * label colours: sRGB parsing, WCAG contrast, OKLab and colour vision
 * deficiency simulation (Machado, Oliveira and Fernandes 2009, severity 1).
 */

export type RGB = readonly [number, number, number]

export function parseHex(hex: string): RGB {
  const m = /^#?([0-9a-f]{6})$/i.exec(hex.trim())
  if (!m?.[1]) throw new Error(`not a #rrggbb colour: ${hex}`)
  const n = parseInt(m[1], 16)
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255]
}

export function toHex([r, g, b]: RGB): string {
  return `#${[r, g, b]
    .map((v) =>
      Math.round(Math.min(255, Math.max(0, v)))
        .toString(16)
        .padStart(2, '0'),
    )
    .join('')}`
}

const toLinear = (v: number) => {
  const c = v / 255
  return c <= 0.04045 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4
}
const fromLinear = (c: number) => {
  const v = c <= 0.0031308 ? 12.92 * c : 1.055 * c ** (1 / 2.4) - 0.055
  return Math.min(255, Math.max(0, v * 255))
}

export function relativeLuminance(rgb: RGB): number {
  const [r, g, b] = rgb.map(toLinear) as [number, number, number]
  return 0.2126 * r + 0.7152 * g + 0.0722 * b
}

/** WCAG 2.x contrast ratio between two colours. */
export function contrastRatio(a: string, b: string): number {
  const la = relativeLuminance(parseHex(a))
  const lb = relativeLuminance(parseHex(b))
  return (Math.max(la, lb) + 0.05) / (Math.min(la, lb) + 0.05)
}

/** Picks near-black or white text for a label drawn on `fill`. */
export function readableTextOn(fill: string, dark = '#0b0b0b', light = '#ffffff'): string {
  return contrastRatio(fill, dark) >= contrastRatio(fill, light) ? dark : light
}

export type OKLab = readonly [number, number, number]

function linearToOklab([r, g, b]: readonly [number, number, number]): OKLab {
  const l = Math.cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b)
  const m = Math.cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b)
  const s = Math.cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b)
  return [
    0.2104542553 * l + 0.793617785 * m - 0.0040720468 * s,
    1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s,
    0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s,
  ]
}

export function hexToOklab(hex: string): OKLab {
  return linearToOklab(parseHex(hex).map(toLinear) as [number, number, number])
}

/** OKLCH lightness and chroma of a colour. */
export function oklch(hex: string): { l: number; c: number; h: number } {
  const [l, a, b] = hexToOklab(hex)
  return { l, c: Math.hypot(a, b), h: ((Math.atan2(b, a) * 180) / Math.PI + 360) % 360 }
}

/** Converts OKLCH (as used in the CSS theme) to sRGB hex. */
export function oklchToHex(l: number, c: number, hDeg: number): string {
  const h = (hDeg * Math.PI) / 180
  const a = c * Math.cos(h)
  const b = c * Math.sin(h)
  const l_ = (l + 0.3963377774 * a + 0.2158037573 * b) ** 3
  const m_ = (l - 0.1055613458 * a - 0.0638541728 * b) ** 3
  const s_ = (l - 0.0894841775 * a - 1.291485548 * b) ** 3
  const r = 4.0767416621 * l_ - 3.3077115913 * m_ + 0.2309699292 * s_
  const g = -1.2684380046 * l_ + 2.6097574011 * m_ - 0.3413193965 * s_
  const bl = -0.0041960863 * l_ - 0.7034186147 * m_ + 1.707614701 * s_
  return toHex([fromLinear(r), fromLinear(g), fromLinear(bl)])
}

/** Euclidean OKLab distance ×100, the ΔE used by the palette checks. */
export function deltaE(a: OKLab, b: OKLab): number {
  return Math.hypot(a[0] - b[0], a[1] - b[1], a[2] - b[2]) * 100
}

export type Deficiency = 'protan' | 'deutan' | 'tritan'

const MACHADO: Record<Deficiency, readonly (readonly [number, number, number])[]> = {
  protan: [
    [0.152286, 1.052583, -0.204868],
    [0.114503, 0.786281, 0.099216],
    [-0.003882, -0.048116, 1.051998],
  ],
  deutan: [
    [0.367322, 0.860646, -0.227968],
    [0.280085, 0.672501, 0.047413],
    [-0.01182, 0.04294, 0.968881],
  ],
  tritan: [
    [1.255528, -0.076749, -0.178779],
    [-0.078411, 0.930809, 0.147602],
    [0.004733, 0.691367, 0.3039],
  ],
}

/** OKLab of a colour as seen with a colour vision deficiency. */
export function simulateOklab(hex: string, kind: Deficiency): OKLab {
  const lin = parseHex(hex).map(toLinear)
  const out = MACHADO[kind].map((row) =>
    Math.min(
      1,
      Math.max(0, row[0] * (lin[0] ?? 0) + row[1] * (lin[1] ?? 0) + row[2] * (lin[2] ?? 0)),
    ),
  ) as [number, number, number]
  return linearToOklab(out)
}

/** Darkens (amount < 0) or lightens a colour in OKLab lightness. */
export function shade(hex: string, amount: number): string {
  const { l, c, h } = oklch(hex)
  return oklchToHex(Math.min(1, Math.max(0, l + amount)), c, h)
}

/** Mixes two colours in linear sRGB; t = 0 gives `a`, t = 1 gives `b`. */
export function mix(a: string, b: string, t: number): string {
  const ca = parseHex(a).map(toLinear)
  const cb = parseHex(b).map(toLinear)
  return toHex(ca.map((v, i) => fromLinear(v + ((cb[i] ?? 0) - v) * t)) as unknown as RGB)
}
