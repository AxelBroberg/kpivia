// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import createClient from 'openapi-fetch'

import type { components, paths } from './schema.gen'

export type Problem = components['schemas']['Problem']

/** Error thrown for non-2xx API responses, carrying the RFC 9457 problem details. */
export class ApiError extends Error {
  readonly status: number
  readonly problem: Problem | undefined

  constructor(status: number, problem?: Problem) {
    super(problem?.detail ?? problem?.title ?? `Request failed with status ${String(status)}`)
    this.name = 'ApiError'
    this.status = status
    this.problem = problem
  }
}

/**
 * Typed client for the Kpivia API, generated from api/openapi.yaml
 * (`pnpm gen:api`). Requests are same-origin; in development Vite proxies
 * them to the Go server.
 */
export const api = createClient<paths>({
  baseUrl: globalThis.location.origin,
  // Resolve fetch per request so tests can stub globalThis.fetch.
  fetch: (request) => globalThis.fetch(request),
  credentials: 'same-origin',
})

function isProblem(value: unknown): value is Problem {
  return typeof value === 'object' && value !== null && 'status' in value && 'title' in value
}

/** Unwraps an openapi-fetch result, throwing ApiError on failure. */
export function unwrap<T>(result: { data?: T; error?: unknown; response: Response }): T {
  if (result.error !== undefined || result.data === undefined) {
    throw new ApiError(result.response.status, isProblem(result.error) ? result.error : undefined)
  }
  return result.data
}

/** Checks an openapi-fetch result that has no body (204), throwing ApiError on failure. */
export function expectOk(result: { error?: unknown; response: Response }): void {
  if (result.error !== undefined || !result.response.ok) {
    throw new ApiError(result.response.status, isProblem(result.error) ? result.error : undefined)
  }
}
