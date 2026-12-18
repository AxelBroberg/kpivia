// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { BadgeCheck, Copy, Download } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, expectOk, unwrap } from '@/api/client'
import {
  type LicenseAdmin,
  type LicenseSeats,
  licenseAdminQueryOptions,
  licenseSeatsQueryOptions,
} from '@/api/license'
import { QueryError } from '@/components/admin/common'
import { FormError } from '@/components/auth/fields'
import { PageHeader } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { ensureSections } from '@/i18n/sections'
import { cn } from '@/lib/utils'

export const Route = createFileRoute('/admin_/license')({
  loader: () => ensureSections('licenseAdmin'),
  component: LicensePage,
})

type BadgeVariant = 'success' | 'warning' | 'destructive' | 'secondary'

const STATUS_VARIANT: Record<string, BadgeVariant> = {
  active: 'success',
  grace: 'warning',
  expired: 'destructive',
  not_yet_valid: 'warning',
  invalid: 'destructive',
  community: 'secondary',
}

function LicensePage() {
  const { t } = useTranslation()
  const license = useQuery(licenseAdminQueryOptions)
  return (
    <>
      <PageHeader title={t('licenseAdmin.title')} description={t('licenseAdmin.description')} />
      {license.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : license.isError ? (
        <QueryError
          error={license.error}
          icon={BadgeCheck}
          title={t('licenseAdmin.title')}
          permission="settings.manage"
        />
      ) : (
        <div className="grid gap-6">
          <EditionCard data={license.data} />
          <SeatsCard licensed={license.data.license.licenseId !== ''} />
          <KeyCard data={license.data} />
        </div>
      )}
    </>
  )
}

function useFormatDate() {
  const { i18n } = useTranslation()
  return (iso: string) =>
    new Intl.DateTimeFormat(i18n.language, { dateStyle: 'long' }).format(new Date(iso))
}

function EditionCard({ data }: { data: LicenseAdmin }) {
  const { t } = useTranslation()
  const date = useFormatDate()
  const { license } = data
  const [copied, setCopied] = useState(false)
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('licenseAdmin.edition')}</CardTitle>
        <CardDescription>{t('licenseAdmin.editionBody')}</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        {license.status === 'grace' && license.graceEnds ? (
          <Notice tone="warning">
            {t('licenseAdmin.graceNotice', { date: date(license.graceEnds) })}
          </Notice>
        ) : null}
        {license.status === 'expired' ? (
          <Notice tone="danger">{t('licenseAdmin.expiredNotice')}</Notice>
        ) : null}
        {license.status === 'not_yet_valid' ? (
          <Notice tone="warning">{t('licenseAdmin.notYetValidNotice')}</Notice>
        ) : null}
        {license.status === 'invalid' ? (
          <Notice tone="danger">
            {t('licenseAdmin.invalidNotice', {
              reason: t(`licenseAdmin.reasons.${reasonKey(license.reason)}`),
            })}
          </Notice>
        ) : null}
        <dl className="grid grid-cols-[max-content_1fr] gap-x-6 gap-y-2 text-sm">
          <dt className="text-muted-foreground">{t('licenseAdmin.plan')}</dt>
          <dd className="font-medium">{t(`licenseAdmin.plans.${license.plan}`)}</dd>
          <dt className="text-muted-foreground">{t('licenseAdmin.statusLabel')}</dt>
          <dd>
            <Badge variant={STATUS_VARIANT[license.status] ?? 'secondary'}>
              {t(`licenseAdmin.statuses.${license.status}`)}
            </Badge>
          </dd>
          {license.company ? (
            <>
              <dt className="text-muted-foreground">{t('licenseAdmin.company')}</dt>
              <dd>{license.company}</dd>
            </>
          ) : null}
          {license.licenseId ? (
            <>
              <dt className="text-muted-foreground">{t('licenseAdmin.licenseId')}</dt>
              <dd>
                <code>{license.licenseId}</code>
              </dd>
            </>
          ) : null}
          {license.expires ? (
            <>
              <dt className="text-muted-foreground">{t('licenseAdmin.expires')}</dt>
              <dd>{date(license.expires)}</dd>
            </>
          ) : null}
          {license.graceEnds && (license.status === 'grace' || license.status === 'active') ? (
            <>
              <dt className="text-muted-foreground">{t('licenseAdmin.graceEnds')}</dt>
              <dd>{date(license.graceEnds)}</dd>
            </>
          ) : null}
          <dt className="text-muted-foreground">{t('licenseAdmin.source')}</dt>
          <dd>{t(`licenseAdmin.sources.${data.source}`)}</dd>
          {data.instanceId ? (
            <>
              <dt className="text-muted-foreground">{t('licenseAdmin.instanceId')}</dt>
              <dd className="flex flex-wrap items-center gap-2">
                <code>{data.instanceId}</code>
                <Button
                  type="button"
                  variant="ghost"
                  size="icon-sm"
                  aria-label={t('licenseAdmin.copy')}
                  onClick={() => {
                    void navigator.clipboard.writeText(data.instanceId).then(() => {
                      setCopied(true)
                      toast.success(t('licenseAdmin.copied'))
                    })
                  }}
                >
                  <Copy aria-hidden="true" />
                </Button>
                <span className="sr-only" role="status">
                  {copied ? t('licenseAdmin.copied') : ''}
                </span>
              </dd>
            </>
          ) : null}
        </dl>
        {data.instanceId ? (
          <p className="text-xs text-muted-foreground">{t('licenseAdmin.instanceIdHint')}</p>
        ) : null}
      </CardContent>
    </Card>
  )
}

const REASONS = [
  'malformed',
  'unknown_key',
  'bad_signature',
  'invalid_claims',
  'other_instance',
] as const

function reasonKey(reason: string): (typeof REASONS)[number] {
  return REASONS.find((r) => r === reason) ?? 'malformed'
}

function Notice({ tone, children }: { tone: 'warning' | 'danger'; children: React.ReactNode }) {
  return (
    <p
      role="status"
      className={cn(
        'rounded-md border p-3 text-sm',
        tone === 'danger'
          ? 'border-destructive/50 bg-destructive/5'
          : 'border-warning/40 bg-warning/5',
      )}
    >
      {children}
    </p>
  )
}

function SeatsCard({ licensed }: { licensed: boolean }) {
  const { t } = useTranslation()
  const date = useFormatDate()
  const seats = useQuery(licenseSeatsQueryOptions)
  const report = useMutation({
    mutationFn: async () => {
      const r = unwrap(await api.GET('/api/v1/admin/license/usage-report'))
      const blob = new Blob([JSON.stringify(r, null, 2)], { type: 'application/json' })
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `kpivia-usage-report-${new Date().toISOString().slice(0, 10)}.json`
      a.rel = 'noopener'
      document.body.append(a)
      a.click()
      a.remove()
      setTimeout(() => {
        URL.revokeObjectURL(url)
      }, 0)
    },
  })
  const data: LicenseSeats | undefined = seats.data
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('licenseAdmin.seatsTitle')}</CardTitle>
        <CardDescription>
          {t('licenseAdmin.seatsBody', { days: data?.windowDays ?? 30 })}
        </CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        {seats.isPending ? (
          <Skeleton className="h-16 w-full" />
        ) : seats.isError || !data ? (
          <FormError error={seats.error} />
        ) : (
          <>
            {data.blocking ? (
              <Notice tone="danger">{t('licenseAdmin.blockingNotice')}</Notice>
            ) : data.overLimit && data.courtesyEnds ? (
              <Notice tone="warning">
                {t('licenseAdmin.overNotice', { date: date(data.courtesyEnds) })}
              </Notice>
            ) : data.atLimit ? (
              <Notice tone="warning">{t('licenseAdmin.atLimitNotice')}</Notice>
            ) : null}
            {!data.enforced && !licensed ? (
              <p className="text-sm text-muted-foreground">{t('licenseAdmin.noSeats')}</p>
            ) : null}
            <div className="grid gap-4 sm:grid-cols-2">
              <Meter label={t('licenseAdmin.named')} used={data.named} limit={data.namedLimit} />
              <Meter
                label={t('licenseAdmin.viewers')}
                used={data.viewers}
                limit={data.viewerLimit}
              />
            </div>
            {licensed ? (
              <div className="grid gap-2 border-t pt-4">
                <p className="text-sm font-medium">{t('licenseAdmin.reportTitle')}</p>
                <p className="max-w-prose text-sm text-muted-foreground">
                  {t('licenseAdmin.reportBody')}
                </p>
                <FormError error={report.error} />
                <div>
                  <Button
                    type="button"
                    variant="outline"
                    size="sm"
                    disabled={report.isPending}
                    onClick={() => {
                      report.mutate()
                    }}
                  >
                    <Download aria-hidden="true" />
                    {t('licenseAdmin.download')}
                  </Button>
                </div>
              </div>
            ) : null}
          </>
        )}
      </CardContent>
    </Card>
  )
}

function Meter({ label, used, limit }: { label: string; used: number; limit: number }) {
  const { t } = useTranslation()
  const id = useId()
  const over = limit > 0 && used > limit
  const pct = limit > 0 ? Math.min(100, Math.round((used / limit) * 100)) : 0
  return (
    <div className="grid gap-1.5">
      <div className="flex items-baseline justify-between gap-2 text-sm">
        <span id={id} className="font-medium">
          {label}
        </span>
        <span className={cn('tabular-nums', over && 'font-medium text-destructive')}>
          {limit > 0
            ? t('licenseAdmin.usage', { used, limit })
            : t('licenseAdmin.usageUnlimited', { used })}
        </span>
      </div>
      {limit > 0 ? (
        <div
          role="progressbar"
          aria-labelledby={id}
          aria-valuemin={0}
          aria-valuemax={limit}
          aria-valuenow={Math.min(used, limit)}
          aria-valuetext={t('licenseAdmin.usage', { used, limit })}
          className="h-2 overflow-hidden rounded-full bg-muted"
        >
          <div
            className={cn('h-full', over ? 'bg-destructive' : 'bg-brand')}
            style={{ width: `${String(pct)}%` }}
          />
        </div>
      ) : null}
    </div>
  )
}

function KeyCard({ data }: { data: LicenseAdmin }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const id = useId()
  const [key, setKey] = useState('')
  const [confirming, setConfirming] = useState(false)
  const refresh = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: licenseAdminQueryOptions.queryKey }),
      queryClient.invalidateQueries({ queryKey: licenseSeatsQueryOptions.queryKey }),
      queryClient.invalidateQueries({ queryKey: ['license'] }),
    ])
  }
  const upload = useMutation({
    mutationFn: async () => unwrap(await api.PUT('/api/v1/admin/license', { body: { key } })),
    onSuccess: async () => {
      setKey('')
      toast.success(t('licenseAdmin.activated'))
      await refresh()
    },
  })
  const remove = useMutation({
    mutationFn: async () => {
      expectOk(await api.DELETE('/api/v1/admin/license'))
    },
    onSuccess: async () => {
      setConfirming(false)
      toast.success(t('licenseAdmin.removed'))
      await refresh()
    },
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('licenseAdmin.keyTitle')}</CardTitle>
        <CardDescription>{t('licenseAdmin.keyBody')}</CardDescription>
      </CardHeader>
      <CardContent>
        {!data.canReplace ? (
          <p className="text-sm">{t('licenseAdmin.managedByEnvironment')}</p>
        ) : (
          <form
            className="grid gap-4"
            onSubmit={(e) => {
              e.preventDefault()
              if (key.trim() !== '') upload.mutate()
            }}
          >
            <div className="grid gap-2">
              <Label htmlFor={id}>{t('licenseAdmin.keyLabel')}</Label>
              <textarea
                id={id}
                rows={4}
                value={key}
                spellCheck={false}
                autoComplete="off"
                autoCapitalize="off"
                aria-describedby={`${id}-hint`}
                onChange={(e) => {
                  setKey(e.target.value)
                }}
                className="min-h-24 w-full rounded-md border border-input bg-transparent px-3 py-2 font-mono text-base shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 md:text-sm dark:bg-input/30"
              />
              <p id={`${id}-hint`} className="text-xs text-muted-foreground">
                {t('licenseAdmin.keyHint')}
              </p>
            </div>
            <FormError error={upload.error ?? remove.error} />
            <div className="flex flex-wrap gap-3">
              <Button type="submit" disabled={upload.isPending || key.trim() === ''}>
                {data.source === 'uploaded'
                  ? t('licenseAdmin.replace')
                  : t('licenseAdmin.activate')}
              </Button>
              {data.source === 'uploaded' && !confirming ? (
                <Button
                  type="button"
                  variant="outline"
                  onClick={() => {
                    setConfirming(true)
                  }}
                >
                  {t('licenseAdmin.remove')}
                </Button>
              ) : null}
            </div>
            {confirming ? (
              <div role="alert" className="grid gap-3 rounded-md border border-destructive/50 p-3">
                <p className="text-sm">{t('licenseAdmin.removeConfirm')}</p>
                <div className="flex flex-wrap gap-3">
                  <Button
                    type="button"
                    variant="destructive"
                    disabled={remove.isPending}
                    onClick={() => {
                      remove.mutate()
                    }}
                  >
                    {t('licenseAdmin.removeYes')}
                  </Button>
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => {
                      setConfirming(false)
                    }}
                  >
                    {t('licenseAdmin.removeNo')}
                  </Button>
                </div>
              </div>
            ) : null}
          </form>
        )}
      </CardContent>
    </Card>
  )
}
