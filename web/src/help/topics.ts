// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/** Tips that exist in the catalogue under `help.tips`. */
export const TIP_KEYS = {
  builder: 'help.tips.builder',
  sql: 'help.tips.sql',
  analysis: 'help.tips.analysis',
  dashboards: 'help.tips.dashboards',
  dataSources: 'help.tips.dataSources',
  schedules: 'help.tips.schedules',
  extracts: 'help.tips.extracts',
  lineage: 'help.tips.lineage',
  apps: 'help.tips.apps',
} as const

export type TipId = keyof typeof TIP_KEYS

/** A user guide page (file name without extension) and an optional first-use tip. */
export interface HelpTopic {
  /** Page of the user guide, for example `asking-questions`. */
  page: string
  /** Id of the tip text; screens without a tip only get the help button. */
  tip?: TipId
}

/** Longest matching prefix wins. */
const TOPICS: readonly (readonly [prefix: string, topic: HelpTopic])[] = [
  ['/explore/builder', { page: 'asking-questions', tip: 'builder' }],
  ['/explore/sql', { page: 'sql-editor', tip: 'sql' }],
  ['/explore', { page: 'asking-questions' }],
  ['/analysis', { page: 'spreadsheet-analysis', tip: 'analysis' }],
  ['/dashboards', { page: 'dashboards', tip: 'dashboards' }],
  ['/collections', { page: 'concepts' }],
  ['/charts', { page: 'asking-questions' }],
  ['/data-sources', { page: 'connecting-data', tip: 'dataSources' }],
  ['/models', { page: 'concepts' }],
  ['/schedules', { page: 'reports-and-alerts', tip: 'schedules' }],
  ['/extracts', { page: 'extracts', tip: 'extracts' }],
  ['/lineage', { page: 'lineage', tip: 'lineage' }],
  ['/apps', { page: 'data-apps', tip: 'apps' }],
  ['/account', { page: 'signing-in' }],
  ['/', { page: 'getting-started' }],
]

const BY_LENGTH = [...TOPICS].sort((a, b) => b[0].length - a[0].length)

/** The help topic of a route, or undefined for screens without one (admin, embedded pages). */
export function helpTopicFor(pathname: string): HelpTopic | undefined {
  if (pathname === '/') return TOPICS[TOPICS.length - 1]?.[1]
  const hit = BY_LENGTH.find(
    ([prefix]) => prefix !== '/' && (pathname === prefix || pathname.startsWith(`${prefix}/`)),
  )
  return hit?.[1]
}

/**
 * Address of a guide page. The guide has English pages and Swedish pages under
 * `sv/`; every other language reads the English ones.
 */
export function guideUrl(base: string, page: string, language: string): string {
  const root = base.replace(/\/+$/, '')
  return language === 'sv' ? `${root}/sv/${page}` : `${root}/${page}`
}
