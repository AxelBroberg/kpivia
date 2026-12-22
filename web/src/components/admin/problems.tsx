// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, expectOk, unwrap } from '@/api/client'
import type { components } from '@/api/schema.gen'
import { statusQueryOptions } from '@/api/status'
import { FormError } from '@/components/auth/fields'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

type Problem = components['schemas']['OpsAlert']

/** The message group in the `status` namespace for each kind of job. */
const jobGroups = {
  'catalog.sync': 'dataSource',
  'extract.refresh': 'extract',
  'refresh.run': 'refresh',
  'alert.evaluate': 'alert',
  'follow.send': 'follow',
  'schedule.run': 'schedule',
} as const

function groupOf(p: Problem) {
  if (p.code === 'delivery_failed') return 'delivery'
  return p.subject in jobGroups ? jobGroups[p.subject as keyof typeof jobGroups] : 'otherJob'
}

/** Recent unresolved failures, each with what failed and what to do. */
export function ProblemsCard({ alerts }: { alerts: Problem[] }) {
  const { t } = useTranslation()
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('status.problems')}</CardTitle>
        <CardDescription>{t('status.problemsBody')}</CardDescription>
      </CardHeader>
      <CardContent>
        <ul className="grid divide-y text-sm">
          {alerts.map((p) => (
            <ProblemRow key={`${p.code}:${p.subject}:${p.targetId ?? ''}`} problem={p} />
          ))}
        </ul>
      </CardContent>
    </Card>
  )
}

function ProblemRow({ problem: p }: { problem: Problem }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const group = groupOf(p)
  const refresh = () => queryClient.invalidateQueries({ queryKey: statusQueryOptions.queryKey })

  let title: string
  if (group === 'otherJob') title = t('status.otherJobTitle', { kind: p.subject })
  else if (p.targetName) title = t(`status.${group}Title`, { name: p.targetName })
  else title = t(group === 'dataSource' ? 'status.dataSourceGone' : 'status.itemGone')

  const dismiss = useMutation({
    mutationFn: async () => {
      expectOk(
        await api.POST('/api/v1/admin/status/problems/dismiss', {
          body: { code: p.code, subject: p.subject, targetId: p.targetId, before: p.last },
        }),
      )
    },
    onSuccess: refresh,
  })
  const sync = useMutation({
    mutationFn: async (dataSourceId: string) => {
      unwrap(
        await api.POST('/api/v1/datasources/{dataSourceId}/sync', {
          params: { path: { dataSourceId } },
        }),
      )
    },
    onSuccess: async () => {
      toast.success(t('status.syncQueued'))
      await refresh()
    },
  })

  const source = group === 'dataSource' && p.targetName ? p.targetId : undefined
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-2 py-3 first:pt-0 last:pb-0">
      <div className="min-w-60 flex-1">
        <p className="font-medium break-words">{title}</p>
        <p>{t(`status.${group}What`, { count: p.count })}</p>
        <p className="text-muted-foreground">{t(`status.${group}Hint`)}</p>
      </div>
      <div className="flex flex-wrap gap-2">
        {source ? (
          <>
            <Button asChild variant="outline" size="sm">
              <Link to="/data-sources/$dataSourceId" params={{ dataSourceId: source }}>
                {t('status.openDataSource')}
              </Link>
            </Button>
            <Button
              variant="outline"
              size="sm"
              disabled={sync.isPending}
              onClick={() => {
                sync.mutate(source)
              }}
            >
              {t('status.syncAgain')}
            </Button>
          </>
        ) : null}
        {group === 'extract' ? (
          <Button asChild variant="outline" size="sm">
            <Link to="/extracts">{t('status.openExtracts')}</Link>
          </Button>
        ) : null}
        {group !== 'dataSource' && group !== 'extract' && group !== 'otherJob' ? (
          <Button asChild variant="outline" size="sm">
            <Link to="/schedules">{t('status.openSchedules')}</Link>
          </Button>
        ) : null}
        <Button
          variant="ghost"
          size="sm"
          aria-label={t('status.dismissLabel', { title })}
          disabled={dismiss.isPending}
          onClick={() => {
            dismiss.mutate()
          }}
        >
          {t('status.dismiss')}
        </Button>
      </div>
      {dismiss.isError ? <FormError error={dismiss.error} /> : null}
      {sync.isError ? <FormError error={sync.error} /> : null}
    </li>
  )
}
