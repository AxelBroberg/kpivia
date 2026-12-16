// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { AppWindow, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, unwrap } from '@/api/client'
import { contentListOptions } from '@/api/dashboards'
import { Field, FormError } from '@/components/auth/fields'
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

export const Route = createFileRoute('/apps')({
  component: AppsPage,
})

function AppsPage() {
  const { t } = useTranslation()
  const list = useQuery(contentListOptions('app'))
  const [creating, setCreating] = useState(false)

  return (
    <>
      <PageHeader
        title={t('apps.title')}
        description={t('apps.description')}
        actions={
          <Button
            onClick={() => {
              setCreating(true)
            }}
          >
            <Plus aria-hidden="true" />
            {t('apps.create')}
          </Button>
        }
      />
      {list.isPending ? (
        <Skeleton className="h-40 w-full" />
      ) : list.isError ? (
        <p role="alert" className="text-sm text-destructive">
          {t('apps.loadError')}
        </p>
      ) : list.data.length === 0 ? (
        <EmptyState icon={AppWindow} title={t('apps.empty')}>
          {t('apps.emptyBody')}
        </EmptyState>
      ) : (
        <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {list.data.map((a) => (
            <li key={a.id}>
              <Card className="transition-colors hover:bg-muted/40">
                <CardHeader>
                  <CardTitle>
                    <Link
                      to="/apps/$appId"
                      params={{ appId: a.id }}
                      className="after:absolute after:inset-0"
                    >
                      {a.name}
                    </Link>
                  </CardTitle>
                  <CardDescription>{a.description || t('apps.noDescription')}</CardDescription>
                </CardHeader>
              </Card>
            </li>
          ))}
        </ul>
      )}
      {creating && (
        <CreateAppDialog
          onClose={() => {
            setCreating(false)
          }}
        />
      )}
    </>
  )
}

function CreateAppDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const create = useMutation({
    mutationFn: async (name: string) =>
      unwrap(
        await api.POST('/api/v1/data-apps', {
          body: {
            name,
            definition: {
              schemaVersion: 1,
              pages: [{ id: 'main', name: t('apps.firstPage') }],
            },
          },
        }),
      ),
    onSuccess: async (a) => {
      toast.success(t('apps.saved'))
      onClose()
      await navigate({ to: '/apps/$appId', params: { appId: a.id } })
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
            create.mutate(name || t('apps.defaultName'))
          }}
        >
          <DialogHeader>
            <DialogTitle>{t('apps.createTitle')}</DialogTitle>
            <DialogDescription>{t('apps.description')}</DialogDescription>
          </DialogHeader>
          <Field
            label={t('apps.nameLabel')}
            name="name"
            maxLength={200}
            placeholder={t('apps.defaultName')}
          />
          <FormError error={create.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              {t('apps.cancel')}
            </Button>
            <Button type="submit" disabled={create.isPending}>
              {t('apps.create')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
