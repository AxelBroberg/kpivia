// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { CalendarClock, History, Pause, Pencil, Play, Plus, Send, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, expectOk, unwrap } from '@/api/client'
import { reportsQueryOptions } from '@/api/reports'
import {
  type Subscription,
  type SubscriptionInput,
  type SubscriptionRecipient,
  scheduleKeys,
  subscriptionRunsQueryOptions,
  subscriptionsQueryOptions,
  subscriptionToInput,
} from '@/api/schedules'
import { useErrorMessage } from '@/components/auth/hooks'
import { Field } from '@/components/auth/fields'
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
import { describeRule } from '@/lib/schedule-rule'

import {
  ProblemError,
  QuestionPicker,
  RecipientsEditor,
  ScheduleFields,
  SendAsOwnerField,
  TextareaField,
} from './shared'
import { useMyself, useScheduleAccess } from './access'
import { contentListOptions } from '@/api/dashboards'
import { QueryError } from '@/components/admin/common'

const FORMATS = ['none', 'csv', 'xlsx'] as const
const REPORT_FORMATS = ['none', 'pdf', 'xlsx', 'csv'] as const
const DOCUMENT_FORMATS = ['pdf', 'none'] as const

const formatsFor = (kind: SubscriptionInput['targetKind']) =>
  kind === 'document' ? DOCUMENT_FORMATS : kind === 'report' ? REPORT_FORMATS : FORMATS

const KIND_LABEL = {
  document: 'schedules.form.document',
  report: 'schedules.form.report',
  question: 'schedules.form.question',
} as const

export function ReportsTab() {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const list = useQuery(subscriptionsQueryOptions)
  const [editing, setEditing] = useState<Subscription | 'new' | null>(null)
  const [runsOf, setRunsOf] = useState<Subscription | null>(null)
  const refresh = () => queryClient.invalidateQueries({ queryKey: scheduleKeys.subscriptions() })

  const toggle = useMutation({
    mutationFn: async (s: Subscription) =>
      unwrap(
        await api.PUT('/api/v1/subscriptions/{subscriptionId}', {
          params: { path: { subscriptionId: s.id } },
          body: { ...subscriptionToInput(s), enabled: !s.enabled },
        }),
      ),
    onSuccess: refresh,
    onError: (error) => toast.error(errorMessage(error)),
  })
  const remove = useMutation({
    mutationFn: async (s: Subscription) => {
      expectOk(
        await api.DELETE('/api/v1/subscriptions/{subscriptionId}', {
          params: { path: { subscriptionId: s.id } },
        }),
      )
    },
    onSuccess: async (_, s) => {
      toast.success(t('schedules.reports.deleted', { name: s.name }))
      await refresh()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  const run = useMutation({
    mutationFn: async (s: Subscription) =>
      unwrap(
        await api.POST('/api/v1/subscriptions/{subscriptionId}/run', {
          params: { path: { subscriptionId: s.id } },
        }),
      ),
    onSuccess: async (_, s) => {
      toast.success(t('schedules.reports.runQueued', { name: s.name }))
      await queryClient.invalidateQueries({ queryKey: scheduleKeys.runs(s.id) })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const add = (
    <Button
      onClick={() => {
        setEditing('new')
      }}
    >
      <Plus aria-hidden="true" />
      {t('schedules.reports.add')}
    </Button>
  )

  if (list.isPending) return <Skeleton className="h-64 w-full" />
  if (list.isError) {
    return (
      <QueryError
        error={list.error}
        icon={CalendarClock}
        title={t('schedules.tabs.reports')}
        permission="schedules.manage"
      />
    )
  }
  return (
    <section aria-label={t('schedules.tabs.reports')} className="space-y-4">
      <div className="flex justify-end">{list.data.length > 0 && add}</div>
      {list.data.length === 0 ? (
        <EmptyState icon={CalendarClock} title={t('schedules.reports.emptyTitle')} action={add}>
          {t('schedules.reports.emptyBody')}
        </EmptyState>
      ) : (
        <div className="rounded-xl border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('schedules.form.name')}</TableHead>
                <TableHead>{t('schedules.form.schedule')}</TableHead>
                <TableHead className="hidden md:table-cell">
                  {t('schedules.form.recipients')}
                </TableHead>
                <TableHead className="hidden lg:table-cell">{t('schedules.nextRun')}</TableHead>
                <TableHead>{t('schedules.status')}</TableHead>
                <TableHead className="text-right">{t('schedules.actions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {list.data.map((s) => (
                <TableRow key={s.id}>
                  <TableCell className="font-medium">{s.name}</TableCell>
                  <TableCell className="font-mono text-xs">
                    {s.rule ? (
                      <span className="font-sans">{describeRule(s.rule, t, i18n.language)}</span>
                    ) : (
                      s.cron
                    )}
                    <span className="block font-sans text-muted-foreground">{s.timezone}</span>
                  </TableCell>
                  <TableCell className="hidden md:table-cell">
                    {t('schedules.recipientCount', { count: s.recipients.length })}
                  </TableCell>
                  <TableCell className="hidden text-muted-foreground lg:table-cell">
                    {s.nextRunAt ? formatDateTime(s.nextRunAt, i18n.language) : '—'}
                  </TableCell>
                  <TableCell>
                    <Badge variant={s.enabled ? 'success' : 'secondary'}>
                      {s.enabled ? t('schedules.active') : t('schedules.paused')}
                    </Badge>
                  </TableCell>
                  <TableCell>
                    <div className="flex justify-end gap-1">
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.reports.runNow', { name: s.name })}
                        disabled={run.isPending}
                        onClick={() => {
                          run.mutate(s)
                        }}
                      >
                        <Send aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.reports.runs', { name: s.name })}
                        onClick={() => {
                          setRunsOf(s)
                        }}
                      >
                        <History aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t(s.enabled ? 'schedules.pause' : 'schedules.resume', {
                          name: s.name,
                        })}
                        disabled={toggle.isPending}
                        onClick={() => {
                          toggle.mutate(s)
                        }}
                      >
                        {s.enabled ? <Pause aria-hidden="true" /> : <Play aria-hidden="true" />}
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.edit', { name: s.name })}
                        onClick={() => {
                          setEditing(s)
                        }}
                      >
                        <Pencil aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.delete', { name: s.name })}
                        onClick={() => {
                          remove.mutate(s)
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
        <SubscriptionDialog
          subscription={editing === 'new' ? undefined : editing}
          onClose={() => {
            setEditing(null)
          }}
        />
      )}
      {runsOf && (
        <RunsDialog
          subscription={runsOf}
          onClose={() => {
            setRunsOf(null)
          }}
        />
      )}
    </section>
  )
}

export function SubscriptionDialog({
  subscription,
  document,
  onClose,
}: {
  subscription: Subscription | undefined
  /** A new schedule of this document: what to send is already settled. */
  document?: { id: string; name: string }
  onClose: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { settings, isAdmin } = useScheduleAccess()
  const [form, setForm] = useState<SubscriptionInput>(() =>
    subscription
      ? subscriptionToInput(subscription)
      : {
          name: '',
          targetKind: 'document',
          targetId: document?.id ?? '',
          cron: '0 8 * * *',
          timezone: browserTimeZone(),
          format: 'pdf',
          message: '',
          sendAsOwner: false,
          enabled: true,
          recipients: [],
        },
  )
  const set = (patch: Partial<SubscriptionInput>) => {
    setForm((f) => ({ ...f, ...patch }))
  }
  // A new one goes to yourself until you choose otherwise, and takes the name
  // of what it watches until you type one.
  const myself = useMyself()
  const [chosen, setChosen] = useState<SubscriptionRecipient[]>()
  const recipients = chosen ?? (subscription ? form.recipients : myself)
  const [targetName, setTargetName] = useState(document?.name ?? '')
  const save = useMutation({
    mutationFn: async (body: SubscriptionInput) =>
      subscription
        ? unwrap(
            await api.PUT('/api/v1/subscriptions/{subscriptionId}', {
              params: { path: { subscriptionId: subscription.id } },
              body,
            }),
          )
        : unwrap(await api.POST('/api/v1/subscriptions', { body })),
    onSuccess: async (s) => {
      toast.success(t('schedules.reports.saved', { name: s.name }))
      await queryClient.invalidateQueries({ queryKey: scheduleKeys.subscriptions() })
      onClose()
    },
  })
  const showSendAsOwner = settings.data?.sendAsOwnerAllowed === true && isAdmin
  const formId = 'subscription-form'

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
            {subscription ? t('schedules.reports.editTitle') : t('schedules.reports.addTitle')}
          </DialogTitle>
          <DialogDescription>{t('schedules.reports.formDescription')}</DialogDescription>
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
            required={!!subscription}
            onChange={(e) => {
              set({ name: e.target.value })
            }}
          />
          {document ? (
            <p className="text-sm">
              <span className="font-medium">{t('schedules.form.document')}: </span>
              {document.name}
            </p>
          ) : subscription ? (
            <div className="grid gap-1">
              <span className="text-sm font-medium">{t(KIND_LABEL[form.targetKind])}</span>
              <span className="text-xs text-muted-foreground">
                {t('schedules.form.questionFixed')}
              </span>
            </div>
          ) : (
            <SelectField
              label={t('schedules.form.targetKind')}
              value={form.targetKind}
              onChange={(e) => {
                const targetKind = e.target.value as SubscriptionInput['targetKind']
                setTargetName('')
                set({ targetKind, targetId: '', format: formatsFor(targetKind)[0] })
              }}
            >
              <option value="document">{t('schedules.form.kindDocument')}</option>
              <option value="question">{t('schedules.form.kindQuestion')}</option>
              <option value="report">{t('schedules.form.kindReport')}</option>
            </SelectField>
          )}
          {document ? null : form.targetKind === 'document' ? (
            <DocumentPicker
              value={form.targetId}
              fixed={!!subscription}
              onChange={(targetId, name) => {
                setTargetName(name)
                set({ targetId })
              }}
            />
          ) : form.targetKind === 'report' ? (
            <ReportPicker
              value={form.targetId}
              fixed={!!subscription}
              onChange={(targetId, name) => {
                setTargetName(name)
                set({ targetId })
              }}
            />
          ) : (
            <QuestionPicker
              value={form.targetId}
              fixed={!!subscription}
              onChange={(targetId, name) => {
                setTargetName(name)
                set({ targetId })
              }}
            />
          )}
          <ScheduleFields
            allowRule
            rule={form.rule}
            cron={form.cron}
            timezone={form.timezone}
            onChange={(next) => {
              set(next)
            }}
          />
          <SelectField
            label={t('schedules.form.format')}
            value={form.format}
            onChange={(e) => {
              set({ format: e.target.value as SubscriptionInput['format'] })
            }}
          >
            {formatsFor(form.targetKind).map((f) => (
              <option key={f} value={f}>
                {t(`schedules.format.${f}`)}
              </option>
            ))}
          </SelectField>
          <RecipientsEditor
            recipients={recipients}
            max={settings.data?.maxRecipients ?? 50}
            onChange={setChosen}
          />
          <TextareaField
            label={t('schedules.form.message')}
            value={form.message ?? ''}
            maxLength={2000}
            onChange={(e) => {
              set({ message: e.target.value })
            }}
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
            disabled={save.isPending || recipients.length === 0 || !form.targetId}
          >
            {save.isPending ? t('auth.working') : t('schedules.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function DocumentPicker({
  value,
  onChange,
  fixed,
}: {
  value: string
  onChange: (id: string, name: string) => void
  fixed: boolean
}) {
  const { t } = useTranslation()
  const documents = useQuery(contentListOptions('document'))
  const items = documents.data ?? []
  if (fixed) {
    return <p className="text-sm">{items.find((d) => d.id === value)?.name ?? value}</p>
  }
  return (
    <SelectField
      label={t('schedules.form.document')}
      value={value}
      required
      onChange={(e) => {
        const id = e.target.value
        onChange(id, items.find((d) => d.id === id)?.name ?? '')
      }}
    >
      <option value="">{t('schedules.form.documentPlaceholder')}</option>
      {items.map((d) => (
        <option key={d.id} value={d.id}>
          {d.name}
        </option>
      ))}
    </SelectField>
  )
}

function ReportPicker({
  value,
  onChange,
  fixed,
}: {
  value: string
  onChange: (id: string, name: string) => void
  fixed: boolean
}) {
  const { t } = useTranslation()
  const reports = useQuery(reportsQueryOptions)
  const items = reports.data ?? []
  if (fixed) {
    return <p className="text-sm">{items.find((r) => r.id === value)?.name ?? value}</p>
  }
  return (
    <SelectField
      label={t('schedules.form.report')}
      value={value}
      required
      onChange={(e) => {
        const id = e.target.value
        onChange(id, items.find((r) => r.id === id)?.name ?? '')
      }}
    >
      <option value="">{t('schedules.form.reportPlaceholder')}</option>
      {items.map((r) => (
        <option key={r.id} value={r.id}>
          {r.name}
        </option>
      ))}
    </SelectField>
  )
}

function RunsDialog({
  subscription,
  onClose,
}: {
  subscription: Subscription
  onClose: () => void
}) {
  const { t, i18n } = useTranslation()
  const runs = useQuery(subscriptionRunsQueryOptions(subscription.id))
  const labelOf = (id: string) => subscription.recipients.find((r) => r.id === id)?.label ?? id
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{t('schedules.reports.runsTitle', { name: subscription.name })}</DialogTitle>
          <DialogDescription>{t('schedules.reports.runsDescription')}</DialogDescription>
        </DialogHeader>
        {runs.isPending ? (
          <Skeleton className="h-32 w-full" />
        ) : runs.isError ? (
          <ProblemError error={runs.error} />
        ) : runs.data.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('schedules.reports.noRuns')}</p>
        ) : (
          <ul className="grid gap-4">
            {runs.data.map((r) => (
              <li key={r.id} className="rounded-lg border p-3">
                <div className="flex flex-wrap items-center gap-2 text-sm">
                  <Badge
                    variant={
                      r.status === 'succeeded'
                        ? 'success'
                        : r.status === 'failed'
                          ? 'destructive'
                          : r.status === 'partial'
                            ? 'warning'
                            : 'info'
                    }
                  >
                    {t(`schedules.runStatus.${r.status}`)}
                  </Badge>
                  <span>{formatDateTime(r.scheduledFor, i18n.language)}</span>
                  <span className="text-muted-foreground">
                    {t(`schedules.trigger.${r.trigger}`)}
                  </span>
                </div>
                {r.deliveries.length > 0 && (
                  <ul className="mt-2 grid gap-1 text-xs">
                    {r.deliveries.map((d) => (
                      <li key={d.recipientId} className="flex flex-wrap gap-2">
                        <span>{labelOf(d.recipientId)}</span>
                        <span className="text-muted-foreground">
                          {t(`schedules.outcome.${d.status}`)}
                          {d.reason && (
                            <>
                              {' '}
                              (<code>{d.reason}</code>)
                            </>
                          )}
                        </span>
                      </li>
                    ))}
                  </ul>
                )}
              </li>
            ))}
          </ul>
        )}
      </DialogContent>
    </Dialog>
  )
}
