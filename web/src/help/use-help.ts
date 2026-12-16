// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { useRouterState } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { setupStatusQueryOptions } from '@/api/auth'

import { guideUrl, helpTopicFor, type HelpTopic } from './topics'

export interface Help {
  topic: HelpTopic
  /** The guide page for the current screen, in the current language. */
  url: string
}

/**
 * The help for the current screen, or undefined when the screen has none or the
 * administrator turned help links off (KPIVIA_DOCS_URL=off). Only builds a link:
 * nothing is fetched from the documentation address.
 */
export function useHelp(): Help | undefined {
  const { i18n } = useTranslation()
  const pathname = useRouterState({ select: (s) => s.location.pathname })
  const { data: docsUrl } = useQuery({
    ...setupStatusQueryOptions,
    staleTime: Infinity,
    select: (status) => status.docsUrl,
  })
  const topic = helpTopicFor(pathname)
  if (!docsUrl || !topic) return undefined
  return { topic, url: guideUrl(docsUrl, topic.page, i18n.language) }
}
