// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useInfiniteQuery, useMutation } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { ScrollText, ShieldAlert, ShieldCheck } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  type AuditEvent,
  auditEventsQueryOptions,
  type AuditFilter,
  compactFilter,
} from '@/api/access'
import { api, unwrap } from '@/api/client'
import { QueryError } from '@/components/admin/common'
import { Field, FormError } from '@/components/auth/fields'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { formText } from '@/lib/form'
import { formatDateTime } from '@/lib/format-time'

export const Route = createFileRoute('/admin_/audit')({
  component: AuditPage,
})

const OUTCOMES = ['success', 'failure', 'denied'] as const
type Outcome = (typeof OUTCOMES)[number]

function AuditPage() {
  const { t } = useTranslation()
  const [filter, setFilter] = useState<AuditFilter>({})
  const events = useInfiniteQuery(auditEventsQueryOptions(filter))
  const verify = useMutation({
    mutationFn: async () => unwrap(await api.GET('/api/v1/audit/verification')),
  })

  const rows = events.data?.pages.flatMap((p) => p.events) ?? []
  return (
    <>
      <PageHeader
        title={t('audit.title')}
        description={t('audit.description')}
        actions={
          <Button
            variant="outline"
            disabled={verify.isPending}
            onClick={() => {
              verify.mutate()
            }}
          >
            <ShieldCheck aria-hidden="true" />
            {verify.isPending ? t('audit.verifying') : t('audit.verify')}
          </Button>
        }
      />
      <div aria-live="polite">
        {verify.data && (
          <p
            className={
              verify.data.ok
                ? 'mb-6 flex items-center gap-2 rounded-lg border border-success/25 bg-success/10 px-4 py-3 text-sm text-success'
                : 'mb-6 flex items-center gap-2 rounded-lg border border-destructive/25 bg-destructive/10 px-4 py-3 text-sm text-destructive'
            }
          >
            {verify.data.ok ? (
              <ShieldCheck aria-hidden="true" className="size-4 shrink-0" />
            ) : (
              <ShieldAlert aria-hidden="true" className="size-4 shrink-0" />
            )}
            {verify.data.ok
              ? t('audit.verifiedOk', { count: verify.data.events })
              : t('audit.verifiedBad', { count: verify.data.problemCount })}
          </p>
        )}
        {verify.isError && (
          <div className="mb-6">
            <FormError error={verify.error} />
          </div>
        )}
      </div>
      <Filters onApply={setFilter} />
      {events.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : events.isError ? (
        <QueryError
          error={events.error}
          icon={ScrollText}
          title={t('audit.title')}
          permission="audit.read"
        />
      ) : rows.length === 0 ? (
        <EmptyState icon={ScrollText} title={t('audit.empty')} />
      ) : (
        <>
          <EventsTable events={rows} />
          {events.hasNextPage && (
            <div className="mt-4 flex justify-center">
              <Button
                variant="outline"
                disabled={events.isFetchingNextPage}
                onClick={() => {
                  void events.fetchNextPage()
                }}
              >
                {t('audit.more')}
              </Button>
            </div>
          )}
        </>
      )}
    </>
  )
}

function Filters({ onApply }: { onApply: (f: AuditFilter) => void }) {
  const { t } = useTranslation()
  const outcomeId = useId()
  return (
    <form
      aria-label={t('audit.filters')}
      className="mb-6 grid gap-4 rounded-xl border bg-card p-4 sm:grid-cols-2 lg:grid-cols-[1fr_1fr_1fr_10rem_auto]"
      onSubmit={(e) => {
        e.preventDefault()
        const form = new FormData(e.currentTarget)
        const outcome = formText(form, 'outcome')
        onApply(
          compactFilter({
            action: formText(form, 'action'),
            actorId: formText(form, 'actorId'),
            targetId: formText(form, 'targetId'),
            outcome: OUTCOMES.includes(outcome as Outcome) ? (outcome as Outcome) : undefined,
          }),
        )
      }}
      onReset={() => {
        onApply({})
      }}
    >
      <Field
        label={t('audit.action')}
        name="action"
        maxLength={256}
        placeholder="auth."
        hint={t('audit.actionHint')}
      />
      <Field label={t('audit.actor')} name="actorId" maxLength={256} />
      <Field label={t('audit.target')} name="targetId" maxLength={256} />
      <div className="grid content-start gap-2">
        <Label htmlFor={outcomeId}>{t('audit.outcome')}</Label>
        <NativeSelect id={outcomeId} name="outcome" defaultValue="">
          <option value="">{t('audit.anyOutcome')}</option>
          {OUTCOMES.map((o) => (
            <option key={o} value={o}>
              {t(`audit.${o}`)}
            </option>
          ))}
        </NativeSelect>
      </div>
      <div className="flex items-start gap-2 pt-[1.375rem]">
        <Button type="submit">{t('audit.apply')}</Button>
        <Button type="reset" variant="ghost">
          {t('audit.reset')}
        </Button>
      </div>
    </form>
  )
}

function OutcomeBadge({ outcome }: { outcome: AuditEvent['outcome'] }) {
  const { t } = useTranslation()
  const variant = outcome === 'success' ? 'success' : outcome === 'denied' ? 'warning' : 'outline'
  return <Badge variant={variant}>{t(`audit.${outcome}`)}</Badge>
}

function Actor({ actor }: { actor: AuditEvent['actor'] }) {
  const { t } = useTranslation()
  if (actor.type === 'system') return <>{t('audit.system')}</>
  if (actor.type === 'anonymous') return <>{t('audit.anonymous')}</>
  return (
    <span className="grid">
      <span>{actor.name ?? t('audit.pseudonymised')}</span>
      {actor.id && (
        <span className="font-mono text-xs text-muted-foreground">{actor.id.slice(0, 8)}</span>
      )}
    </span>
  )
}

function EventsTable({ events }: { events: AuditEvent[] }) {
  const { t, i18n } = useTranslation()
  return (
    <div className="rounded-xl border bg-card">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead className="w-16">{t('audit.seq')}</TableHead>
            <TableHead>{t('audit.time')}</TableHead>
            <TableHead>{t('audit.actor')}</TableHead>
            <TableHead>{t('audit.action')}</TableHead>
            <TableHead>{t('audit.outcome')}</TableHead>
            <TableHead className="hidden lg:table-cell">{t('audit.details')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {events.map((e) => (
            <TableRow key={e.seq} className="align-top">
              <TableCell className="font-mono text-xs text-muted-foreground">{e.seq}</TableCell>
              <TableCell className="whitespace-nowrap">
                <time dateTime={e.occurredAt}>{formatDateTime(e.occurredAt, i18n.language)}</time>
              </TableCell>
              <TableCell>
                <Actor actor={e.actor} />
              </TableCell>
              <TableCell>
                <span className="font-mono text-xs">{e.action}</span>
                {e.target && (
                  <span className="block text-xs text-muted-foreground">
                    {e.target.type}
                    {e.target.id ? ` ${e.target.id.slice(0, 8)}` : ''}
                  </span>
                )}
              </TableCell>
              <TableCell>
                <OutcomeBadge outcome={e.outcome} />
              </TableCell>
              <TableCell className="hidden max-w-sm lg:table-cell">
                {Object.keys(e.details).length > 0 && (
                  <pre className="overflow-x-auto font-mono text-xs whitespace-pre-wrap text-muted-foreground">
                    {JSON.stringify(e.details)}
                  </pre>
                )}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}
