// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { DatabaseZap, Pause, Pencil, Play, Plus, Send, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { QueryError } from '@/components/admin/common'
import { api, expectOk, unwrap } from '@/api/client'
import { dataSourcesQueryOptions, UPLOADS_KIND } from '@/api/datasources'
import {
  jobToInput,
  type RefreshJob,
  type RefreshJobInput,
  refreshJobsQueryOptions,
  scheduleKeys,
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

import { CheckboxField, ProblemError, QuestionPicker, ScheduleFields } from './shared'
import { useScheduleAccess } from './access'

const statusVariant = { ok: 'success', partial: 'warning', failed: 'destructive' } as const

export function RefreshTab() {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const list = useQuery(refreshJobsQueryOptions)
  const [editing, setEditing] = useState<RefreshJob | 'new' | null>(null)
  const refresh = () => queryClient.invalidateQueries({ queryKey: scheduleKeys.jobs() })

  const toggle = useMutation({
    mutationFn: async (j: RefreshJob) =>
      unwrap(
        await api.PUT('/api/v1/refresh-jobs/{jobId}', {
          params: { path: { jobId: j.id } },
          body: { ...jobToInput(j), enabled: !j.enabled },
        }),
      ),
    onSuccess: refresh,
    onError: (error) => toast.error(errorMessage(error)),
  })
  const remove = useMutation({
    mutationFn: async (j: RefreshJob) => {
      expectOk(
        await api.DELETE('/api/v1/refresh-jobs/{jobId}', { params: { path: { jobId: j.id } } }),
      )
    },
    onSuccess: async (_, j) => {
      toast.success(t('schedules.refresh.deleted', { name: j.name }))
      await refresh()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  const run = useMutation({
    mutationFn: async (j: RefreshJob) => {
      expectOk(
        await api.POST('/api/v1/refresh-jobs/{jobId}/run', { params: { path: { jobId: j.id } } }),
      )
    },
    onSuccess: async (_, j) => {
      toast.success(t('schedules.refresh.runQueued', { name: j.name }))
      await refresh()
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
      {t('schedules.refresh.add')}
    </Button>
  )

  if (list.isPending) return <Skeleton className="h-64 w-full" />
  if (list.isError) {
    return (
      <QueryError
        error={list.error}
        icon={DatabaseZap}
        title={t('schedules.tabs.refresh')}
        permission="schedules.admin"
      />
    )
  }
  return (
    <section aria-label={t('schedules.tabs.refresh')} className="space-y-4">
      <div className="flex justify-end">{list.data.length > 0 && add}</div>
      {list.data.length === 0 ? (
        <EmptyState icon={DatabaseZap} title={t('schedules.refresh.emptyTitle')} action={add}>
          {t('schedules.refresh.emptyBody')}
        </EmptyState>
      ) : (
        <div className="rounded-xl border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('schedules.form.name')}</TableHead>
                <TableHead>{t('schedules.refresh.kind')}</TableHead>
                <TableHead className="hidden md:table-cell">
                  {t('schedules.form.schedule')}
                </TableHead>
                <TableHead>{t('schedules.refresh.lastStatus')}</TableHead>
                <TableHead>{t('schedules.status')}</TableHead>
                <TableHead className="text-right">{t('schedules.actions')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {list.data.map((j) => (
                <TableRow key={j.id}>
                  <TableCell className="font-medium">{j.name}</TableCell>
                  <TableCell>
                    <Badge variant="outline">{t(`schedules.refresh.kinds.${j.kind}`)}</Badge>
                  </TableCell>
                  <TableCell className="hidden font-mono text-xs md:table-cell">
                    {j.cron}
                    <span className="block font-sans text-muted-foreground">{j.timezone}</span>
                  </TableCell>
                  <TableCell>
                    {j.lastStatus ? (
                      <>
                        <Badge variant={statusVariant[j.lastStatus]}>
                          {t(`schedules.refresh.statuses.${j.lastStatus}`)}
                        </Badge>
                        {j.lastRunAt && (
                          <span className="block text-xs text-muted-foreground">
                            {formatDateTime(j.lastRunAt, i18n.language)}
                          </span>
                        )}
                        {j.lastDetail && (
                          <span className="block text-xs text-muted-foreground">
                            {j.lastDetail}
                          </span>
                        )}
                      </>
                    ) : (
                      <span className="text-muted-foreground">—</span>
                    )}
                  </TableCell>
                  <TableCell>
                    <Badge variant={j.enabled ? 'success' : 'secondary'}>
                      {j.enabled ? t('schedules.active') : t('schedules.paused')}
                    </Badge>
                  </TableCell>
                  <TableCell>
                    <div className="flex justify-end gap-1">
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.refresh.runNow', { name: j.name })}
                        disabled={run.isPending}
                        onClick={() => {
                          run.mutate(j)
                        }}
                      >
                        <Send aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t(j.enabled ? 'schedules.pause' : 'schedules.resume', {
                          name: j.name,
                        })}
                        disabled={toggle.isPending}
                        onClick={() => {
                          toggle.mutate(j)
                        }}
                      >
                        {j.enabled ? <Pause aria-hidden="true" /> : <Play aria-hidden="true" />}
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.edit', { name: j.name })}
                        onClick={() => {
                          setEditing(j)
                        }}
                      >
                        <Pencil aria-hidden="true" />
                      </Button>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('schedules.delete', { name: j.name })}
                        onClick={() => {
                          remove.mutate(j)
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
        <JobDialog
          job={editing === 'new' ? undefined : editing}
          onClose={() => {
            setEditing(null)
          }}
        />
      )}
    </section>
  )
}

const TABLE_NAME = /^[a-z0-9_]+$/

function JobDialog({ job, onClose }: { job: RefreshJob | undefined; onClose: () => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const { canListUsers, users } = useScheduleAccess()
  const sources = useQuery(dataSourcesQueryOptions)
  const uploads = (sources.data ?? []).filter((s) => s.kind === UPLOADS_KIND)
  const [form, setForm] = useState<RefreshJobInput>(() =>
    job
      ? jobToInput(job)
      : {
          name: '',
          kind: 'cache_warm',
          targetId: '',
          cron: '0 8 * * *',
          timezone: browserTimeZone(),
          enabled: true,
          warmUserIds: [],
          cacheTtlMinutes: 0,
        },
  )
  const set = (patch: Partial<RefreshJobInput>) => {
    setForm((f) => ({ ...f, ...patch }))
  }
  const save = useMutation({
    mutationFn: async (body: RefreshJobInput) =>
      job
        ? unwrap(
            await api.PUT('/api/v1/refresh-jobs/{jobId}', {
              params: { path: { jobId: job.id } },
              body,
            }),
          )
        : unwrap(await api.POST('/api/v1/refresh-jobs', { body })),
    onSuccess: async (j) => {
      toast.success(t('schedules.refresh.saved', { name: j.name }))
      await queryClient.invalidateQueries({ queryKey: scheduleKeys.jobs() })
      onClose()
    },
  })
  const warmIds = form.warmUserIds ?? []
  const formId = 'refresh-job-form'
  const tableInvalid = form.kind === 'materialise' && !TABLE_NAME.test(form.destTable ?? '')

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
            {job ? t('schedules.refresh.editTitle') : t('schedules.refresh.addTitle')}
          </DialogTitle>
          <DialogDescription>{t('schedules.refresh.formDescription')}</DialogDescription>
        </DialogHeader>
        <form
          id={formId}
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
          <SelectField
            label={t('schedules.refresh.kind')}
            value={form.kind}
            disabled={!!job}
            hint={t(`schedules.refresh.kindHints.${form.kind}`)}
            onChange={(e) => {
              const kind = e.target.value as RefreshJobInput['kind']
              setForm((f) => ({
                name: f.name,
                targetId: f.targetId,
                cron: f.cron,
                timezone: f.timezone,
                enabled: f.enabled,
                kind,
                ...(kind === 'cache_warm'
                  ? { warmUserIds: [], cacheTtlMinutes: 0 }
                  : { destTable: '', retentionDays: 0 }),
              }))
            }}
          >
            <option value="cache_warm">{t('schedules.refresh.kinds.cache_warm')}</option>
            <option value="materialise">{t('schedules.refresh.kinds.materialise')}</option>
          </SelectField>
          <QuestionPicker
            value={form.targetId}
            fixed={!!job}
            onChange={(targetId) => {
              set({ targetId })
            }}
          />
          <ScheduleFields
            cron={form.cron}
            timezone={form.timezone}
            onChange={(next) => {
              set(next)
            }}
          />
          {form.kind === 'cache_warm' ? (
            <>
              <Field
                label={t('schedules.refresh.cacheTtl')}
                hint={t('schedules.refresh.cacheTtlHint')}
                type="number"
                min={0}
                max={1440}
                value={form.cacheTtlMinutes ?? 0}
                onChange={(e) => {
                  set({ cacheTtlMinutes: Number(e.target.value) || 0 })
                }}
              />
              {canListUsers ? (
                <fieldset className="grid max-h-48 gap-2 overflow-y-auto rounded-lg border p-3">
                  <legend className="px-1 text-sm font-medium">
                    {t('schedules.refresh.warmUsers')}
                  </legend>
                  {users
                    .filter((u) => u.status === 'active')
                    .map((u) => (
                      <CheckboxField
                        key={u.id}
                        label={`${u.displayName} (${u.email})`}
                        checked={warmIds.includes(u.id)}
                        onChange={(e) => {
                          set({
                            warmUserIds: e.target.checked
                              ? [...warmIds, u.id]
                              : warmIds.filter((id) => id !== u.id),
                          })
                        }}
                      />
                    ))}
                </fieldset>
              ) : (
                <Field
                  label={t('schedules.refresh.warmUserIds')}
                  hint={t('schedules.refresh.warmUserIdsHint')}
                  value={warmIds.join(', ')}
                  onChange={(e) => {
                    set({
                      warmUserIds: e.target.value.split(/[\s,]+/).filter((id) => id !== ''),
                    })
                  }}
                />
              )}
            </>
          ) : (
            <>
              <SelectField
                label={t('schedules.refresh.destSource')}
                value={form.destSourceId ?? ''}
                required
                onChange={(e) => {
                  set({ destSourceId: e.target.value })
                }}
              >
                <option value="">{t('schedules.form.choose')}</option>
                {uploads.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.name}
                  </option>
                ))}
              </SelectField>
              <Field
                label={t('schedules.refresh.destTable')}
                hint={t('schedules.refresh.destTableHint')}
                value={form.destTable ?? ''}
                pattern="[a-z0-9_]+"
                required
                aria-invalid={tableInvalid && (form.destTable ?? '') !== '' ? true : undefined}
                onChange={(e) => {
                  set({ destTable: e.target.value })
                }}
              />
              <Field
                label={t('schedules.refresh.retentionDays')}
                hint={t('schedules.refresh.retentionHint')}
                type="number"
                min={0}
                max={3650}
                value={form.retentionDays ?? 0}
                onChange={(e) => {
                  set({ retentionDays: Number(e.target.value) || 0 })
                }}
              />
            </>
          )}
          <ProblemError error={save.error} />
        </form>
        <DialogFooter>
          <Button type="submit" form={formId} disabled={save.isPending || !form.targetId}>
            {save.isPending ? t('auth.working') : t('schedules.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
