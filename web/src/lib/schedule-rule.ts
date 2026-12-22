// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/** Helpers for schedule rules: names of days and a one-line description. */

import type { TFunction } from 'i18next'

import type { ScheduleRule } from '@/api/schedules'

/** Monday first, as the values the server uses (0 is Sunday). */
export const WEEKDAYS = [1, 2, 3, 4, 5, 6, 0] as const

export function weekdayName(day: number, lang: string, width: 'short' | 'long' = 'short') {
  // 4 January 2026 is a Sunday.
  return new Intl.DateTimeFormat(lang, { weekday: width, timeZone: 'UTC' }).format(
    Date.UTC(2026, 0, 4 + day),
  )
}

export const NEW_RULE: ScheduleRule = {
  repeat: 'weekly',
  every: 1,
  weekdays: [1],
  times: ['08:00'],
}

/** For example "Every 2 weeks: Mon, Thu at 08:00, 16:30, until 2027-01-31". */
export function describeRule(rule: ScheduleRule, t: TFunction, lang: string): string {
  const count = rule.every
  let text = t(`schedules.rule.summary.${rule.repeat}`, { count })
  const days = rule.weekdays ?? []
  if (rule.repeat === 'weekly') {
    text += `: ${WEEKDAYS.filter((d) => days.includes(d))
      .map((d) => weekdayName(d, lang))
      .join(', ')}`
  }
  if (rule.repeat === 'monthly') {
    const nth = rule.monthWeekday
    text += nth
      ? `: ${t(`schedules.rule.week.${String(nth.week) as '1'}`)} ${weekdayName(nth.weekday, lang, 'long')}`
      : `: ${(rule.monthDays ?? [])
          .map((d) => (d === -1 ? t('schedules.rule.lastDay') : String(d)))
          .join(', ')}`
  }
  text += ` ${t('schedules.rule.at', { times: rule.times.join(', ') })}`
  if (rule.start) text += `, ${t('schedules.rule.from', { date: rule.start })}`
  if (rule.end) text += `, ${t('schedules.rule.until', { date: rule.end })}`
  return text
}
