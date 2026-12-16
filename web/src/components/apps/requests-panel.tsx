// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronDown, ChevronRight } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  type AppRequest,
  type DataAppAction,
  type DataAppDefinition,
  actOnAppRequest,
  appRequestEventsOptions,
  appRequestsOptions,
  submitAppRequest,
  visibleTo,
} from '@/api/apps'
import { inputRowsOptions } from '@/api/inputs'
import { useErrorMessage } from '@/components/auth/hooks'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'

interface Props {
  appId: string
  definition: DataAppDefinition
  roles: readonly string[]
}

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i

/** The approval requests of an app: submit a row, act on requests, read the trail. */
export function RequestsPanel({ appId, definition, roles }: Props) {
  const { t } = useTranslation()
  const requests = useQuery(appRequestsOptions(appId))
  const tableId = definition.approval?.inputTableId ?? ''
  const rows = useQuery({ ...inputRowsOptions(tableId), enabled: tableId !== '' })
  const actions = (definition.actions ?? []).filter((a) => visibleTo(a.visibleTo, roles))
  const submits = actions.filter((a) => a.type === 'submit')
  const others = actions.filter((a) => a.type !== 'submit')

  // A short label for a row: its first non-empty value.
  const rowLabel = (rowId: string): string => {
    const row = rows.data?.find((r) => r.id === rowId)
    const first = row ? Object.values(row.values).find((v) => v !== null && v !== '') : undefined
    return typeof first === 'string' || typeof first === 'number'
      ? String(first)
      : rowId.slice(0, 8)
  }

  if (!definition.approval) {
    return <p className="text-sm text-muted-foreground">{t('apps.noApproval')}</p>
  }
  return (
    <div className="grid gap-4">
      {submits.length > 0 && (
        <SubmitForm
          appId={appId}
          actions={submits}
          rows={(rows.data ?? []).map((r) => ({ id: r.id, label: rowLabel(r.id) }))}
        />
      )}
      {requests.isPending ? (
        <Skeleton className="h-24 w-full" />
      ) : requests.isError ? (
        <p role="alert" className="text-sm text-destructive">
          {t('apps.loadError')}
        </p>
      ) : requests.data.length === 0 ? (
        <p className="text-sm text-muted-foreground">{t('apps.noRequests')}</p>
      ) : (
        <ul className="grid gap-2">
          {requests.data.map((r) => (
            <RequestItem
              key={r.id}
              appId={appId}
              request={r}
              label={rowLabel(r.rowId)}
              actions={others}
            />
          ))}
        </ul>
      )}
    </div>
  )
}

function SubmitForm({
  appId,
  actions,
  rows,
}: {
  appId: string
  actions: DataAppAction[]
  rows: { id: string; label: string }[]
}) {
  const { t } = useTranslation()
  const message = useErrorMessage()
  const qc = useQueryClient()
  const [rowId, setRowId] = useState('')
  const [comment, setComment] = useState('')
  const submit = useMutation({
    mutationFn: (actionId: string) =>
      submitAppRequest(appId, { actionId, rowId, comment: comment || undefined }),
    onSuccess: async () => {
      setComment('')
      setRowId('')
      await qc.invalidateQueries({ queryKey: ['data-app', appId, 'requests'] })
    },
  })
  return (
    <form
      className="grid gap-2 rounded-md border p-3"
      aria-label={t('apps.submitTitle')}
      onSubmit={(e) => {
        e.preventDefault()
      }}
    >
      <label className="grid gap-1 text-sm">
        {t('apps.row')}
        <NativeSelect
          value={rowId}
          onChange={(e) => {
            setRowId(e.target.value)
          }}
        >
          <option value="">{t('apps.chooseRow')}</option>
          {rows.map((r) => (
            <option key={r.id} value={r.id}>
              {r.label}
            </option>
          ))}
        </NativeSelect>
      </label>
      <label className="grid gap-1 text-sm">
        {t('apps.comment')}
        <Input
          value={comment}
          maxLength={2000}
          onChange={(e) => {
            setComment(e.target.value)
          }}
        />
      </label>
      {submit.isError && (
        <p role="alert" className="text-sm text-destructive">
          {message(submit.error)}
        </p>
      )}
      <div className="flex gap-2">
        {actions.map((a) => (
          <Button
            key={a.id}
            type="button"
            disabled={rowId === '' || submit.isPending}
            onClick={() => {
              submit.mutate(a.id)
            }}
          >
            {a.label}
          </Button>
        ))}
      </div>
    </form>
  )
}

function RequestItem({
  appId,
  request,
  label,
  actions,
}: {
  appId: string
  request: AppRequest
  label: string
  actions: DataAppAction[]
}) {
  const { t } = useTranslation()
  const message = useErrorMessage()
  const qc = useQueryClient()
  const [open, setOpen] = useState(false)
  const [comment, setComment] = useState('')
  const [assignee, setAssignee] = useState('')
  const act = useMutation({
    mutationFn: (a: DataAppAction) =>
      actOnAppRequest(appId, request.id, {
        actionId: a.id,
        comment: comment || undefined,
        assignee: a.type === 'assign' ? assignee : undefined,
      }),
    onSuccess: async () => {
      setComment('')
      await qc.invalidateQueries({ queryKey: ['data-app', appId, 'requests'] })
    },
  })
  const pending = request.state === 'pending'
  const usable = actions.filter((a) => pending || a.type === 'comment')
  const needsAssignee = usable.some((a) => a.type === 'assign')

  return (
    <li className="rounded-md border p-3">
      <div className="flex items-center gap-2">
        <Button
          variant="ghost"
          size="icon-sm"
          aria-expanded={open}
          aria-label={t(open ? 'apps.hideTrail' : 'apps.showTrail', { row: label })}
          onClick={() => {
            setOpen(!open)
          }}
        >
          {open ? <ChevronDown aria-hidden="true" /> : <ChevronRight aria-hidden="true" />}
        </Button>
        <span className="min-w-0 flex-1 truncate font-medium">{label}</span>
        <Badge variant={pending ? 'secondary' : 'outline'}>
          {t(`apps.state.${request.state}`)}
        </Badge>
        <span className="text-xs text-muted-foreground">
          {new Intl.DateTimeFormat(defaultLocale(), { dateStyle: 'medium' }).format(
            new Date(request.createdAt),
          )}
        </span>
      </div>
      {usable.length > 0 && (
        <div className="mt-2 grid gap-2">
          <Input
            aria-label={t('apps.commentFor', { row: label })}
            placeholder={t('apps.comment')}
            value={comment}
            maxLength={2000}
            onChange={(e) => {
              setComment(e.target.value)
            }}
          />
          {needsAssignee && (
            <Input
              aria-label={t('apps.assigneeFor', { row: label })}
              placeholder={t('apps.assignee')}
              value={assignee}
              onChange={(e) => {
                setAssignee(e.target.value)
              }}
            />
          )}
          <div className="flex flex-wrap gap-2">
            {usable.map((a) => (
              <Button
                key={a.id}
                size="sm"
                variant={a.type === 'reject' ? 'outline' : 'default'}
                disabled={act.isPending || (a.type === 'assign' && !UUID.test(assignee))}
                aria-label={`${a.label} ${label}`}
                onClick={() => {
                  act.mutate(a)
                }}
              >
                {a.label}
              </Button>
            ))}
          </div>
          {act.isError && (
            <p role="alert" className="text-sm text-destructive">
              {message(act.error)}
            </p>
          )}
        </div>
      )}
      {open && <Trail appId={appId} requestId={request.id} />}
    </li>
  )
}

function Trail({ appId, requestId }: { appId: string; requestId: string }) {
  const { t } = useTranslation()
  const events = useQuery(appRequestEventsOptions(appId, requestId))
  if (events.isPending) return <Skeleton className="mt-2 h-10 w-full" />
  if (events.isError) {
    return (
      <p role="alert" className="mt-2 text-sm text-destructive">
        {t('apps.loadError')}
      </p>
    )
  }
  return (
    <ol className="mt-2 grid gap-1 border-t pt-2 text-sm" aria-label={t('apps.trail')}>
      {events.data.map((e) => (
        <li key={e.seq}>
          <span className="font-medium">{t(`apps.action.${e.action}`)}</span>
          <span className="text-muted-foreground">
            {' '}
            ·{' '}
            {new Intl.DateTimeFormat(defaultLocale(), {
              dateStyle: 'medium',
              timeStyle: 'short',
            }).format(new Date(e.at))}
          </span>
          {e.comment && <p className="whitespace-pre-wrap">{e.comment}</p>}
        </li>
      ))}
    </ol>
  )
}
