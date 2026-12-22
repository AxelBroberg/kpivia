// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { BellRing, History, Pause, Pencil, Play, Plus, RefreshCw, Trash2 } from 'lucide-react'
import type { TFunction } from 'i18next'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { QueryError } from '@/components/admin/common'
import { api, expectOk, unwrap } from '@/api/client'
import {
  type Alert,
  type AlertCondition,
  type AlertInput,
  alertHistoryQueryOptions,
  alertsQueryOptions,
  alertToInput,
  scheduleKeys,
  type SubscriptionRecipient,
} from '@/api/schedules'
import { Field } from '@/components/auth/fields'
import { useErrorMessage } from '@/components/auth/hooks'
import { SelectField } from '@/components/datasources/source-form'
import { EmptyState } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { browserTimeZone } from '@/lib/cron-presets'
import { formatDateTime } from '@/lib/format-time'
import { cn } from '@/lib/utils'

import {
  CheckboxField,
  ProblemError,
  QuestionPicker,
  RecipientsEditor,
  ScheduleFields,
  SendAsOwnerField,
} from './shared'
import { readableName } from '@/components/document/objects'
import { DocumentPicker } from './document-target'
import { useWatchableBlocks, type WatchableBlock } from './watchable-blocks'
import { useMyself, useScheduleAccess } from './access'

const AGGREGATES = ['first', 'sum', 'min', 'max', 'avg', 'count'] as const
const OPS = ['gt', 'gte', 'lt', 'lte', 'eq', 'neq'] as const
const DIRECTIONS = ['any', 'increase', 'decrease'] as const
const KINDS = ['threshold', 'change', 'missing', 'anomaly'] as const
const SENSITIVITIES = ['low', 'medium', 'high'] as const

const SNOOZE_MS = { '1h': 3_600_000, '1d': 86_400_000, '7d': 7 * 86_400_000 } as const
type SnoozeChoice = keyof typeof SNOOZE_MS | 'clear'

const stateVariant = { ok: 'success', firing: 'destructive', no_data: 'warning' } as const

export function AlertsTab() {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const list = useQuery(alertsQueryOptions)
  const [editing, setEditing] = useState<Alert | 'new' | null>(null)
  const [historyOf, setHistoryOf] = useState<Alert | null>(null)
  const refresh = () => queryClient.invalidateQueries({ queryKey: scheduleKeys.alerts() })

  const toggle = useMutation({
    mutationFn: async (a: Alert) =>
      unwrap(
        await api.PUT('/api/v1/alerts/{alertId}', {
          params: { path: { alertId: a.id } },
          body: { ...alertToInput(a), enabled: !a.enabled },
        }),
      ),
    onSuccess: refresh,
    onError: (error) => toast.error(errorMessage(error)),
  })
  const remove = useMutation({
    mutationFn: async (a: Alert) => {
      expectOk(
        await api.DELETE('/api/v1/alerts/{alertId}', { params: { path: { alertId: a.id } } }),
      )
    },
    onSuccess: async (_, a) => {
      toast.success(t('schedules.alerts.deleted', { name: a.name }))
      await refresh()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  const evaluate = useMutation({
    mutationFn: async (a: Alert) => {
      expectOk(
        await api.POST('/api/v1/alerts/{alertId}/evaluate', {
          params: { path: { alertId: a.id } },
        }),
      )
    },
    onSuccess: async (_, a) => {
      toast.success(t('schedules.alerts.evaluateQueued', { name: a.name }))
      await queryClient.invalidateQueries({ queryKey: scheduleKeys.history(a.id) })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  const snooze = useMutation({
    mutationFn: async ({ alert, choice }: { alert: Alert; choice: SnoozeChoice }) =>
      unwrap(
        await api.PUT('/api/v1/alerts/{alertId}/snooze', {
          params: { path: { alertId: alert.id } },
          body: {
            until:
              choice === 'clear' ? null : new Date(Date.now() + SNOOZE_MS[choice]).toISOString(),
          },
        }),
      ),
    onSuccess: refresh,
    onError: (error) => toast.error(errorMessage(error)),
  })

  const add = (
    <Button
      onClick={() => {
        setEditing('new')
      }}
    >
      <Plus aria-hidden="true" />
      {t('schedules.alerts.add')}
    </Button>
  )

  if (list.isPending) return <Skeleton className="h-64 w-full" />
  if (list.isError) {
    return (
      <QueryError
        error={list.error}
        icon={BellRing}
        title={t('schedules.tabs.alerts')}
        permission="schedules.manage"
      />
    )
  }
  return (
    <section aria-label={t('schedules.tabs.alerts')} className="space-y-4">
      <div className="flex justify-end">{list.data.length > 0 && add}</div>
      {list.data.length === 0 ? (
        <EmptyState icon={BellRing} title={t('schedules.alerts.emptyTitle')} action={add}>
          {t('schedules.alerts.emptyBody')}
        </EmptyState>
      ) : (
        <div className="rounded-xl border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('schedules.form.name')}</TableHead>
                <TableHead>{t('schedules.alerts.state')}</TableHead>
                <TableHead className="hidden md:table-cell">
                  {t('schedules.alerts.condition')}
                </TableHead>
                <TableHead className="hidden lg:table-cell">{t('schedules.nextRun')}</TableHead>
                <TableHead>{t('schedules.actions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {list.data.map((a) => (
                <TableRow key={a.id}>
                  <TableCell className="font-medium">
                    {a.name}
                    <span className="mt-1 flex flex-wrap gap-1">
                      {!a.enabled && <Badge variant="secondary">{t('schedules.paused')}</Badge>}
                      {a.snoozedUntil && (
                        <Badge variant="info">
                          {t('schedules.alerts.snoozedUntil', {
                            when: formatDateTime(a.snoozedUntil, i18n.language),
                          })}
                        </Badge>
                      )}
                    </span>
                  </TableCell>
                  <TableCell>
                    {a.state ? (
                      <Badge variant={stateVariant[a.state]}>
                        {t(`schedules.alerts.states.${a.state}`)}
                      </Badge>
                    ) : (
                      <span className="text-muted-foreground">—</span>
                    )}
                  </TableCell>
                  <TableCell className="hidden text-sm md:table-cell">
                    {describeCondition(a.condition, t)}
                  </TableCell>
                  <TableCell className="hidden text-muted-foreground lg:table-cell">
                    {a.nextRunAt ? formatDateTime(a.nextRunAt, i18n.language) : '—'}
                  </TableCell>
                  <TableCell>
                    <div className="flex flex-wrap items-center justify-end gap-1">
                      <select
                        aria-label={t('schedules.alerts.snooze', { name: a.name })}
                        className="h-8 rounded-md border border-input bg-transparent px-2 text-xs"
                        value=""
                        onChange={(e) => {
                          if (e.target.value) {
                            snooze.mutate({ alert: a, choice: e.target.value as SnoozeChoice })
                          }
                        }}
                      >
                        <option value="">{t('schedules.alerts.snoozeChoose')}</option>
                        <option value="1h">{t('schedules.alerts.snooze1h')}</option>
                        <option value="1d">{t('schedules.alerts.snooze1d')}</option>
                        <option value="7d">{t('schedules.alerts.snooze7d')}</option>
                        <option value="clear">{t('schedules.alerts.snoozeClear')}</option>
                      </select>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.alerts.evaluate', { name: a.name })}
                        disabled={evaluate.isPending}
                        onClick={() => {
                          evaluate.mutate(a)
                        }}
                      >
                        <RefreshCw aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.alerts.history', { name: a.name })}
                        onClick={() => {
                          setHistoryOf(a)
                        }}
                      >
                        <History aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t(a.enabled ? 'schedules.pause' : 'schedules.resume', {
                          name: a.name,
                        })}
                        disabled={toggle.isPending}
                        onClick={() => {
                          toggle.mutate(a)
                        }}
                      >
                        {a.enabled ? <Pause aria-hidden="true" /> : <Play aria-hidden="true" />}
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.edit', { name: a.name })}
                        onClick={() => {
                          setEditing(a)
                        }}
                      >
                        <Pencil aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.delete', { name: a.name })}
                        onClick={() => {
                          remove.mutate(a)
                        }}
                      >
                        <Trash2 aria-hidden="true" />
                      </Button>
                    </div>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
      {editing && (
        <AlertDialog
          alert={editing === 'new' ? undefined : editing}
          onClose={() => {
            setEditing(null)
          }}
        />
      )}
      {historyOf && (
        <HistoryDialog
          alert={historyOf}
          onClose={() => {
            setHistoryOf(null)
          }}
        />
      )}
    </section>
  )
}

function describeCondition(c: AlertCondition, t: TFunction): string {
  if (c.kind === 'missing') return t('schedules.alerts.describeMissing')
  if (c.kind === 'anomaly') {
    return t('schedules.alerts.describeAnomaly', {
      column: c.column ?? '',
      timeColumn: c.timeColumn ?? '',
      sensitivity: t(`schedules.alerts.sensitivities.${c.sensitivity ?? 'medium'}`),
    })
  }
  const target = `${c.aggregate}(${c.column ?? ''})`
  if (c.kind === 'threshold') {
    return t('schedules.alerts.describeThreshold', {
      target,
      op: t(`schedules.alerts.ops.${c.op ?? 'gt'}`),
      value: c.value ?? 0,
    })
  }
  return t('schedules.alerts.describeChange', {
    target,
    direction: t(`schedules.alerts.directions.${c.direction ?? 'any'}`),
    percent: c.percent ?? 0,
  })
}

function numberOrUndefined(value: string): number | undefined {
  if (value.trim() === '') return undefined
  const n = Number(value)
  return Number.isNaN(n) ? undefined : n
}

/** A column of the watched result: a list when its columns are known. */
function ColumnField({
  label,
  value,
  columns,
  onChange,
}: {
  label: string
  value: string
  columns: string[] | undefined
  onChange: (column: string) => void
}) {
  const { t } = useTranslation()
  if (!columns) {
    return (
      <Field
        label={label}
        value={value}
        maxLength={200}
        required
        onChange={(e) => {
          onChange(e.target.value)
        }}
      />
    )
  }
  return (
    <SelectField
      label={label}
      value={value}
      required
      onChange={(e) => {
        onChange(e.target.value)
      }}
    >
      <option value="">{t('schedules.alerts.columnPlaceholder')}</option>
      {columns.map((c) => (
        <option key={c} value={c}>
          {readableName(c)}
        </option>
      ))}
    </SelectField>
  )
}

function ConditionBuilder({
  columns,
  condition,
  onChange,
}: {
  columns: string[] | undefined
  condition: AlertCondition
  onChange: (c: AlertCondition) => void
}) {
  const { t } = useTranslation()
  const set = (patch: Partial<AlertCondition>) => {
    onChange({ ...condition, ...patch })
  }
  return (
    <fieldset className="grid gap-4 rounded-lg border p-3">
      <legend className="px-1 text-sm font-medium">{t('schedules.alerts.condition')}</legend>
      <SelectField
        label={t('schedules.alerts.conditionKind')}
        value={condition.kind}
        onChange={(e) => {
          const kind = e.target.value as AlertCondition['kind']
          if (kind === 'missing') onChange({ kind, aggregate: 'first' })
          else if (kind === 'anomaly') {
            onChange({
              kind,
              column: condition.column,
              aggregate: 'first',
              timeColumn: condition.timeColumn,
              sensitivity: 'medium',
              direction: 'any',
            })
          } else if (kind === 'threshold') {
            onChange({ kind, column: condition.column, aggregate: 'first', op: 'gt', value: 0 })
          } else {
            onChange({
              kind,
              column: condition.column,
              aggregate: 'first',
              direction: 'any',
              percent: 10,
            })
          }
        }}
      >
        {KINDS.map((k) => (
          <option key={k} value={k}>
            {t(`schedules.alerts.kinds.${k}`)}
          </option>
        ))}
      </SelectField>
      <p className="text-xs text-muted-foreground">
        {t(`schedules.alerts.kindHints.${condition.kind}`)}
      </p>
      {condition.kind !== 'missing' && (
        <div className="grid gap-4 sm:grid-cols-2">
          <ColumnField
            label={t('schedules.alerts.column')}
            value={condition.column ?? ''}
            columns={columns}
            onChange={(column) => {
              set({ column })
            }}
          />
          {condition.kind === 'anomaly' ? (
            <ColumnField
              label={t('schedules.alerts.timeColumn')}
              value={condition.timeColumn ?? ''}
              columns={columns}
              onChange={(timeColumn) => {
                set({ timeColumn })
              }}
            />
          ) : (
            <SelectField
              label={t('schedules.alerts.aggregate')}
              value={condition.aggregate}
              onChange={(e) => {
                set({ aggregate: e.target.value as AlertCondition['aggregate'] })
              }}
            >
              {AGGREGATES.map((a) => (
                <option key={a} value={a}>
                  {t(`schedules.alerts.aggregates.${a}`)}
                </option>
              ))}
            </SelectField>
          )}
        </div>
      )}
      {condition.kind === 'anomaly' && (
        <div className="grid gap-4 sm:grid-cols-2">
          <SelectField
            label={t('schedules.alerts.sensitivity')}
            value={condition.sensitivity ?? 'medium'}
            onChange={(e) => {
              set({ sensitivity: e.target.value as AlertCondition['sensitivity'] })
            }}
          >
            {SENSITIVITIES.map((s) => (
              <option key={s} value={s}>
                {t(`schedules.alerts.sensitivities.${s}`)}
              </option>
            ))}
          </SelectField>
          <SelectField
            label={t('schedules.alerts.direction')}
            value={condition.direction ?? 'any'}
            onChange={(e) => {
              set({ direction: e.target.value as AlertCondition['direction'] })
            }}
          >
            {DIRECTIONS.map((d) => (
              <option key={d} value={d}>
                {t(`schedules.alerts.directions.${d}`)}
              </option>
            ))}
          </SelectField>
        </div>
      )}
      {condition.kind === 'threshold' && (
        <div className="grid gap-4 sm:grid-cols-2">
          <SelectField
            label={t('schedules.alerts.operator')}
            value={condition.op ?? 'gt'}
            onChange={(e) => {
              set({ op: e.target.value as AlertCondition['op'] })
            }}
          >
            {OPS.map((o) => (
              <option key={o} value={o}>
                {t(`schedules.alerts.ops.${o}`)}
              </option>
            ))}
          </SelectField>
          <Field
            label={t('schedules.alerts.value')}
            type="number"
            step="any"
            value={condition.value ?? ''}
            required
            onChange={(e) => {
              set({ value: numberOrUndefined(e.target.value) })
            }}
          />
        </div>
      )}
      {condition.kind === 'change' && (
        <div className="grid gap-4 sm:grid-cols-2">
          <SelectField
            label={t('schedules.alerts.direction')}
            value={condition.direction ?? 'any'}
            onChange={(e) => {
              set({ direction: e.target.value as AlertCondition['direction'] })
            }}
          >
            {DIRECTIONS.map((d) => (
              <option key={d} value={d}>
                {t(`schedules.alerts.directions.${d}`)}
              </option>
            ))}
          </SelectField>
          <Field
            label={t('schedules.alerts.percent')}
            type="number"
            min={0}
            step="any"
            value={condition.percent ?? ''}
            required
            onChange={(e) => {
              set({ percent: numberOrUndefined(e.target.value) })
            }}
          />
        </div>
      )}
    </fieldset>
  )
}

function AlertDialog({ alert, onClose }: { alert: Alert | undefined; onClose: () => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { settings, isAdmin } = useScheduleAccess()
  const [form, setForm] = useState<AlertInput>(() =>
    alert
      ? alertToInput(alert)
      : {
          name: '',
          targetKind: 'document',
          targetId: '',
          condition: { kind: 'threshold', column: '', aggregate: 'sum', op: 'gt', value: 0 },
          cron: '0 * * * *',
          timezone: browserTimeZone(),
          repeatMinutes: 0,
          notifyOnRecovery: true,
          sendAsOwner: false,
          enabled: true,
          recipients: [],
        },
  )
  const set = (patch: Partial<AlertInput>) => {
    setForm((f) => ({ ...f, ...patch }))
  }
  // A new one goes to yourself until you choose otherwise, and takes the name
  // of what it watches until you type one.
  const myself = useMyself()
  const [chosen, setChosen] = useState<SubscriptionRecipient[]>()
  const recipients = chosen ?? (alert ? form.recipients : myself)
  const [targetName, setTargetName] = useState('')
  const isDocument = form.targetKind === 'document'
  const { blocks, loaded } = useWatchableBlocks(isDocument ? form.targetId : '')
  const block = blocks.find((b) => b.id === form.targetBlock)
  /** Watching a table or chart starts on its last column, usually the number. */
  const watch = (next: WatchableBlock | undefined) => {
    setForm((f) => ({
      ...f,
      targetBlock: next?.id,
      condition:
        f.condition.kind === 'missing'
          ? f.condition
          : { ...f.condition, column: next?.columns.at(-1) ?? '' },
    }))
  }
  const save = useMutation({
    mutationFn: async (body: AlertInput) =>
      alert
        ? unwrap(
            await api.PUT('/api/v1/alerts/{alertId}', {
              params: { path: { alertId: alert.id } },
              body,
            }),
          )
        : unwrap(await api.POST('/api/v1/alerts', { body })),
    onSuccess: async (a) => {
      toast.success(t('schedules.alerts.saved', { name: a.name }))
      await queryClient.invalidateQueries({ queryKey: scheduleKeys.alerts() })
      onClose()
    },
  })
  const showSendAsOwner = settings.data?.sendAsOwnerAllowed === true && isAdmin
  const formId = 'alert-form'

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>
            {alert ? t('schedules.alerts.editTitle') : t('schedules.alerts.addTitle')}
          </DialogTitle>
          <DialogDescription>{t('schedules.alerts.formDescription')}</DialogDescription>
        </DialogHeader>
        <form
          id={formId}
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            save.mutate({ ...form, recipients, name: form.name.trim() || targetName })
          }}
        >
          <Field
            label={t('schedules.form.name')}
            value={form.name}
            maxLength={200}
            placeholder={targetName}
            required={!!alert}
            onChange={(e) => {
              set({ name: e.target.value })
            }}
          />
          {!alert && (
            <SelectField
              label={t('schedules.form.targetKind')}
              value={form.targetKind}
              onChange={(e) => {
                setTargetName('')
                set({
                  targetKind: e.target.value as AlertInput['targetKind'],
                  targetId: '',
                  targetBlock: undefined,
                  condition: { ...form.condition, column: '' },
                })
              }}
            >
              <option value="document">{t('schedules.form.kindDocument')}</option>
              <option value="question">{t('schedules.form.kindQuestion')}</option>
            </SelectField>
          )}
          {isDocument ? (
            <>
              <DocumentPicker
                value={form.targetId}
                fixed={!!alert}
                onChange={(targetId, name) => {
                  setTargetName(name)
                  set({ targetId, targetBlock: undefined })
                }}
              />
              {!alert && loaded && blocks.length === 0 && (
                <p className="text-sm text-muted-foreground">{t('schedules.alerts.noBlocks')}</p>
              )}
              {!alert && blocks.length > 0 && (
                <SelectField
                  label={t('schedules.alerts.block')}
                  value={form.targetBlock ?? ''}
                  required
                  onChange={(e) => {
                    watch(blocks.find((b) => b.id === e.target.value))
                  }}
                >
                  <option value="">{t('schedules.alerts.blockPlaceholder')}</option>
                  {blocks.map((b) => (
                    <option key={b.id} value={b.id}>
                      {b.label}
                    </option>
                  ))}
                </SelectField>
              )}
            </>
          ) : (
            <QuestionPicker
              value={form.targetId}
              fixed={!!alert}
              onChange={(targetId, name) => {
                setTargetName(name)
                set({ targetId })
              }}
            />
          )}
          <ConditionBuilder
            columns={block?.columns}
            condition={form.condition}
            onChange={(condition) => {
              set({ condition })
            }}
          />
          <ScheduleFields
            allowRule
            rule={form.rule}
            cron={form.cron}
            timezone={form.timezone}
            onChange={(next) => {
              set(next)
            }}
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              label={t('schedules.alerts.repeatMinutes')}
              hint={t('schedules.alerts.repeatHint')}
              type="number"
              min={0}
              max={10080}
              value={form.repeatMinutes}
              onChange={(e) => {
                set({ repeatMinutes: numberOrUndefined(e.target.value) ?? 0 })
              }}
            />
            <div className={cn('flex items-end pb-2')}>
              <CheckboxField
                label={t('schedules.alerts.notifyOnRecovery')}
                checked={form.notifyOnRecovery}
                onChange={(e) => {
                  set({ notifyOnRecovery: e.target.checked })
                }}
              />
            </div>
          </div>
          <RecipientsEditor
            recipients={recipients}
            max={settings.data?.maxRecipients ?? 50}
            onChange={setChosen}
          />
          {showSendAsOwner && (
            <SendAsOwnerField
              checked={form.sendAsOwner}
              onChange={(sendAsOwner) => {
                set({ sendAsOwner })
              }}
            />
          )}
          <ProblemError error={save.error} />
        </form>
        <DialogFooter>
          <Button
            type="submit"
            form={formId}
            disabled={
              save.isPending ||
              recipients.length === 0 ||
              !form.targetId ||
              (isDocument && !form.targetBlock)
            }
          >
            {save.isPending ? t('auth.working') : t('schedules.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function HistoryDialog({ alert, onClose }: { alert: Alert; onClose: () => void }) {
  const { t, i18n } = useTranslation()
  const history = useQuery(alertHistoryQueryOptions(alert.id))
  const stateLabel = (s: string) =>
    s ? t(`schedules.alerts.states.${s as 'ok' | 'firing' | 'no_data'}`) : '—'
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t('schedules.alerts.historyTitle', { name: alert.name })}</DialogTitle>
          <DialogDescription>{t('schedules.alerts.historyDescription')}</DialogDescription>
        </DialogHeader>
        {history.isPending ? (
          <Skeleton className="h-32 w-full" />
        ) : history.isError ? (
          <ProblemError error={history.error} />
        ) : history.data.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('schedules.alerts.noHistory')}</p>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('schedules.alerts.when')}</TableHead>
                <TableHead>{t('schedules.alerts.recipient')}</TableHead>
                <TableHead>{t('schedules.alerts.change')}</TableHead>
                <TableHead>{t('schedules.alerts.notice')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {history.data.map((e) => (
                <TableRow key={e.id}>
                  <TableCell>{formatDateTime(e.at, i18n.language)}</TableCell>
                  <TableCell>
                    {e.recipient}
                    {e.own && <Badge variant="outline">{t('schedules.alerts.you')}</Badge>}
                  </TableCell>
                  <TableCell>
                    {e.own ? `${stateLabel(e.from)} → ${stateLabel(e.to)}` : '—'}
                  </TableCell>
                  <TableCell>{t(`schedules.alerts.notices.${e.notice}`)}</TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </DialogContent>
    </Dialog>
  )
}
