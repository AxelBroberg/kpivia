// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { useMutation, useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { LayoutDashboard, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { contentListOptions } from '@/api/dashboards'
import { api, unwrap } from '@/api/client'
import { Field, FormError } from '@/components/auth/fields'
import { emptyDefinition } from '@/components/dashboard/model'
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

export const Route = createFileRoute('/dashboards')({
  component: DashboardsPage,
})

function DashboardsPage() {
  const { t } = useTranslation()
  const list = useQuery(contentListOptions('dashboard'))
  const [creating, setCreating] = useState(false)

  return (
    <>
      <PageHeader
        title={t('dashboards.title')}
        description={t('dashboards.description')}
        actions={
          <Button
            onClick={() => {
              setCreating(true)
            }}
          >
            <Plus aria-hidden="true" />
            {t('dashboards.create')}
          </Button>
        }
      />
      {list.isPending ? (
        <Skeleton className="h-40 w-full" />
      ) : list.isError ? (
        <p role="alert" className="text-sm text-destructive">
          {t('dashboards.loadError')}
        </p>
      ) : list.data.length === 0 ? (
        <EmptyState icon={LayoutDashboard} title={t('dashboards.empty')}>
          {t('dashboards.emptyBody')}
        </EmptyState>
      ) : (
        <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {list.data.map((d) => (
            <li key={d.id}>
              <Card className="relative transition-colors hover:bg-muted/40">
                <CardHeader>
                  <CardTitle>
                    <Link
                      to="/dashboards/$dashboardId"
                      params={{ dashboardId: d.id }}
                      className="after:absolute after:inset-0"
                    >
                      {d.name}
                    </Link>
                  </CardTitle>
                  <CardDescription>
                    {d.description ||
                      t('dashboards.updated', {
                        date: new Intl.DateTimeFormat(defaultLocale(), {
                          dateStyle: 'medium',
                        }).format(new Date(d.updatedAt)),
                      })}
                  </CardDescription>
                </CardHeader>
              </Card>
            </li>
          ))}
        </ul>
      )}
      {creating && (
        <CreateDashboardDialog
          onClose={() => {
            setCreating(false)
          }}
        />
      )}
    </>
  )
}

function CreateDashboardDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const create = useMutation({
    mutationFn: async (name: string) =>
      unwrap(
        await api.POST('/api/v1/dashboards', {
          body: { name, definition: emptyDefinition(t('dashboards.firstTab')) },
        }),
      ),
    onSuccess: async (d) => {
      toast.success(t('dashboards.saved'))
      onClose()
      await navigate({
        to: '/dashboards/$dashboardId',
        params: { dashboardId: d.id },
        search: { edit: true },
      })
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
            create.mutate(name || t('dashboards.defaultName'))
          }}
        >
          <DialogHeader>
            <DialogTitle>{t('dashboards.createTitle')}</DialogTitle>
            <DialogDescription>{t('dashboards.description')}</DialogDescription>
          </DialogHeader>
          <Field
            label={t('dashboards.nameLabel')}
            name="name"
            maxLength={200}
            placeholder={t('dashboards.defaultName')}
          />
          <FormError error={create.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              {t('dashboards.cancel')}
            </Button>
            <Button type="submit" disabled={create.isPending}>
              {t('dashboards.create')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
