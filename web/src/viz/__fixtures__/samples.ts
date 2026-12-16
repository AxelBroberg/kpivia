// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Deterministic sample results used by stories, visual tests and the
 * charts gallery. Values are synthetic.
 */
import { fromRows } from '../result'
import type { VizSettings, VizType } from '../settings'
import type { Cell, QueryResult, ResultColumn } from '../types'

export interface Sample {
  id: string
  title: string
  type: VizType
  settings: VizSettings
  result: QueryResult
  height?: number
}

/** Small seeded PRNG (mulberry32) so fixtures never change between runs. */
function rng(seed: number) {
  let a = seed
  return () => {
    a = (a + 0x6d2b79f5) | 0
    let t = Math.imul(a ^ (a >>> 15), 1 | a)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

const col = (
  name: string,
  type: ResultColumn['type'],
  extra: Partial<ResultColumn> = {},
): ResultColumn => ({ name, type, ...extra })
const eur = { semantic: { unit: 'currency' as const, currency: 'EUR' } }
const round = (n: number, d = 0) => Math.round(n * 10 ** d) / 10 ** d

const months = Array.from({ length: 12 }, (_, i) => `2026-${String(i + 1).padStart(2, '0')}-01`)
const regions = ['North', 'South', 'East', 'West', 'Central']
const channels = ['Online', 'Retail', 'Partner']

const random = rng(42)
const monthlyByChannel: Cell[][] = months.flatMap((m, i) =>
  channels.map((c, ci) => [
    m,
    c,
    round((120_000 - ci * 30_000) * (1 + i * 0.04) * (0.9 + random() * 0.2)),
  ]),
)

const monthlyRevenue = fromRows(
  [
    col('month', 'date'),
    col('channel', 'string'),
    col('revenue', 'decimal', { label: 'Revenue', ...eur }),
  ],
  monthlyByChannel,
)

const byRegion = fromRows(
  [
    col('region', 'string', { label: 'Region' }),
    col('revenue', 'decimal', { label: 'Revenue', ...eur }),
  ],
  regions.map((r, i) => [r, String(round(420_000 - i * 61_000 + random() * 40_000, 2))]),
)

const byRegionChannel = fromRows(
  [
    col('region', 'string'),
    col('channel', 'string'),
    col('revenue', 'decimal', { label: 'Revenue', ...eur }),
  ],
  regions.flatMap((r, i) =>
    channels.map((c, ci) => [r, c, round((300_000 - i * 40_000) / (ci + 1.3))]),
  ),
)

const products = [
  'Ergonomic office chair',
  'Standing desk, oak',
  'Noise-cancelling headphones',
  '27-inch 4K monitor',
  'Mechanical keyboard',
  'Wireless mouse',
  'USB-C docking station',
  'Desk lamp with dimmer',
]
const byProduct = fromRows(
  [
    col('product', 'string', { label: 'Product' }),
    col('units', 'integer', { label: 'Units sold' }),
  ],
  products.map((p, i) => [p, Math.round(5400 / (i + 1.2) + random() * 300)]),
)

const actualVsTarget = fromRows(
  [
    col('month', 'date'),
    col('actual', 'decimal', { label: 'Actual', ...eur }),
    col('target', 'decimal', { label: 'Target', ...eur }),
  ],
  months.map((m, i) => [
    m,
    round(300_000 + i * 12_000 + (random() - 0.5) * 60_000),
    300_000 + i * 12_000,
  ]),
)

const devices = fromRows(
  [col('device', 'string', { label: 'Device' }), col('sessions', 'integer', { label: 'Sessions' })],
  [
    ['Desktop', 48_210],
    ['Mobile', 39_870],
    ['Tablet', 7_420],
    ['Other', 1_260],
  ],
)

const segments = ['Enterprise', 'Mid-market', 'SMB']
const campaigns = fromRows(
  [
    col('campaign', 'string'),
    col('segment', 'string', { label: 'Segment' }),
    col('spend', 'decimal', { label: 'Ad spend', ...eur }),
    col('revenue', 'decimal', { label: 'Revenue', ...eur }),
    col('customers', 'integer', { label: 'New customers' }),
  ],
  Array.from({ length: 36 }, (_, i) => {
    const s = 2_000 + random() * 18_000
    const seg = i % 3
    return [
      `Campaign ${i + 1}`,
      segments[seg] ?? '',
      round(s),
      round(s * (2 + seg * 0.8 + random() * 1.5)),
      Math.round(s / (60 + seg * 40)),
    ]
  }),
)

const monthlyTotal = fromRows(
  [col('month', 'date'), col('revenue', 'decimal', { label: 'Monthly revenue', ...eur })],
  months.map((m, i) => [m, round(310_000 * (1 + i * 0.035) * (0.95 + random() * 0.1))]),
)

const conversion = fromRows(
  [col('conversion_rate', 'float', { label: 'Conversion rate' })],
  [[0.0342]],
)

const nps = fromRows([col('nps', 'integer', { label: 'Net promoter score' })], [[46]])

const funnel = fromRows(
  [col('stage', 'string', { label: 'Stage' }), col('users', 'integer', { label: 'Users' })],
  [
    ['Visited site', 84_000],
    ['Started sign-up', 21_300],
    ['Verified email', 15_900],
    ['Created project', 9_400],
    ['Invited teammate', 4_100],
    ['Paid', 1_850],
  ],
)

const weekdays = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun']
const hours = Array.from({ length: 12 }, (_, i) => `${String(i * 2).padStart(2, '0')}:00`)
const activity = fromRows(
  [
    col('hour', 'string', { label: 'Hour' }),
    col('weekday', 'string', { label: 'Weekday' }),
    col('orders', 'integer', { label: 'Orders' }),
  ],
  weekdays.flatMap((d, di) =>
    hours.map((h, hi) => {
      const peak = Math.exp(-((hi - 6) ** 2) / 8) * (di < 5 ? 1 : 0.55)
      return [h, d, Math.round(40 + 520 * peak + random() * 60)]
    }),
  ),
)

const countries = fromRows(
  [
    col('country_code', 'string', { label: 'Country' }),
    col('revenue', 'decimal', { label: 'Revenue', ...eur }),
  ],
  [
    ['SWE', 1_240_000],
    ['NOR', 610_000],
    ['DNK', 540_000],
    ['FIN', 450_000],
    ['DEU', 1_980_000],
    ['FRA', 1_120_000],
    ['GBR', 1_430_000],
    ['NLD', 690_000],
    ['ESP', 580_000],
    ['ITA', 720_000],
    ['POL', 390_000],
    ['USA', 2_650_000],
    ['CAN', 480_000],
    ['BRA', 310_000],
    ['JPN', 760_000],
    ['AUS', 420_000],
    ['IND', 350_000],
  ],
)

const cities = fromRows(
  [
    col('city', 'string'),
    col('latitude', 'float'),
    col('longitude', 'float'),
    col('stores', 'integer', { label: 'Stores' }),
  ],
  [
    ['Stockholm', 59.33, 18.07, 42],
    ['Oslo', 59.91, 10.75, 18],
    ['Copenhagen', 55.68, 12.57, 21],
    ['Helsinki', 60.17, 24.94, 15],
    ['Berlin', 52.52, 13.4, 33],
    ['Paris', 48.86, 2.35, 29],
    ['London', 51.51, -0.13, 37],
    ['Madrid', 40.42, -3.7, 12],
    ['New York', 40.71, -74.01, 46],
    ['Toronto', 43.65, -79.38, 14],
    ['São Paulo', -23.55, -46.63, 9],
    ['Tokyo', 35.68, 139.69, 24],
    ['Sydney', -33.87, 151.21, 11],
    ['Mumbai', 19.08, 72.88, 8],
  ],
)

const flows = fromRows(
  [col('source', 'string'), col('target', 'string'), col('visits', 'integer', { label: 'Visits' })],
  [
    ['Search', 'Landing page', 32_000],
    ['Social', 'Landing page', 14_000],
    ['Email', 'Pricing', 9_000],
    ['Search', 'Docs', 11_000],
    ['Landing page', 'Pricing', 18_000],
    ['Landing page', 'Bounced', 28_000],
    ['Docs', 'Pricing', 4_000],
    ['Docs', 'Bounced', 7_000],
    ['Pricing', 'Trial', 16_000],
    ['Pricing', 'Bounced', 15_000],
  ],
)

const bridge = fromRows(
  [col('step', 'string', { label: 'Step' }), col('amount', 'decimal', { label: 'Change', ...eur })],
  [
    ['Revenue 2025', 4_200_000],
    ['New customers', 1_150_000],
    ['Expansion', 640_000],
    ['Price change', 210_000],
    ['Churn', -720_000],
    ['Discounts', -260_000],
    ['FX', -90_000],
  ],
)

const categories: [string, string, number][] = [
  ['Furniture', 'Chairs', 920],
  ['Furniture', 'Desks', 760],
  ['Furniture', 'Storage', 310],
  ['Electronics', 'Monitors', 1_080],
  ['Electronics', 'Audio', 540],
  ['Electronics', 'Accessories', 470],
  ['Office supplies', 'Paper', 210],
  ['Office supplies', 'Writing', 160],
  ['Software', 'Licences', 680],
  ['Software', 'Subscriptions', 830],
]
const catalog = fromRows(
  [
    col('category', 'string', { label: 'Category' }),
    col('subcategory', 'string'),
    col('revenue', 'decimal', { label: 'Revenue (k€)' }),
  ],
  categories,
)

const orders = fromRows(
  [
    col('order_id', 'integer', { label: 'Order' }),
    col('ordered_at', 'timestamp', { label: 'Ordered at' }),
    col('customer', 'string', { label: 'Customer' }),
    col('region', 'string', { label: 'Region' }),
    col('amount', 'decimal', { label: 'Amount', ...eur }),
    col('margin', 'float', { label: 'Margin', semantic: { unit: 'percent' } }),
    col('paid', 'boolean', { label: 'Paid' }),
  ],
  Array.from({ length: 200 }, (_, i) => [
    10_000 + i,
    new Date(Date.UTC(2026, 10, 1, 8) + i * 3_600_000 * 3.7).toISOString(),
    `Customer ${String.fromCharCode(65 + (i % 26))}${Math.floor(i / 26) + 1}`,
    regions[i % regions.length] ?? '',
    String(round(50 + random() * 4_950, 2)),
    round(-0.1 + random() * 0.5, 3),
    random() > 0.15,
  ]),
)

export const SAMPLES: Sample[] = [
  {
    id: 'kpi-trend',
    title: 'KPI with trend',
    type: 'kpi',
    settings: { dimension: 'month', measures: ['revenue'] },
    result: monthlyTotal,
    height: 200,
  },
  {
    id: 'kpi-target',
    title: 'KPI against target',
    type: 'kpi',
    settings: {
      measures: ['conversion_rate'],
      target: 0.03,
      conditional: [
        {
          kind: 'threshold',
          column: 'conversion_rate',
          operator: '>=',
          value: 0.03,
          status: 'good',
        },
      ],
    },
    result: conversion,
    height: 200,
  },
  {
    id: 'gauge',
    title: 'Gauge with bands',
    type: 'gauge',
    settings: {
      measures: ['nps'],
      min: -100,
      max: 100,
      bands: [
        { to: 0, status: 'critical' },
        { to: 30, status: 'warning' },
        { to: 100, status: 'good' },
      ],
    },
    result: nps,
    height: 240,
  },
  {
    id: 'bar',
    title: 'Bar chart with target line',
    type: 'bar',
    settings: {
      dimension: 'region',
      measures: ['revenue'],
      sort: 'desc',
      showValues: true,
      annotations: [{ kind: 'line', axis: 'y', value: 300_000, label: 'Target' }],
    },
    result: byRegion,
  },
  {
    id: 'bar-stacked',
    title: 'Stacked bar chart',
    type: 'bar',
    settings: { dimension: 'region', breakout: 'channel', measures: ['revenue'], stack: 'normal' },
    result: byRegionChannel,
  },
  {
    id: 'bar-horizontal',
    title: 'Horizontal bar chart',
    type: 'bar',
    settings: {
      dimension: 'product',
      measures: ['units'],
      orientation: 'horizontal',
      sort: 'desc',
    },
    result: byProduct,
  },
  {
    id: 'line',
    title: 'Line chart with annotations',
    type: 'line',
    settings: {
      dimension: 'month',
      breakout: 'channel',
      measures: ['revenue'],
      annotations: [
        { kind: 'band', axis: 'x', from: '2026-06-01', to: '2026-08-01', label: 'Summer campaign' },
        { kind: 'point', x: '2026-10-01', y: 175_000, label: 'Launch' },
      ],
    },
    result: monthlyRevenue,
  },
  {
    id: 'area',
    title: 'Stacked area chart',
    type: 'area',
    settings: { dimension: 'month', breakout: 'channel', measures: ['revenue'], stack: 'normal' },
    result: monthlyRevenue,
  },
  {
    id: 'area-percent',
    title: '100% stacked area',
    type: 'area',
    settings: { dimension: 'month', breakout: 'channel', measures: ['revenue'], stack: 'percent' },
    result: monthlyRevenue,
  },
  {
    id: 'combo',
    title: 'Combo: actual bars, target line',
    type: 'combo',
    settings: { dimension: 'month', measures: ['actual', 'target'], lineMeasures: ['target'] },
    result: actualVsTarget,
  },
  {
    id: 'pie',
    title: 'Pie chart',
    type: 'pie',
    settings: { dimension: 'device', measures: ['sessions'] },
    result: devices,
  },
  {
    id: 'donut',
    title: 'Donut chart',
    type: 'pie',
    settings: { dimension: 'device', measures: ['sessions'], donut: true },
    result: devices,
  },
  {
    id: 'scatter',
    title: 'Bubble chart',
    type: 'scatter',
    settings: {
      measures: ['spend', 'revenue'],
      size: 'customers',
      breakout: 'segment',
      dimension: 'campaign',
    },
    result: campaigns,
  },
  {
    id: 'funnel',
    title: 'Funnel',
    type: 'funnel',
    settings: { dimension: 'stage', measures: ['users'] },
    result: funnel,
  },
  {
    id: 'heatmap',
    title: 'Heatmap',
    type: 'heatmap',
    settings: { dimension: 'hour', breakout: 'weekday', measures: ['orders'], showValues: false },
    result: activity,
  },
  {
    id: 'map-choropleth',
    title: 'Map: revenue by country',
    type: 'map',
    settings: { mapMode: 'choropleth', dimension: 'country_code', measures: ['revenue'] },
    result: countries,
  },
  {
    id: 'map-points',
    title: 'Map: stores by city',
    type: 'map',
    settings: {
      mapMode: 'points',
      latitude: 'latitude',
      longitude: 'longitude',
      dimension: 'city',
      measures: ['stores'],
    },
    result: cities,
  },
  {
    id: 'sankey',
    title: 'Sankey diagram',
    type: 'sankey',
    settings: { source: 'source', targetColumn: 'target', measures: ['visits'] },
    result: flows,
  },
  {
    id: 'waterfall',
    title: 'Waterfall: revenue bridge',
    type: 'waterfall',
    settings: { dimension: 'step', measures: ['amount'] },
    result: bridge,
  },
  {
    id: 'treemap',
    title: 'Treemap',
    type: 'treemap',
    settings: { path: ['category', 'subcategory'], measures: ['revenue'] },
    result: catalog,
  },
  {
    id: 'pivot',
    title: 'Pivot table with colour scale',
    type: 'pivot',
    settings: {
      pivotRows: ['region'],
      pivotColumns: ['channel'],
      measures: ['revenue'],
      conditional: [{ kind: 'scale', column: 'revenue', scale: 'sequential' }],
    },
    result: byRegionChannel,
  },
  {
    id: 'table',
    title: 'Table with conditional formatting',
    type: 'table',
    settings: {
      conditional: [
        { kind: 'bar', column: 'amount' },
        { kind: 'threshold', column: 'margin', operator: '<', value: 0, status: 'critical' },
        { kind: 'threshold', column: 'margin', operator: '>=', value: 0.3, status: 'good' },
        { kind: 'threshold', column: 'paid', operator: '=', value: 'false', status: 'warning' },
      ],
    },
    result: orders,
  },
]

/** Results without settings, to show what the auto-picker chooses. */
export const AUTO_SAMPLES: { id: string; title: string; result: QueryResult }[] = [
  { id: 'auto-time', title: 'Revenue per month and channel', result: monthlyRevenue },
  { id: 'auto-category', title: 'Revenue per region', result: byRegion },
  { id: 'auto-single', title: 'A single number', result: nps },
  { id: 'auto-flows', title: 'Source and target', result: flows },
  { id: 'auto-country', title: 'Country codes', result: countries },
  { id: 'auto-scatter', title: 'Three measures', result: campaigns },
]
