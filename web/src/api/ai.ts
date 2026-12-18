// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { queryOptions } from '@tanstack/react-query'

import { api, unwrap } from './client'
import type { components } from './schema.gen'

export type AiQuestionResponse = components['schemas']['AiQuestionResponse']

/** Whether the AI assistant is on, and where questions go. Off unless an administrator enables it. */
export const aiStatusQueryOptions = queryOptions({
  queryKey: ['ai', 'status'],
  queryFn: async ({ signal }) => unwrap(await api.GET('/api/v1/ai/status', { signal })),
  staleTime: 5 * 60_000,
})

/** Turns a question into a semantic query; nothing runs until the person runs it. */
export async function askAiQuestion(question: string): Promise<AiQuestionResponse> {
  return unwrap(await api.POST('/api/v1/ai/question', { body: { question } }))
}

export type AiExplainResponse = components['schemas']['AiExplainResponse']

/** Summarises the results of up to 12 queries; sends rows, so it is a separate opt-in. */
export async function explainAiResults(
  title: string,
  items: components['schemas']['AiExplainRequest']['items'],
): Promise<AiExplainResponse> {
  return unwrap(await api.POST('/api/v1/ai/explain', { body: { title, items } }))
}
