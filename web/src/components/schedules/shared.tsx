// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { X } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ApiError } from '@/api/client'
import { questionQueryOptions } from '@/api/content'
import {
  channelsQueryOptions,
  questionChoicesQueryOptions,
  type ScheduleRule,
  type SubscriptionRecipient,
} from '@/api/schedules'
import { Field } from '@/components/auth/fields'
import { SelectField } from '@/components/datasources/source-form'
import { Label } from '@/components/ui/label'
import { CRON_PRESETS, presetFor, timeZones } from '@/lib/cron-presets'
import { NEW_RULE } from '@/lib/schedule-rule'
import { cn } from '@/lib/utils'

import { useScheduleAccess } from './access'
import { RuleEditor } from './rule-editor'

/** Problem details of a failed request; 422 details say what to fix. */
export function ProblemError({ error }: { error: unknown }) {
  const { t } = useTranslation()
  if (!error) return null
  let message = error instanceof Error ? error.message : ''
  if (error instanceof ApiError) {
    const { problem } = error
    message = problem?.detail ?? problem?.title ?? message
    if (error.status === 422 && problem?.detail && problem.title !== problem.detail) {
      message = `${problem.title}: ${problem.detail}`
    }
  }
  return (
    <p role="alert" className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">
      {t('schedules.error', { message })}
    </p>
  )
}

export const checkboxClass =
  'size-4 rounded border border-input accent-primary focus-visible:ring-[3px] focus-visible:ring-ring/50'

export function CheckboxField({
  label,
  hint,
  warning,
  ...props
}: Omit<React.ComponentProps<'input'>, 'type'> & {
  label: string
  hint?: string
  warning?: string
}) {
  const id = useId()
  const descriptionId = `${id}-desc`
  const description = warning ?? hint
  return (
    <div className="grid gap-1.5">
      <div className="flex items-center gap-2">
        <input
          id={id}
          type="checkbox"
          className={checkboxClass}
          aria-describedby={description ? descriptionId : undefined}
          {...props}
        />
        <Label htmlFor={id}>{label}</Label>
      </div>
      {description && (
        <p
          id={descriptionId}
          className={cn('text-xs', warning ? 'text-warning' : 'text-muted-foreground')}
        >
          {description}
        </p>
      )}
    </div>
  )
}

export function TextareaField({
  label,
  className,
  ...props
}: React.ComponentProps<'textarea'> & { label: string }) {
  const id = useId()
  return (
    <div className="grid gap-2">
      <Label htmlFor={id}>{label}</Label>
      <textarea
        id={id}
        rows={3}
        className={cn(
          'min-h-16 w-full rounded-md border border-input bg-transparent px-3 py-2 text-base shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 md:text-sm dark:bg-input/30',
          className,
        )}
        {...props}
      />
    </div>
  )
}

/** Picks a saved question; when editing, shows the fixed one instead. */
export function QuestionPicker({
  value,
  onChange,
  fixed,
}: {
  value: string
  onChange: (id: string, name: string) => void
  /** Editing: the target cannot be changed. */
  fixed?: boolean
}) {
  const { t } = useTranslation()
  const [filter, setFilter] = useState('')
  const choices = useQuery({ ...questionChoicesQueryOptions(filter), enabled: !fixed })
  const current = useQuery({ ...questionQueryOptions(value), enabled: !!fixed && !!value })

  if (fixed) {
    return (
      <div className="grid gap-1">
        <span className="text-sm font-medium">{t('schedules.form.question')}</span>
        <span className="text-sm">{current.data?.name ?? value}</span>
        <span className="text-xs text-muted-foreground">{t('schedules.form.questionFixed')}</span>
      </div>
    )
  }
  const items = choices.data ?? []
  return (
    <div className="grid gap-2">
      <Field
        label={t('schedules.form.questionSearch')}
        type="search"
        value={filter}
        onChange={(e) => {
          setFilter(e.target.value)
        }}
      />
      <SelectField
        label={t('schedules.form.question')}
        value={value}
        required
        onChange={(e) => {
          const id = e.target.value
          onChange(id, items.find((q) => q.id === id)?.name ?? '')
        }}
      >
        <option value="">{t('schedules.form.questionPlaceholder')}</option>
        {items.map((q) => (
          <option key={q.id} value={q.id}>
            {q.collectionName ? `${q.name} (${q.collectionName})` : q.name}
          </option>
        ))}
      </SelectField>
    </div>
  )
}

/** What a form holds of its schedule: a cron expression or a rule. */
export interface When {
  cron?: string
  rule?: ScheduleRule
  timezone: string
}

/**
 * Simple presets, with everything else behind "Custom": days, weeks or months
 * with their days and times, or a cron expression.
 */
export function ScheduleFields({
  cron = '',
  rule,
  timezone,
  allowRule = false,
  onChange,
}: When & {
  /** Offer rules; without it, custom is a cron expression only. */
  allowRule?: boolean
  onChange: (next: When) => void
}) {
  const { t } = useTranslation()
  const [custom, setCustom] = useState(() => !!rule || presetFor(cron) === 'custom')
  const selected = custom ? 'custom' : presetFor(cron)
  const zones = timeZones(timezone)
  const pickRule = (next: ScheduleRule) => {
    onChange({ cron: undefined, rule: next, timezone })
  }
  const pickCron = (next: string) => {
    onChange({ cron: next, rule: undefined, timezone })
  }
  return (
    <div className="grid gap-4">
      <div className="grid gap-4 sm:grid-cols-2">
        <SelectField
          label={t('schedules.form.schedule')}
          value={selected}
          onChange={(e) => {
            const id = e.target.value
            if (id === 'custom') {
              setCustom(true)
              if (allowRule) pickRule(NEW_RULE)
              return
            }
            setCustom(false)
            const preset = CRON_PRESETS.find((p) => p.id === id)
            if (preset) pickCron(preset.cron)
          }}
        >
          {CRON_PRESETS.map((p) => (
            <option key={p.id} value={p.id}>
              {t(`schedules.presets.${p.id}`)}
            </option>
          ))}
          <option value="custom">{t('schedules.presets.custom')}</option>
        </SelectField>
        <SelectField
          label={t('schedules.form.timezone')}
          value={timezone}
          onChange={(e) => {
            onChange({ cron: rule ? undefined : cron, rule, timezone: e.target.value })
          }}
        >
          {zones.map((z) => (
            <option key={z} value={z}>
              {z}
            </option>
          ))}
        </SelectField>
      </div>
      {custom && allowRule && (
        <SelectField
          label={t('schedules.rule.repeat')}
          value={rule?.repeat ?? 'cron'}
          onChange={(e) => {
            const repeat = e.target.value as ScheduleRule['repeat'] | 'cron'
            if (repeat === 'cron') {
              pickCron('0 8 * * 1')
              return
            }
            pickRule({
              ...NEW_RULE,
              times: rule?.times ?? NEW_RULE.times,
              start: rule?.start,
              end: rule?.end,
              repeat,
              weekdays: repeat === 'weekly' ? [1] : undefined,
              monthDays: repeat === 'monthly' ? [1] : undefined,
            })
          }}
        >
          {(['daily', 'weekly', 'monthly', 'cron'] as const).map((r) => (
            <option key={r} value={r}>
              {t(`schedules.rule.repeats.${r}`)}
            </option>
          ))}
        </SelectField>
      )}
      {custom &&
        (rule ? (
          <RuleEditor rule={rule} onChange={pickRule} />
        ) : (
          <Field
            label={t('schedules.form.cron')}
            hint={t('schedules.form.cronHint')}
            value={cron}
            className="font-mono"
            autoComplete="off"
            spellCheck={false}
            required
            onChange={(e) => {
              pickCron(e.target.value)
            }}
          />
        ))}
    </div>
  )
}

const EMAIL = /^[^\s@,;<>]+@[^\s@,;<>]+$/

/**
 * Who gets a report or alert: email addresses, typed or pasted several at a
 * time, and chat channels if there are any.
 */
export function RecipientsEditor({
  recipients,
  onChange,
  max,
}: {
  recipients: SubscriptionRecipient[]
  onChange: (next: SubscriptionRecipient[]) => void
  max: number
}) {
  const { t } = useTranslation()
  const { settings, users } = useScheduleAccess()
  const channels = useQuery(channelsQueryOptions)
  const emailOn = settings.data?.emailEnabled === true
  const [text, setText] = useState('')
  const [rejected, setRejected] = useState(false)
  const listId = useId()

  const userOf = (id?: string) => users.find((u) => u.id === id)
  const label = (r: SubscriptionRecipient): string => {
    if (r.kind === 'email') return r.email ?? ''
    if (r.kind === 'user') return userOf(r.userId)?.email ?? r.label ?? r.userId ?? ''
    return r.label ?? channels.data?.find((c) => c.id === r.channelId)?.name ?? r.channelId ?? ''
  }

  // Adds every address in value; what is not one stays in the field.
  const add = (value: string) => {
    const next = [...recipients]
    const left: string[] = []
    const have = new Set(next.map((r) => label(r).toLowerCase()))
    // "Ada <ada@example.com>" is what mail programs copy.
    const tokens = value
      .replace(/[^,;<\n]*<([^<>]*)>/g, ' $1 ')
      .split(/[\s,;]+/)
      .filter(Boolean)
    for (const token of tokens) {
      const user = users.find((u) => u.email.toLowerCase() === token.toLowerCase())
      // Without outgoing email only people with an account can be chosen.
      if (next.length >= max || !EMAIL.test(token) || (!emailOn && !user)) {
        left.push(token)
      } else if (!have.has(token.toLowerCase())) {
        have.add(token.toLowerCase())
        next.push(emailOn ? { kind: 'email', email: token } : { kind: 'user', userId: user?.id })
      }
    }
    setText(left.join(' '))
    setRejected(left.length > 0)
    if (next.length !== recipients.length) onChange(next)
  }

  const unused = (channels.data ?? []).filter((c) => !recipients.some((r) => r.channelId === c.id))

  return (
    <fieldset className="grid gap-3">
      <legend className="text-sm font-medium">{t('schedules.form.recipients')}</legend>
      {recipients.length > 0 && (
        <ul className="flex flex-wrap gap-2">
          {recipients.map((r, i) => (
            <li
              key={`${r.kind}-${label(r)}-${String(i)}`}
              className="flex items-center gap-1 rounded-full border bg-muted px-2 py-0.5 text-xs"
            >
              {r.kind === 'channel' && (
                <span className="text-muted-foreground">
                  {t('schedules.recipientKind.channel')}:
                </span>
              )}
              <span>{label(r)}</span>
              <button
                type="button"
                className="rounded-full p-0.5 hover:bg-background focus-visible:ring-2 focus-visible:ring-ring"
                aria-label={t('schedules.form.removeRecipient', { name: label(r) })}
                onClick={() => {
                  onChange(recipients.filter((_, j) => j !== i))
                }}
              >
                <X aria-hidden="true" className="size-3" />
              </button>
            </li>
          ))}
        </ul>
      )}
      <Field
        label={t('schedules.form.recipientEmail')}
        hint={t(emailOn ? 'schedules.form.emailsHint' : 'schedules.form.accountsHint')}
        type="text"
        inputMode="email"
        list={listId}
        value={text}
        autoComplete="off"
        spellCheck={false}
        onChange={(e) => {
          const v = e.target.value
          setRejected(false)
          if (/[,;]$/.test(v)) add(v)
          else setText(v)
        }}
        onPaste={(e) => {
          const pasted = e.clipboardData.getData('text')
          if (!/[\s,;]/.test(pasted.trim())) return
          e.preventDefault()
          add(`${text} ${pasted}`)
        }}
        onBlur={() => {
          if (text) add(text)
        }}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault()
            add(text)
          }
        }}
      />
      <datalist id={listId}>
        {users.map((u) => (
          <option key={u.id} value={u.email}>
            {u.displayName}
          </option>
        ))}
      </datalist>
      {rejected && (
        <p role="alert" className="text-sm text-destructive">
          {t(emailOn ? 'schedules.form.badEmail' : 'schedules.form.noSuchAccount')}
        </p>
      )}
      {unused.length > 0 && (
        <SelectField
          label={t('schedules.form.recipientChannel')}
          value=""
          onChange={(e) => {
            if (e.target.value) {
              onChange([...recipients, { kind: 'channel', channelId: e.target.value }])
            }
          }}
        >
          <option value="">{t('schedules.form.choose')}</option>
          {unused.map((c) => (
            <option key={c.id} value={c.id}>
              {c.name}
            </option>
          ))}
        </SelectField>
      )}
    </fieldset>
  )
}

/** Opt-in notice shown with the send-as-owner checkbox. */
export function SendAsOwnerField({
  checked,
  onChange,
}: {
  checked: boolean
  onChange: (value: boolean) => void
}) {
  const { t } = useTranslation()
  return (
    <CheckboxField
      label={t('schedules.form.sendAsOwner')}
      warning={t('schedules.form.sendAsOwnerWarning')}
      checked={checked}
      onChange={(e) => {
        onChange(e.target.checked)
      }}
    />
  )
}
