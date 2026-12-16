// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Mail, Pause, Pencil, Play, Plus, Send, Trash2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { QueryError } from '@/components/admin/common'
import { api, expectOk, unwrap } from '@/api/client'
import {
  type DigestFrequency,
  type Follow,
  type FollowInput,
  followsQueryOptions,
  followToInput,
  scheduleKeys,
} from '@/api/schedules'
import { modelsQueryOptions } from '@/api/semantic'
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

import { useScheduleAccess } from './access'
import { ProblemError, RecipientsEditor, SendAsOwnerField } from './shared'

const FREQUENCIES = ['daily', 'weekly', 'monthly'] as const satisfies readonly DigestFrequency[]

interface FieldOption {
  value: string
  label: string
}

/** Measures and metrics, and date or timestamp dimensions, of every model. */
function useFieldOptions(): { measures: FieldOption[]; timeDimensions: FieldOption[] } {
  const models = useQuery(modelsQueryOptions)
  return useMemo(() => {
    const measures: FieldOption[] = []
    const timeDimensions: FieldOption[] = []
    for (const { model } of models.data ?? []) {
      const name = (x: { name: string; label?: string }) =>
        `${model.label ?? model.name}: ${x.label ?? x.name}`
      for (const m of model.measures ?? []) {
        if (!m.hidden) measures.push({ value: `${model.name}.${m.name}`, label: name(m) })
      }
      for (const m of model.metrics ?? []) {
        if (!m.hidden) measures.push({ value: `${model.name}.${m.name}`, label: name(m) })
      }
      for (const d of model.dimensions ?? []) {
        if (!d.hidden && (d.type === 'date' || d.type === 'timestamp')) {
          timeDimensions.push({ value: `${model.name}.${d.name}`, label: name(d) })
        }
      }
    }
    return { measures, timeDimensions }
  }, [models.data])
}

export function FollowsTab() {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const list = useQuery(followsQueryOptions)
  const [editing, setEditing] = useState<Follow | 'new' | null>(null)
  const refresh = () => queryClient.invalidateQueries({ queryKey: scheduleKeys.follows() })

  const toggle = useMutation({
    mutationFn: async (f: Follow) =>
      unwrap(
        await api.PUT('/api/v1/follows/{followId}', {
          params: { path: { followId: f.id } },
          body: { ...followToInput(f), enabled: !f.enabled },
        }),
      ),
    onSuccess: refresh,
    onError: (error) => toast.error(errorMessage(error)),
  })
  const remove = useMutation({
    mutationFn: async (f: Follow) => {
      expectOk(
        await api.DELETE('/api/v1/follows/{followId}', { params: { path: { followId: f.id } } }),
      )
    },
    onSuccess: async (_, f) => {
      toast.success(t('schedules.follows.deleted', { name: f.name }))
      await refresh()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  const sendNow = useMutation({
    mutationFn: async (f: Follow) => {
      expectOk(
        await api.POST('/api/v1/follows/{followId}/send', {
          params: { path: { followId: f.id } },
        }),
      )
    },
    onSuccess: (_, f) => {
      toast.success(t('schedules.follows.sendQueued', { name: f.name }))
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
      {t('schedules.follows.add')}
    </Button>
  )

  if (list.isPending) return <Skeleton className="h-64 w-full" />
  if (list.isError) {
    return (
      <QueryError
        error={list.error}
        icon={Mail}
        title={t('schedules.tabs.follows')}
        permission="schedules.manage"
      />
    )
  }
  return (
    <section aria-label={t('schedules.tabs.follows')} className="space-y-4">
      <div className="flex justify-end">{list.data.length > 0 && add}</div>
      {list.data.length === 0 ? (
        <EmptyState icon={Mail} title={t('schedules.follows.emptyTitle')} action={add}>
          {t('schedules.follows.emptyBody')}
        </EmptyState>
      ) : (
        <div className="rounded-xl border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('schedules.form.name')}</TableHead>
                <TableHead className="hidden md:table-cell">
                  {t('schedules.follows.frequency')}
                </TableHead>
                <TableHead className="hidden md:table-cell">
                  {t('schedules.follows.recipients')}
                </TableHead>
                <TableHead className="hidden lg:table-cell">{t('schedules.nextRun')}</TableHead>
                <TableHead>{t('schedules.actions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {list.data.map((f) => (
                <TableRow key={f.id}>
                  <TableCell className="font-medium">
                    {f.name}
                    <span className="mt-1 flex flex-wrap gap-1">
                      <Badge variant="secondary">{f.measure}</Badge>
                      {!f.enabled && <Badge variant="secondary">{t('schedules.paused')}</Badge>}
                    </span>
                  </TableCell>
                  <TableCell className="hidden md:table-cell">
                    {t(`schedules.follows.frequencies.${f.frequency}`)}
                  </TableCell>
                  <TableCell className="hidden md:table-cell">
                    {t('schedules.follows.recipientCount', {
                      count: f.recipients.filter((r) => !r.unsubscribed).length,
                    })}
                  </TableCell>
                  <TableCell className="hidden text-muted-foreground lg:table-cell">
                    {f.nextRunAt ? formatDateTime(f.nextRunAt, i18n.language) : '—'}
                  </TableCell>
                  <TableCell>
                    <div className="flex flex-wrap items-center justify-end gap-1">
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.follows.sendNow', { name: f.name })}
                        disabled={sendNow.isPending}
                        onClick={() => {
                          sendNow.mutate(f)
                        }}
                      >
                        <Send aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t(f.enabled ? 'schedules.pause' : 'schedules.resume', {
                          name: f.name,
                        })}
                        disabled={toggle.isPending}
                        onClick={() => {
                          toggle.mutate(f)
                        }}
                      >
                        {f.enabled ? <Pause aria-hidden="true" /> : <Play aria-hidden="true" />}
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.edit', { name: f.name })}
                        onClick={() => {
                          setEditing(f)
                        }}
                      >
                        <Pencil aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.delete', { name: f.name })}
                        onClick={() => {
                          remove.mutate(f)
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
        <FollowDialog
          follow={editing === 'new' ? undefined : editing}
          onClose={() => {
            setEditing(null)
          }}
        />
      )}
    </section>
  )
}

function FollowDialog({ follow, onClose }: { follow: Follow | undefined; onClose: () => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { settings, isAdmin } = useScheduleAccess()
  const { measures, timeDimensions } = useFieldOptions()
  const [form, setForm] = useState<FollowInput>(() =>
    follow
      ? followToInput(follow)
      : {
          name: '',
          measure: '',
          timeDimension: '',
          frequency: 'weekly',
          hour: 7,
          timezone: browserTimeZone(),
          sendAsOwner: false,
          enabled: true,
          recipients: [],
        },
  )
  const set = (patch: Partial<FollowInput>) => {
    setForm((f) => ({ ...f, ...patch }))
  }
  const save = useMutation({
    mutationFn: async (body: FollowInput) =>
      follow
        ? unwrap(
            await api.PUT('/api/v1/follows/{followId}', {
              params: { path: { followId: follow.id } },
              body,
            }),
          )
        : unwrap(await api.POST('/api/v1/follows', { body })),
    onSuccess: async (f) => {
      toast.success(t('schedules.follows.saved', { name: f.name }))
      await queryClient.invalidateQueries({ queryKey: scheduleKeys.follows() })
      onClose()
    },
  })
  const showSendAsOwner = settings.data?.sendAsOwnerAllowed === true && isAdmin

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
            {follow ? t('schedules.follows.editTitle') : t('schedules.follows.addTitle')}
          </DialogTitle>
          <DialogDescription>{t('schedules.follows.formDescription')}</DialogDescription>
        </DialogHeader>
        <form
          id="follow-form"
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            save.mutate(form)
          }}
        >
          <Field
            label={t('schedules.form.name')}
            value={form.name}
            maxLength={200}
            required
            onChange={(e) => {
              set({ name: e.target.value })
            }}
          />
          <div className="grid gap-4 sm:grid-cols-2">
            <SelectField
              label={t('schedules.follows.metric')}
              value={form.measure}
              required
              onChange={(e) => {
                set({ measure: e.target.value })
              }}
            >
              <option value="">{t('schedules.follows.choose')}</option>
              {measures.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </SelectField>
            <SelectField
              label={t('schedules.follows.timeDimension')}
              value={form.timeDimension}
              required
              onChange={(e) => {
                set({ timeDimension: e.target.value })
              }}
            >
              <option value="">{t('schedules.follows.choose')}</option>
              {timeDimensions.map((o) => (
                <option key={o.value} value={o.value}>
                  {o.label}
                </option>
              ))}
            </SelectField>
          </div>
          <div className="grid gap-4 sm:grid-cols-3">
            <SelectField
              label={t('schedules.follows.frequency')}
              value={form.frequency}
              onChange={(e) => {
                set({ frequency: e.target.value as DigestFrequency })
              }}
            >
              {FREQUENCIES.map((f) => (
                <option key={f} value={f}>
                  {t(`schedules.follows.frequencies.${f}`)}
                </option>
              ))}
            </SelectField>
            <Field
              label={t('schedules.follows.hour')}
              type="number"
              min={0}
              max={23}
              value={form.hour}
              onChange={(e) => {
                set({ hour: Number(e.target.value) })
              }}
            />
            <Field
              label={t('schedules.form.timezone')}
              value={form.timezone}
              maxLength={64}
              required
              onChange={(e) => {
                set({ timezone: e.target.value })
              }}
            />
          </div>
          <p className="text-xs text-muted-foreground">{t('schedules.follows.recipientsHint')}</p>
          <RecipientsEditor
            recipients={form.recipients ?? []}
            max={settings.data?.maxRecipients ?? 50}
            onChange={(recipients) => {
              set({ recipients })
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
            form="follow-form"
            disabled={save.isPending || !form.measure || !form.timeDimension}
          >
            {save.isPending ? t('auth.working') : t('schedules.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
