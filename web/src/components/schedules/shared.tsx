// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { Plus, X } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ApiError } from '@/api/client'
import { questionQueryOptions } from '@/api/content'
import {
  channelsQueryOptions,
  questionChoicesQueryOptions,
  type SubscriptionRecipient,
} from '@/api/schedules'
import { Field } from '@/components/auth/fields'
import { SelectField } from '@/components/datasources/source-form'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { CRON_PRESETS, presetFor, timeZones } from '@/lib/cron-presets'
import { cn } from '@/lib/utils'

import { useScheduleAccess } from './access'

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

/** Cron presets plus custom text, and an IANA time zone. */
export function ScheduleFields({
  cron,
  timezone,
  onChange,
}: {
  cron: string
  timezone: string
  onChange: (next: { cron: string; timezone: string }) => void
}) {
  const { t } = useTranslation()
  const [custom, setCustom] = useState(() => presetFor(cron) === 'custom')
  const selected = custom ? 'custom' : presetFor(cron)
  const zones = timeZones(timezone)
  return (
    <div className="grid gap-4 sm:grid-cols-2">
      <SelectField
        label={t('schedules.form.schedule')}
        value={selected}
        onChange={(e) => {
          const id = e.target.value
          if (id === 'custom') {
            setCustom(true)
            return
          }
          setCustom(false)
          const preset = CRON_PRESETS.find((p) => p.id === id)
          if (preset) onChange({ cron: preset.cron, timezone })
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
          onChange({ cron, timezone: e.target.value })
        }}
      >
        {zones.map((z) => (
          <option key={z} value={z}>
            {z}
          </option>
        ))}
      </SelectField>
      {custom && (
        <div className="sm:col-span-2">
          <Field
            label={t('schedules.form.cron')}
            hint={t('schedules.form.cronHint')}
            value={cron}
            className="font-mono"
            autoComplete="off"
            spellCheck={false}
            required
            onChange={(e) => {
              onChange({ cron: e.target.value, timezone })
            }}
          />
        </div>
      )}
    </div>
  )
}

/** Recipients of a report or alert: users, e-mail addresses and channels. */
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
  const { settings, canListUsers, users } = useScheduleAccess()
  const channels = useQuery(channelsQueryOptions)
  const kinds: SubscriptionRecipient['kind'][] = [
    ...(canListUsers ? (['user'] as const) : []),
    ...(settings.data?.emailEnabled ? (['email'] as const) : []),
    ...((channels.data?.length ?? 0) > 0 ? (['channel'] as const) : []),
  ]
  const [kind, setKind] = useState<SubscriptionRecipient['kind']>('email')
  const [value, setValue] = useState('')
  const active = kinds.includes(kind) ? kind : kinds[0]

  const label = (r: SubscriptionRecipient): string => {
    if (r.label) return r.label
    if (r.kind === 'email') return r.email ?? ''
    if (r.kind === 'user')
      return users.find((u) => u.id === r.userId)?.displayName ?? r.userId ?? ''
    return channels.data?.find((c) => c.id === r.channelId)?.name ?? r.channelId ?? ''
  }

  const add = () => {
    const v = value.trim()
    if (!v || !active) return
    const next: SubscriptionRecipient =
      active === 'user'
        ? { kind: 'user', userId: v }
        : active === 'email'
          ? { kind: 'email', email: v }
          : { kind: 'channel', channelId: v }
    onChange([...recipients, next])
    setValue('')
  }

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
              <span className="text-muted-foreground">
                {t(`schedules.recipientKind.${r.kind}`)}:
              </span>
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
      {active ? (
        <div className="grid gap-3 sm:grid-cols-[10rem_1fr_auto] sm:items-end">
          <SelectField
            label={t('schedules.form.recipientKind')}
            value={active}
            onChange={(e) => {
              setKind(e.target.value as SubscriptionRecipient['kind'])
              setValue('')
            }}
          >
            {kinds.map((k) => (
              <option key={k} value={k}>
                {t(`schedules.recipientKind.${k}`)}
              </option>
            ))}
          </SelectField>
          {active === 'email' ? (
            <Field
              label={t('schedules.form.recipientEmail')}
              type="email"
              value={value}
              autoComplete="off"
              onChange={(e) => {
                setValue(e.target.value)
              }}
              onKeyDown={(e) => {
                if (e.key === 'Enter') {
                  e.preventDefault()
                  add()
                }
              }}
            />
          ) : (
            <SelectField
              label={t(
                active === 'user'
                  ? 'schedules.form.recipientUser'
                  : 'schedules.form.recipientChannel',
              )}
              value={value}
              onChange={(e) => {
                setValue(e.target.value)
              }}
            >
              <option value="">{t('schedules.form.choose')}</option>
              {active === 'user'
                ? users
                    .filter((u) => u.status === 'active')
                    .map((u) => (
                      <option key={u.id} value={u.id}>
                        {u.displayName} ({u.email})
                      </option>
                    ))
                : (channels.data ?? []).map((c) => (
                    <option key={c.id} value={c.id}>
                      {c.name}
                    </option>
                  ))}
            </SelectField>
          )}
          <Button
            type="button"
            variant="outline"
            disabled={!value.trim() || recipients.length >= max}
            onClick={add}
          >
            <Plus aria-hidden="true" />
            {t('schedules.form.addRecipient')}
          </Button>
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">{t('schedules.form.noRecipientKinds')}</p>
      )}
      <p className="text-xs text-muted-foreground">{t('schedules.form.recipientsHint', { max })}</p>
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
