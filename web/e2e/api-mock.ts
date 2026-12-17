// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'

import type { Page, Route } from '@playwright/test'
import { parse } from 'yaml'

/**
 * In-browser API for the tablet tests. Every /api/ request is answered from
 * these fixtures, so the suite needs neither the Go server nor a database and
 * is deterministic. Unknown GETs answer an empty list; unknown writes succeed.
 */

const now = '2026-02-01T09:00:00Z'
const uid = (n: number) => `0190f2f0-0000-7000-8000-${String(n).padStart(12, '0')}`

export const ids = {
  user: uid(1),
  dashboard: uid(0xd1),
  question: uid(0xa1),
  model: uid(0xb1),
  source: uid(0xc1),
  kpiDashboard: uid(0xd2),
}

const user = {
  id: ids.user,
  kind: 'user',
  email: 'ada@example.com',
  displayName: 'Ada Lovelace',
  status: 'active',
  hasPassword: true,
  mfaEnabled: true,
  createdAt: now,
}

const session = {
  user,
  csrfToken: 'csrf',
  authMethod: 'password',
  authenticatedAt: now,
}

const meta = { createdBy: ids.user, updatedBy: ids.user, createdAt: now, updatedAt: now }

const dashboardItem = {
  id: ids.dashboard,
  kind: 'dashboard',
  collectionId: null,
  name: 'Sales overview',
  description: 'Revenue, orders and regional split',
  version: 3,
  ...meta,
}

const dashboard = {
  ...dashboardItem,
  definition: {
    schemaVersion: 1,
    tabs: [
      { id: 't1', name: 'Overview' },
      { id: 't2', name: 'Details' },
    ],
    cards: [
      {
        id: 'c1',
        tab: 't1',
        type: 'text',
        title: 'Notes',
        markdown: '# Quarter in review\n\nRevenue is **up 12 %**.',
        x: 0,
        y: 0,
        w: 12,
        h: 3,
      },
      {
        id: 'c2',
        tab: 't1',
        type: 'text',
        title: 'Targets',
        markdown: 'Target: 1.2 M',
        x: 0,
        y: 3,
        w: 6,
        h: 4,
      },
      {
        id: 'c3',
        tab: 't1',
        type: 'text',
        title: 'Risks',
        markdown: 'Supply delays in **Q3**.',
        x: 6,
        y: 3,
        w: 6,
        h: 4,
      },
    ],
  },
}

/** One narrow KPI card showing a long number: the case that used to be cut off. */
const kpiDashboard = {
  ...dashboardItem,
  id: ids.kpiDashboard,
  name: 'Key figures',
  definition: {
    schemaVersion: 1,
    tabs: [{ id: 't1', name: 'Overview' }],
    cards: [
      { id: 'k1', tab: 't1', type: 'question', questionId: ids.question, x: 0, y: 0, w: 3, h: 3 },
      { id: 'k2', tab: 't1', type: 'question', questionId: ids.question, x: 3, y: 0, w: 6, h: 3 },
    ],
  },
}

const kpiQuestion = {
  id: ids.question,
  kind: 'question',
  collectionId: null,
  name: 'Total revenue',
  description: '',
  version: 1,
  ...meta,
  definition: {
    kind: 'sql',
    dataSourceId: ids.source,
    sql: 'select 1',
    visualisation: { type: 'kpi', settings: { measures: ['revenue'] } },
  },
}

const kpiResult = {
  columns: [{ name: 'revenue', type: 'decimal' }],
  data: [[1234567890.12]],
  rowCount: 1,
  truncated: false,
}

const dataSource = {
  id: ids.source,
  name: 'Warehouse',
  kind: 'postgres',
  status: 'ok',
  ...meta,
}

const list = (items: unknown[]) => ({ items })

// ---- schema-driven defaults -------------------------------------------------
// Anything without a hand-written fixture is generated from api/openapi.yaml,
// so every screen gets a response of the right shape.

type Schema = Record<string, unknown>
const spec = parse(
  readFileSync(fileURLToPath(new URL('../../api/openapi.yaml', import.meta.url)), 'utf8'),
) as {
  paths: Record<string, Record<string, Schema>>
  components: { schemas: Record<string, Schema> }
}

function resolve(schema: Schema): Schema {
  const ref = schema.$ref as string | undefined
  if (!ref) return schema
  return resolve(spec.components.schemas[ref.split('/').pop() ?? ''] ?? {})
}

function sample(input: Schema, depth = 0, name = ''): unknown {
  if (depth > 6) return null
  const schema = resolve(input)
  if (schema.example !== undefined) return schema.example
  if (Array.isArray(schema.enum)) return schema.enum[0]
  if (Array.isArray(schema.allOf)) {
    return Object.assign({}, ...(schema.allOf as Schema[]).map((s) => sample(s, depth + 1, name)))
  }
  for (const key of ['oneOf', 'anyOf'] as const) {
    const options = schema[key] as Schema[] | undefined
    if (options?.[0]) return sample(options[0], depth + 1, name)
  }
  switch (schema.type) {
    case 'array':
      return depth > 3 ? [] : [sample((schema.items ?? {}) as Schema, depth + 1, name)]
    case 'object':
    case undefined: {
      const out: Record<string, unknown> = {}
      const props = (schema.properties ?? {}) as Record<string, Schema>
      for (const [key, value] of Object.entries(props)) out[key] = sample(value, depth + 1, key)
      return out
    }
    case 'integer':
    case 'number':
      return typeof schema.minimum === 'number' ? Math.max(schema.minimum, 1) : 1
    case 'boolean':
      return false
    default: {
      switch (schema.format) {
        case 'uuid':
          return uid(0x500 + (depth << 4) + name.length)
        case 'date-time':
          return now
        case 'date':
          return '2026-02-01'
        case 'email':
          return 'ada@example.com'
        case 'uri':
          return 'https://example.com'
        default:
          return name ? `Sample ${name}` : 'Sample'
      }
    }
  }
}

const templates = Object.entries(spec.paths).map(([path, ops]) => ({
  ops,
  pattern: new RegExp(`^${path.replace(/\{[^}]+\}/g, '[^/]+')}$`),
}))

function generated(method: string, path: string): unknown {
  const op = templates.find((t) => t.pattern.test(path))?.ops[method.toLowerCase()] as
    { responses?: Record<string, Schema> } | undefined
  const response = op?.responses?.['200'] ?? op?.responses?.['201']
  const content = (response?.content as Record<string, { schema?: Schema }> | undefined)?.[
    'application/json'
  ]
  if (!content?.schema) return method === 'GET' ? list([]) : {}
  return sample(content.schema)
}

// ---- fixtures ---------------------------------------------------------------

function respond(
  method: string,
  path: string,
  signedOut: boolean,
): { status?: number; body: unknown } {
  const get = method === 'GET'
  if (path === '/api/v1/auth/session') {
    return signedOut
      ? { status: 401, body: { title: 'Unauthorized', status: 401 } }
      : { body: session }
  }
  if (path === '/api/v1/auth/setup') return { body: { required: false } }
  if (path === '/api/v1/content') return { body: list([dashboardItem]) }
  if (path === '/api/v1/dashboards') return { body: list([dashboardItem]) }
  if (path === `/api/v1/dashboards/${ids.dashboard}`) {
    return { body: get ? dashboard : { ...dashboard, version: 4 } }
  }
  if (path === `/api/v1/dashboards/${ids.kpiDashboard}`) return { body: kpiDashboard }
  if (path === `/api/v1/questions/${ids.question}`) return { body: kpiQuestion }
  if (path === '/api/v1/queries' && method === 'POST') return { body: kpiResult }
  if (/^\/api\/v1\/questions\/[^/]+\/run$/.test(path) && method === 'POST') {
    return { body: kpiResult }
  }
  if (/^\/api\/v1\/dashboards\/[^/]+\/cards\/[^/]+\/run$/.test(path) && method === 'POST') {
    return { body: kpiResult }
  }
  if (/^\/api\/v1\/dashboards\/[^/]+\/offline$/.test(path) && get) {
    return {
      body: {
        enabled: true,
        allowRestricted: false,
        restricted: false,
        allowed: true,
        retentionSeconds: 3600,
      },
    }
  }
  if (path === '/api/v1/datasources') return { body: list([dataSource]) }
  return { body: generated(method, path) }
}

export interface MockApi {
  /** Requests made, for diagnostics. */
  requests: string[]
}

export async function mockApi(page: Page, options: { signedOut?: boolean } = {}): Promise<MockApi> {
  const state: MockApi = { requests: [] }
  await page.route('**/api/**', async (route: Route) => {
    const request = route.request()
    const url = new URL(request.url())
    state.requests.push(`${request.method()} ${url.pathname}`)
    const { status = 200, body } = respond(
      request.method(),
      url.pathname,
      options.signedOut ?? false,
    )
    await route.fulfill({
      status,
      contentType: 'application/json',
      body: JSON.stringify(body),
    })
  })
  return state
}
