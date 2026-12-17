// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { useMutation, useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { FileText, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { createReport, reportsQueryOptions } from '@/api/reports'
import { Field, FormError } from '@/components/auth/fields'
import { emptyReport } from '@/components/reports/model'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Card, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { formText } from '@/lib/form'
import { ensureSections } from '@/i18n/sections'

export const Route = createFileRoute('/reports')({
  loader: () => ensureSections('reports'),
  component: ReportsPage,
})

function ReportsPage() {
  const { t } = useTranslation()
  const list = useQuery(reportsQueryOptions)
  const [creating, setCreating] = useState(false)

  return (
    <>
      <PageHeader
        title={t('reports.title')}
        description={t('reports.description')}
        actions={
          <Button
            onClick={() => {
              setCreating(true)
            }}
          >
            <Plus aria-hidden="true" />
            {t('reports.create')}
          </Button>
        }
      />
      {list.isPending ? (
        <Skeleton className="h-40 w-full" />
      ) : list.isError ? (
        <p role="alert" className="text-sm text-destructive">
          {t('reports.loadError')}
        </p>
      ) : list.data.length === 0 ? (
        <EmptyState icon={FileText} title={t('reports.empty')}>
          {t('reports.emptyBody')}
        </EmptyState>
      ) : (
        <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {list.data.map((r) => (
            <li key={r.id}>
              <Card className="relative transition-colors hover:bg-muted/40">
                <CardHeader>
                  <CardTitle>
                    <Link
                      to="/reports/$reportId"
                      params={{ reportId: r.id }}
                      className="after:absolute after:inset-0"
                    >
                      {r.name}
                    </Link>
                  </CardTitle>
                  <CardDescription>
                    {r.description ||
                      t('reports.updated', {
                        date: new Intl.DateTimeFormat(defaultLocale(), {
                          dateStyle: 'medium',
                        }).format(new Date(r.updatedAt)),
                      })}
                  </CardDescription>
                </CardHeader>
              </Card>
            </li>
          ))}
        </ul>
      )}
      {creating && (
        <CreateReportDialog
          onClose={() => {
            setCreating(false)
          }}
        />
      )}
    </>
  )
}

function CreateReportDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const create = useMutation({
    mutationFn: (name: string) => createReport(name, emptyReport()),
    onSuccess: async (r) => {
      toast.success(t('reports.created'))
      onClose()
      await navigate({ to: '/reports/$reportId', params: { reportId: r.id } })
    },
  })
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            const name = formText(new FormData(e.currentTarget), 'name').trim()
            create.mutate(name || t('reports.defaultName'))
          }}
        >
          <DialogHeader>
            <DialogTitle>{t('reports.createTitle')}</DialogTitle>
            <DialogDescription>{t('reports.description')}</DialogDescription>
          </DialogHeader>
          <Field
            label={t('reports.nameLabel')}
            name="name"
            maxLength={200}
            placeholder={t('reports.defaultName')}
          />
          <FormError error={create.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              {t('reports.cancel')}
            </Button>
            <Button type="submit" disabled={create.isPending}>
              {t('reports.create')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
