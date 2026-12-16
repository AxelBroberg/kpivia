// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Check, Circle } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { statusQueryOptions } from '@/api/status'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

/**
 * First-run checklist for administrators: what a working installation needs
 * and which of it is still open. It disappears once every step is done.
 */
export function SetupChecklist() {
  const { t } = useTranslation()
  const status = useQuery({ ...statusQueryOptions, retry: false })
  const setup = status.data?.setup
  if (!setup) return null
  const steps = [
    {
      key: 'publicUrl',
      done: setup.publicUrl,
      to: '/admin/status' as const,
      label: t('setup.publicUrl'),
      hint: t('setup.publicUrlHint'),
    },
    {
      key: 'mail',
      done: setup.mail,
      to: '/admin/status' as const,
      label: t('setup.mail'),
      hint: t('setup.mailHint'),
    },
    {
      key: 'dataSource',
      done: setup.dataSource,
      to: '/data-sources' as const,
      label: t('setup.dataSource'),
      hint: t('setup.dataSourceHint'),
    },
    {
      key: 'dashboard',
      done: setup.dashboard,
      to: '/dashboards' as const,
      label: t('setup.dashboard'),
      hint: t('setup.dashboardHint'),
    },
  ]
  if (steps.every((s) => s.done)) return null
  return (
    <Card className="mb-6">
      <CardHeader>
        <CardTitle>{t('setup.title')}</CardTitle>
        <CardDescription>{t('setup.body')}</CardDescription>
      </CardHeader>
      <CardContent>
        <ul className="grid gap-2 text-sm">
          {steps.map((s) => (
            <li key={s.key} className="flex items-start gap-2">
              {s.done ? (
                <Check aria-label={t('setup.done')} className="mt-0.5 size-4 text-brand" />
              ) : (
                <Circle aria-label={t('setup.todo')} className="mt-0.5 size-4" />
              )}
              <span>
                {s.done ? (
                  s.label
                ) : (
                  <Link
                    to={s.to}
                    className="inline-flex items-center underline underline-offset-4 pointer-coarse:min-h-11"
                  >
                    {s.label}
                  </Link>
                )}
                {s.done ? null : <span className="block text-muted-foreground">{s.hint}</span>}
              </span>
            </li>
          ))}
        </ul>
      </CardContent>
    </Card>
  )
}
