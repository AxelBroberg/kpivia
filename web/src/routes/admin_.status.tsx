// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Activity } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, expectOk, unwrap } from '@/api/client'
import { statusQueryOptions } from '@/api/status'
import { QueryError } from '@/components/admin/common'
import { FormError } from '@/components/auth/fields'
import { PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'

export const Route = createFileRoute('/admin_/status')({
  component: StatusPage,
})

function StatusPage() {
  const { t } = useTranslation()
  const status = useQuery(statusQueryOptions)

  return (
    <>
      <PageHeader title={t('status.title')} description={t('status.description')} />
      {status.isPending ? (
        <Skeleton className="h-48 w-full" />
      ) : status.isError ? (
        <QueryError
          error={status.error}
          icon={Activity}
          title={t('status.title')}
          permission="settings.manage"
        />
      ) : (
        <div className="grid gap-6">
          <Card>
            <CardHeader>
              <CardTitle>{t('status.about')}</CardTitle>
              <CardDescription>{t('status.aboutBody')}</CardDescription>
            </CardHeader>
            <CardContent>
              <dl className="grid grid-cols-[max-content_1fr] gap-x-6 gap-y-2 text-sm">
                <Row label={t('status.version')} value={status.data.version.version} />
                <Row label={t('status.commit')} value={status.data.version.commit} />
                <Row label={t('status.built')} value={status.data.version.buildTime} />
                <Row label={t('status.go')} value={status.data.goVersion} />
                <Row label={t('status.roles')} value={status.data.roles} />
                <Row label={t('status.license')} value="AGPL-3.0-only" />
              </dl>
              <div className="mt-4 flex flex-wrap gap-3">
                <Button asChild variant="outline" size="sm">
                  <a href="/api/v1/notices" target="_blank" rel="noreferrer noopener">
                    {t('status.notices')}
                  </a>
                </Button>
                <Button asChild variant="outline" size="sm">
                  <a
                    href="https://github.com/AxelBroberg/kpivia"
                    target="_blank"
                    rel="noreferrer noopener"
                  >
                    {t('status.source')}
                  </a>
                </Button>
              </div>
            </CardContent>
          </Card>
          {status.data.alerts.length > 0 ? (
            <Card>
              <CardHeader>
                <CardTitle>{t('status.problems')}</CardTitle>
                <CardDescription>{t('status.problemsBody')}</CardDescription>
              </CardHeader>
              <CardContent>
                <ul className="grid gap-2 text-sm">
                  {status.data.alerts.map((a) => (
                    <li key={`${a.code}:${a.subject}`}>
                      {a.code === 'job_failed'
                        ? t('status.jobFailed', { kind: a.subject, count: a.count })
                        : t('status.deliveryFailed', { count: a.count })}
                    </li>
                  ))}
                </ul>
              </CardContent>
            </Card>
          ) : null}
          <Card>
            <CardHeader>
              <CardTitle>{t('status.health')}</CardTitle>
            </CardHeader>
            <CardContent>
              <dl className="grid grid-cols-[max-content_1fr] gap-x-6 gap-y-2 text-sm">
                {status.data.checks.map((c) => (
                  <Row key={c.name} label={c.name} value={c.status} />
                ))}
                <Row label={t('status.jobs')} value={yesNo(t, status.data.jobsRunning)} />
                <Row label={t('status.mail')} value={yesNo(t, status.data.mailConfigured)} />
                <Row
                  label={t('status.updateCheck')}
                  value={yesNo(t, status.data.updateCheckEnabled)}
                />
              </dl>
            </CardContent>
          </Card>
          <DiagnosticsCard />
          {status.data.mailConfigured ? <TestMailCard /> : null}
        </div>
      )}
    </>
  )
}

function yesNo(t: (key: 'status.yes' | 'status.no') => string, value: boolean) {
  return t(value ? 'status.yes' : 'status.no')
}

function Row({ label, value }: { label: string; value: string }) {
  return (
    <>
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="font-mono break-all">{value}</dd>
    </>
  )
}

function TestMailCard() {
  const { t } = useTranslation()
  const [to, setTo] = useState('')
  const send = useMutation({
    mutationFn: async () => {
      expectOk(await api.POST('/api/v1/admin/mail/test', { body: { to } }))
    },
    onSuccess: () => {
      toast.success(t('status.testSent', { to }))
    },
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('status.testMail')}</CardTitle>
        <CardDescription>{t('status.testMailBody')}</CardDescription>
      </CardHeader>
      <CardContent>
        <form
          className="flex flex-wrap items-end gap-3"
          onSubmit={(e) => {
            e.preventDefault()
            send.mutate()
          }}
        >
          <div className="grid gap-1.5">
            <Label htmlFor="test-mail-to">{t('status.testMailTo')}</Label>
            <Input
              id="test-mail-to"
              type="email"
              required
              value={to}
              onChange={(e) => {
                setTo(e.target.value)
              }}
            />
          </div>
          <Button type="submit" disabled={send.isPending}>
            {t('status.testMailSend')}
          </Button>
        </form>
        {send.isError ? <FormError error={send.error} /> : null}
      </CardContent>
    </Card>
  )
}

function DiagnosticsCard() {
  const { t } = useTranslation()
  const download = useMutation({
    mutationFn: async () => {
      const data = unwrap(await api.GET('/api/v1/admin/diagnostics'))
      const url = URL.createObjectURL(
        new Blob([JSON.stringify(data, null, 2)], { type: 'application/json' }),
      )
      const a = document.createElement('a')
      a.href = url
      a.download = `kpivia-diagnostics-${data.generatedAt.slice(0, 10)}.json`
      a.click()
      URL.revokeObjectURL(url)
    },
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('status.diagnostics')}</CardTitle>
        <CardDescription>{t('status.diagnosticsBody')}</CardDescription>
      </CardHeader>
      <CardContent>
        <Button
          variant="outline"
          disabled={download.isPending}
          onClick={() => {
            download.mutate()
          }}
        >
          {t('status.diagnosticsDownload')}
        </Button>
        {download.isError ? <FormError error={download.error} /> : null}
      </CardContent>
    </Card>
  )
}
