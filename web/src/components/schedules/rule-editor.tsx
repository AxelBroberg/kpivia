// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Plus, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import type { ScheduleRule } from '@/api/schedules'
import { Field } from '@/components/auth/fields'
import { SelectField } from '@/components/datasources/source-form'
import { Button } from '@/components/ui/button'
import { WEEKDAYS, weekdayName } from '@/lib/schedule-rule'
import { cn } from '@/lib/utils'

const MONTH_DAYS = [...Array.from({ length: 31 }, (_, i) => i + 1), -1]
const WEEKS = [1, 2, 3, 4, -1] as const

/** A button that is on or off, for picking several days. */
function Toggle({
  pressed,
  onToggle,
  className,
  ...props
}: Omit<React.ComponentProps<'button'>, 'onToggle'> & {
  pressed: boolean
  onToggle: () => void
}) {
  return (
    <button
      type="button"
      aria-pressed={pressed}
      onClick={onToggle}
      className={cn(
        'h-9 rounded-md border text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring',
        pressed ? 'border-primary bg-primary text-primary-foreground' : 'hover:bg-muted',
        className,
      )}
      {...props}
    />
  )
}

const toggled = (list: number[], v: number) =>
  list.includes(v) ? list.filter((x) => x !== v) : [...list, v]

/** When a schedule runs: how often, on which days, at which times, until when. */
export function RuleEditor({
  rule,
  onChange,
}: {
  rule: ScheduleRule
  onChange: (next: ScheduleRule) => void
}) {
  const { t, i18n } = useTranslation()
  const set = (patch: Partial<ScheduleRule>) => {
    onChange({ ...rule, ...patch })
  }
  const weekdays = rule.weekdays ?? []
  const monthDays = rule.monthDays ?? []
  const nth = rule.monthWeekday
  return (
    <>
      <Field
        label={t(`schedules.rule.every.${rule.repeat}`)}
        type="number"
        min={1}
        max={366}
        required
        value={rule.every === 0 ? '' : rule.every}
        onChange={(e) => {
          set({ every: Number(e.target.value) })
        }}
      />
      {rule.repeat === 'weekly' && (
        <fieldset className="grid gap-2">
          <legend className="mb-2 text-sm font-medium">{t('schedules.rule.weekdays')}</legend>
          <div className="flex flex-wrap gap-1.5">
            {WEEKDAYS.map((d) => (
              <Toggle
                key={d}
                className="min-w-12 px-2"
                pressed={weekdays.includes(d)}
                onToggle={() => {
                  set({ weekdays: toggled(weekdays, d) })
                }}
              >
                {weekdayName(d, i18n.language)}
              </Toggle>
            ))}
          </div>
        </fieldset>
      )}
      {rule.repeat === 'monthly' && (
        <>
          <SelectField
            label={t('schedules.rule.monthlyBy')}
            value={nth ? 'weekday' : 'days'}
            onChange={(e) => {
              set(
                e.target.value === 'weekday'
                  ? { monthDays: undefined, monthWeekday: { week: -1, weekday: 5 } }
                  : { monthDays: [1], monthWeekday: undefined },
              )
            }}
          >
            <option value="days">{t('schedules.rule.byDays')}</option>
            <option value="weekday">{t('schedules.rule.byWeekday')}</option>
          </SelectField>
          {nth ? (
            <div className="grid grid-cols-2 gap-4">
              <SelectField
                label={t('schedules.rule.whichWeek')}
                value={nth.week}
                onChange={(e) => {
                  set({ monthWeekday: { ...nth, week: Number(e.target.value) } })
                }}
              >
                {WEEKS.map((w) => (
                  <option key={w} value={w}>
                    {t(`schedules.rule.week.${String(w) as '1'}`)}
                  </option>
                ))}
              </SelectField>
              <SelectField
                label={t('schedules.rule.weekday')}
                value={nth.weekday}
                onChange={(e) => {
                  set({ monthWeekday: { ...nth, weekday: Number(e.target.value) } })
                }}
              >
                {WEEKDAYS.map((d) => (
                  <option key={d} value={d}>
                    {weekdayName(d, i18n.language, 'long')}
                  </option>
                ))}
              </SelectField>
            </div>
          ) : (
            <fieldset>
              <legend className="mb-2 text-sm font-medium">{t('schedules.rule.monthDays')}</legend>
              <div className="grid grid-cols-7 gap-1">
                {MONTH_DAYS.map((d) => (
                  <Toggle
                    key={d}
                    className={d === -1 ? 'col-span-4' : undefined}
                    pressed={monthDays.includes(d)}
                    onToggle={() => {
                      set({ monthDays: toggled(monthDays, d) })
                    }}
                  >
                    {d === -1 ? t('schedules.rule.lastDay') : d}
                  </Toggle>
                ))}
              </div>
            </fieldset>
          )}
        </>
      )}
      <fieldset>
        <legend className="mb-2 text-sm font-medium">{t('schedules.rule.times')}</legend>
        <div className="flex flex-wrap items-center gap-2">
          {rule.times.map((time, i) => (
            <span key={i} className="flex items-center gap-1">
              <input
                type="time"
                required
                aria-label={t('schedules.rule.time', { number: i + 1 })}
                className="h-9 rounded-md border border-input bg-transparent px-2 text-base md:text-sm"
                value={time}
                onChange={(e) => {
                  set({ times: rule.times.map((x, j) => (j === i ? e.target.value : x)) })
                }}
              />
              {rule.times.length > 1 && (
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label={t('schedules.rule.removeTime', { time })}
                  onClick={() => {
                    set({ times: rule.times.filter((_, j) => j !== i) })
                  }}
                >
                  <X aria-hidden="true" />
                </Button>
              )}
            </span>
          ))}
          {rule.times.length < 24 && (
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => {
                set({ times: [...rule.times, '12:00'] })
              }}
            >
              <Plus aria-hidden="true" />
              {t('schedules.rule.addTime')}
            </Button>
          )}
        </div>
      </fieldset>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field
          label={t('schedules.rule.start')}
          type="date"
          value={rule.start ?? ''}
          onChange={(e) => {
            set({ start: e.target.value || undefined })
          }}
        />
        <Field
          label={t('schedules.rule.end')}
          type="date"
          value={rule.end ?? ''}
          min={rule.start}
          onChange={(e) => {
            set({ end: e.target.value || undefined })
          }}
        />
      </div>
    </>
  )
}
