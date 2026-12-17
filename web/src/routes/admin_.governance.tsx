// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Download, ShieldCheck } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  type AccessReviewEntry,
  accessReviewCsvUrl,
  accessReviewQueryOptions,
  type UsageReport,
  usageQueryOptions,
} from '@/api/governance'
import { QueryError } from '@/components/admin/common'
import { PageHeader } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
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
import { formatDateTime } from '@/lib/format-time'
import { ensureSections } from '@/i18n/sections'

export const Route = createFileRoute('/admin_/governance')({
  loader: () => ensureSections('governance'),
  component: GovernancePage,
})

const PERIODS = [7, 30, 90, 365] as const
const INACTIVE_AFTER = [30, 60, 90, 180] as const

function GovernancePage() {
  const { t } = useTranslation()
  return (
    <>
      <PageHeader title={t('governance.title')} description={t('governance.description')} />
      <div className="grid gap-8">
        <UsageSection />
        <ReviewSection />
      </div>
    </>
  )
}

function UsageSection() {
  const { t } = useTranslation()
  const periodId = useId()
  const [days, setDays] = useState<number>(30)
  const usage = useQuery(usageQueryOptions(days))
  return (
    <section aria-labelledby={`${periodId}-h`} className="grid gap-4">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <h2 id={`${periodId}-h`} className="text-lg font-semibold">
          {t('governance.usage.title')}
        </h2>
        <div className="grid gap-1">
          <Label htmlFor={periodId}>{t('governance.period')}</Label>
          <NativeSelect
            id={periodId}
            value={days}
            onChange={(e) => {
              setDays(Number(e.target.value))
            }}
          >
            {PERIODS.map((d) => (
              <option key={d} value={d}>
                {t('governance.periodDays', { count: d })}
              </option>
            ))}
          </NativeSelect>
        </div>
      </div>
      {usage.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : usage.isError ? (
        <QueryError
          error={usage.error}
          icon={ShieldCheck}
          title={t('governance.usage.title')}
          permission="governance.read"
        />
      ) : (
        <UsageBody report={usage.data} />
      )}
    </section>
  )
}

function UsageBody({ report }: { report: UsageReport }) {
  const { t, i18n } = useTranslation()
  const peak = Math.max(1, ...report.daily.map((d) => d.queries))
  const day = new Intl.DateTimeFormat(i18n.language, { month: 'short', day: 'numeric' })
  return (
    <>
      <dl className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <Stat
          label={t('governance.usage.activePeople')}
          value={report.users.active}
          hint={t('governance.usage.activePeopleHint', { count: report.users.activeInPeriod })}
        />
        <Stat
          label={t('governance.usage.queries')}
          value={report.totalQueries}
          hint={t('governance.usage.queriesHint', { count: report.totalFailures })}
        />
        <Stat label={t('governance.usage.queriers')} value={report.distinctQueriers} />
        <Stat label={t('governance.usage.neverSignedIn')} value={report.users.neverSignedIn} />
      </dl>
      <Card>
        <CardHeader>
          <CardTitle>{t('governance.usage.daily')}</CardTitle>
        </CardHeader>
        <CardContent>
          {report.totalQueries === 0 ? (
            <p className="text-sm text-muted-foreground">{t('governance.usage.noQueries')}</p>
          ) : (
            <ul
              className="flex h-32 items-end gap-px"
              aria-label={t('governance.usage.daily')}
            >
              {report.daily.map((d) => (
                <li
                  key={d.day}
                  className="flex h-full flex-1 items-end"
                  aria-label={t('governance.usage.dailyLabel', {
                    day: day.format(new Date(`${d.day}T00:00:00Z`)),
                    count: d.queries,
                    failed: d.failures,
                  })}
                  title={t('governance.usage.dailyLabel', {
                    day: day.format(new Date(`${d.day}T00:00:00Z`)),
                    count: d.queries,
                    failed: d.failures,
                  })}
                >
                  <span
                    aria-hidden="true"
                    className="block w-full rounded-t-sm bg-brand"
                    style={{ height: `${String(Math.max(2, (d.queries / peak) * 100))}%` }}
                  />
                </li>
              ))}
            </ul>
          )}
        </CardContent>
      </Card>
      <div className="grid gap-6 lg:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle>{t('governance.usage.topQueriers')}</CardTitle>
          </CardHeader>
          <CardContent>
            {report.topQueriers.length === 0 ? (
              <p className="text-sm text-muted-foreground">{t('governance.usage.noQueries')}</p>
            ) : (
              <ol className="grid gap-2 text-sm">
                {report.topQueriers.map((q) => (
                  <li key={q.principal} className="flex justify-between gap-4">
                    <span className="truncate">
                      {q.displayName ||
                        (q.principal === 'anonymous'
                          ? t('governance.usage.anonymous')
                          : q.principal)}
                    </span>
                    <span className="text-muted-foreground tabular-nums">
                      {t('governance.usage.queriesCount', { count: q.queries })}
                    </span>
                  </li>
                ))}
              </ol>
            )}
          </CardContent>
        </Card>
        <StaleCard report={report} />
      </div>
    </>
  )
}

function Stat({ label, value, hint }: { label: string; value: number; hint?: string }) {
  const { i18n } = useTranslation()
  return (
    <div className="rounded-xl border bg-card p-4">
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="mt-1 text-2xl font-semibold tabular-nums">
        {new Intl.NumberFormat(i18n.language).format(value)}
      </dd>
      {hint && <dd className="mt-1 text-xs text-muted-foreground">{hint}</dd>}
    </div>
  )
}

function StaleCard({ report }: { report: UsageReport }) {
  const { t, i18n } = useTranslation()
  const omitted = report.staleItemsTotal - report.staleItems.length
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('governance.stale.title')}</CardTitle>
        <CardDescription>
          {t('governance.stale.description', { count: report.staleDays })}
        </CardDescription>
      </CardHeader>
      <CardContent>
        {report.staleItems.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('governance.stale.none')}</p>
        ) : (
          <>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t('governance.stale.name')}</TableHead>
                  <TableHead>{t('governance.stale.kind')}</TableHead>
                  <TableHead>{t('governance.stale.updated')}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {report.staleItems.map((item) => (
                  <TableRow key={item.id}>
                    <TableCell className="max-w-48 truncate">{item.name}</TableCell>
                    <TableCell>{item.kind}</TableCell>
                    <TableCell>{formatDateTime(item.updatedAt, i18n.language)}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
            {omitted > 0 && (
              <p className="mt-2 text-xs text-muted-foreground">
                {t('governance.stale.more', { count: omitted })}
              </p>
            )}
          </>
        )}
      </CardContent>
    </Card>
  )
}

function ReviewSection() {
  const { t } = useTranslation()
  const id = useId()
  const [inactive, setInactive] = useState<number>(90)
  const review = useQuery(accessReviewQueryOptions(inactive))
  return (
    <section aria-labelledby={`${id}-h`} className="grid gap-4">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div className="grid gap-1">
          <h2 id={`${id}-h`} className="text-lg font-semibold">
            {t('governance.review.title')}
          </h2>
          <p className="max-w-prose text-sm text-muted-foreground">
            {t('governance.review.description')}
          </p>
        </div>
        <div className="flex items-end gap-3">
          <div className="grid gap-1">
            <Label htmlFor={id}>{t('governance.review.inactiveAfter')}</Label>
            <NativeSelect
              id={id}
              value={inactive}
              onChange={(e) => {
                setInactive(Number(e.target.value))
              }}
            >
              {INACTIVE_AFTER.map((d) => (
                <option key={d} value={d}>
                  {t('governance.review.inactiveDays', { count: d })}
                </option>
              ))}
            </NativeSelect>
          </div>
          <Button asChild variant="outline">
            <a href={accessReviewCsvUrl(inactive)} download>
              <Download aria-hidden="true" />
              {t('governance.review.download')}
            </a>
          </Button>
        </div>
      </div>
      {review.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : review.isError ? (
        <QueryError
          error={review.error}
          icon={ShieldCheck}
          title={t('governance.review.title')}
          permission="governance.read"
        />
      ) : (
        <>
          <p
            className={
              review.data.flagged > 0
                ? 'text-sm font-medium text-warning'
                : 'text-sm font-medium text-success'
            }
          >
            {review.data.flagged > 0
              ? t('governance.review.flagged', { count: review.data.flagged })
              : t('governance.review.allClear')}
          </p>
          {review.data.entries.length === 0 ? (
            <p className="text-sm text-muted-foreground">{t('governance.review.empty')}</p>
          ) : (
            <ReviewTable entries={review.data.entries} />
          )}
        </>
      )}
    </section>
  )
}

function ReviewTable({ entries }: { entries: AccessReviewEntry[] }) {
  const { t, i18n } = useTranslation()
  return (
    <div className="overflow-x-auto rounded-xl border">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('governance.review.account')}</TableHead>
            <TableHead>{t('governance.review.status')}</TableHead>
            <TableHead>{t('governance.review.lastSignIn')}</TableHead>
            <TableHead>{t('governance.review.mfa')}</TableHead>
            <TableHead>{t('governance.review.roles')}</TableHead>
            <TableHead>{t('governance.review.groups')}</TableHead>
            <TableHead className="text-right">{t('governance.review.grants')}</TableHead>
            <TableHead>{t('governance.review.flags')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {entries.map((e) => (
            <TableRow key={e.userId}>
              <TableCell>
                <div className="font-medium">{e.displayName}</div>
                <div className="text-xs text-muted-foreground">
                  {e.email}
                  {e.kind === 'service_account' && ` · ${t('governance.review.serviceAccount')}`}
                </div>
              </TableCell>
              <TableCell>{t(`governance.status.${e.status}`)}</TableCell>
              <TableCell>
                {e.lastLoginAt
                  ? formatDateTime(e.lastLoginAt, i18n.language)
                  : t('governance.review.never')}
              </TableCell>
              <TableCell>
                {e.kind === 'service_account'
                  ? '–'
                  : e.mfa
                    ? t('governance.review.yes')
                    : t('governance.review.no')}
              </TableCell>
              <TableCell>
                {[
                  ...e.roles,
                  ...e.groupRoles
                    .filter((r) => !e.roles.includes(r))
                    .map((r) => t('governance.review.viaGroup', { role: r })),
                ].join(', ') || t('governance.review.none')}
              </TableCell>
              <TableCell>{e.groups.join(', ') || t('governance.review.none')}</TableCell>
              <TableCell className="text-right tabular-nums">{e.resourceGrants}</TableCell>
              <TableCell>
                <div className="flex flex-wrap gap-1">
                  {e.flags.map((f) => (
                    <Badge key={f} variant="warning">
                      {t(`governance.flag.${f}`)}
                    </Badge>
                  ))}
                </div>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}
