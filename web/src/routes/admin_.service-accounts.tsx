// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Bot, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, ApiError, unwrap } from '@/api/client'
import { type ServiceAccount, serviceAccountsQueryOptions } from '@/api/tokens'
import { Field, FormError } from '@/components/auth/fields'
import { useErrorMessage } from '@/components/auth/hooks'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { TokensCard } from '@/components/tokens/tokens-card'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { formatRelative } from '@/lib/format-time'
import { formText } from '@/lib/form'

export const Route = createFileRoute('/admin_/service-accounts')({
  component: ServiceAccountsPage,
})

function ServiceAccountsPage() {
  const { t } = useTranslation()
  const accounts = useQuery(serviceAccountsQueryOptions)
  const [createOpen, setCreateOpen] = useState(false)

  return (
    <>
      <PageHeader
        title={t('serviceAccounts.title')}
        description={t('serviceAccounts.description')}
        actions={
          <Button
            onClick={() => {
              setCreateOpen(true)
            }}
          >
            <Plus aria-hidden="true" />
            {t('serviceAccounts.create')}
          </Button>
        }
      />
      {accounts.isPending ? (
        <Skeleton className="h-40 w-full" />
      ) : accounts.isError ? (
        accounts.error instanceof ApiError && accounts.error.status === 403 ? (
          <EmptyState icon={Bot} title={t('serviceAccounts.title')}>
            {t('serviceAccounts.forbidden')}
          </EmptyState>
        ) : (
          <FormError error={accounts.error} />
        )
      ) : accounts.data.length === 0 ? (
        <EmptyState icon={Bot} title={t('serviceAccounts.empty')}>
          {t('serviceAccounts.emptyBody')}
        </EmptyState>
      ) : (
        <div className="grid gap-6">
          {accounts.data.map((sa) => (
            <ServiceAccountSection key={sa.id} account={sa} />
          ))}
        </div>
      )}
      <CreateDialog open={createOpen} onOpenChange={setCreateOpen} />
    </>
  )
}

function ServiceAccountSection({ account }: { account: ServiceAccount }) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: serviceAccountsQueryOptions.queryKey })

  const toggle = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.PATCH('/api/v1/service-accounts/{serviceAccountId}', {
          params: { path: { serviceAccountId: account.id } },
          body: { disabled: !account.disabled },
        }),
      ),
    onSuccess: async (sa) => {
      toast.success(
        t(sa.disabled ? 'serviceAccounts.disabled' : 'serviceAccounts.enabled', { name: sa.name }),
      )
      await refresh()
    },
    onError: (err) => {
      toast.error(errorMessage(err))
    },
  })
  const remove = useMutation({
    mutationFn: async () => {
      const result = await api.DELETE('/api/v1/service-accounts/{serviceAccountId}', {
        params: { path: { serviceAccountId: account.id } },
      })
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: async () => {
      toast.success(t('serviceAccounts.deleted', { name: account.name }))
      await refresh()
    },
    onError: (err) => {
      toast.error(errorMessage(err))
    },
  })
  const [confirmDelete, setConfirmDelete] = useState(false)

  return (
    <section aria-labelledby={`sa-${account.id}`} className="grid gap-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <Bot aria-hidden="true" className="size-5 text-muted-foreground" />
          <h2 id={`sa-${account.id}`} className="text-lg font-semibold">
            {account.name}
          </h2>
          {account.disabled ? (
            <Badge variant="outline">{t('users.statusDisabled')}</Badge>
          ) : (
            <Badge variant="success">{t('users.statusActive')}</Badge>
          )}
          <span className="text-xs text-muted-foreground">
            {t('serviceAccounts.created', {
              time: formatRelative(account.createdAt, i18n.language),
            })}
          </span>
        </div>
        <div className="flex gap-2">
          <Button
            variant="outline"
            size="sm"
            disabled={toggle.isPending}
            onClick={() => {
              toggle.mutate()
            }}
          >
            {account.disabled ? t('users.enable') : t('users.disable')}
          </Button>
          <Button
            variant="outline"
            size="sm"
            onClick={() => {
              setConfirmDelete(true)
            }}
          >
            {t('serviceAccounts.delete')}
          </Button>
        </div>
      </div>
      <TokensCard
        owner={{ kind: 'serviceAccount', id: account.id }}
        description={t('tokens.serviceAccountDescription')}
      />
      <Dialog open={confirmDelete} onOpenChange={setConfirmDelete}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('serviceAccounts.deleteTitle', { name: account.name })}</DialogTitle>
            <DialogDescription>{t('serviceAccounts.deleteDescription')}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => {
                setConfirmDelete(false)
              }}
            >
              {t('serviceAccounts.cancel')}
            </Button>
            <Button
              variant="destructive"
              disabled={remove.isPending}
              onClick={() => {
                remove.mutate(undefined, {
                  onSettled: () => {
                    setConfirmDelete(false)
                  },
                })
              }}
            >
              {t('serviceAccounts.delete')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </section>
  )
}

function CreateDialog({
  open,
  onOpenChange,
}: {
  open: boolean
  onOpenChange: (o: boolean) => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const create = useMutation({
    mutationFn: async (name: string) =>
      unwrap(await api.POST('/api/v1/service-accounts', { body: { name } })),
    onSuccess: async () => {
      onOpenChange(false)
      await queryClient.invalidateQueries({ queryKey: serviceAccountsQueryOptions.queryKey })
    },
  })
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) create.reset()
        onOpenChange(o)
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('serviceAccounts.createTitle')}</DialogTitle>
          <DialogDescription>{t('serviceAccounts.createDescription')}</DialogDescription>
        </DialogHeader>
        <form
          id="sa-form"
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            create.mutate(formText(new FormData(e.currentTarget), 'name'))
          }}
        >
          <FormError error={create.error} />
          <Field label={t('serviceAccounts.name')} name="name" maxLength={200} required />
        </form>
        <DialogFooter>
          <Button type="submit" form="sa-form" disabled={create.isPending}>
            {create.isPending ? t('auth.working') : t('serviceAccounts.createSubmit')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
