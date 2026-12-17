// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Building2, Trash2 } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, expectOk, unwrap } from '@/api/client'
import {
  type Workspace,
  workspacesQueryOptions,
  workspaceUsersQueryOptions,
} from '@/api/workspaces'
import { QueryError } from '@/components/admin/common'
import { Field, FormError } from '@/components/auth/fields'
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

export const Route = createFileRoute('/admin_/workspaces')({
  loader: () => ensureSections('workspaces'),
  component: WorkspacesPage,
})

const DEFAULT_ID = '00000000-0000-7000-8000-000000000001'

function WorkspacesPage() {
  const { t } = useTranslation()
  const list = useQuery(workspacesQueryOptions)
  return (
    <>
      <PageHeader title={t('workspaces.title')} description={t('workspaces.description')} />
      {list.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : list.isError ? (
        <QueryError
          error={list.error}
          icon={Building2}
          title={t('workspaces.title')}
          permission="workspaces.manage"
        />
      ) : (
        <div className="grid gap-6">
          <p className="max-w-prose text-sm text-muted-foreground">
            {list.data.enabled ? t('workspaces.enabledNote') : t('workspaces.disabledBody')}
          </p>
          <WorkspaceTable workspaces={list.data.workspaces} />
          {list.data.enabled ? (
            <>
              <CreateCard />
              <MoveCard workspaces={list.data.workspaces} />
            </>
          ) : null}
        </div>
      )}
    </>
  )
}

function WorkspaceTable({ workspaces }: { workspaces: Workspace[] }) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const remove = useMutation({
    mutationFn: async (id: string) => {
      expectOk(
        await api.DELETE('/api/v1/workspaces/{workspaceId}', {
          params: { path: { workspaceId: id } },
        }),
      )
    },
    onSuccess: async () => {
      toast.success(t('workspaces.deleted'))
      await queryClient.invalidateQueries({ queryKey: workspacesQueryOptions.queryKey })
    },
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('workspaces.listTitle')}</CardTitle>
        <CardDescription>{t('workspaces.deleteHint')}</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3">
        <FormError error={remove.error} />
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('workspaces.name')}</TableHead>
              <TableHead>{t('workspaces.slug')}</TableHead>
              <TableHead>{t('workspaces.users')}</TableHead>
              <TableHead>{t('workspaces.created')}</TableHead>
              <TableHead>
                <span className="sr-only">{t('workspaces.actions')}</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {workspaces.map((w) => (
              <TableRow key={w.id}>
                <TableCell className="font-medium">
                  {w.name}{' '}
                  {w.id === DEFAULT_ID ? (
                    <Badge variant="outline">{t('workspaces.defaultBadge')}</Badge>
                  ) : null}
                </TableCell>
                <TableCell>
                  <code>{w.slug}</code>
                </TableCell>
                <TableCell>{w.users}</TableCell>
                <TableCell>{formatDateTime(w.createdAt, i18n.language)}</TableCell>
                <TableCell className="text-right">
                  {w.id === DEFAULT_ID ? null : (
                    <Button
                      variant="ghost"
                      size="sm"
                      disabled={remove.isPending}
                      aria-label={t('workspaces.deleteLabel', { name: w.name })}
                      onClick={() => {
                        remove.mutate(w.id)
                      }}
                    >
                      <Trash2 aria-hidden="true" />
                      {t('workspaces.delete')}
                    </Button>
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  )
}

function CreateCard() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [name, setName] = useState('')
  const [slug, setSlug] = useState('')
  const create = useMutation({
    mutationFn: async () => unwrap(await api.POST('/api/v1/workspaces', { body: { name, slug } })),
    onSuccess: async () => {
      toast.success(t('workspaces.created_toast'))
      setName('')
      setSlug('')
      await queryClient.invalidateQueries({ queryKey: workspacesQueryOptions.queryKey })
    },
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('workspaces.create')}</CardTitle>
      </CardHeader>
      <CardContent>
        <form
          className="grid gap-4 sm:grid-cols-2"
          onSubmit={(e) => {
            e.preventDefault()
            create.mutate()
          }}
        >
          <Field
            label={t('workspaces.name')}
            value={name}
            maxLength={100}
            required
            onChange={(e) => {
              setName(e.target.value)
            }}
          />
          <Field
            label={t('workspaces.slug')}
            hint={t('workspaces.slugHint')}
            value={slug}
            maxLength={63}
            required
            pattern="[a-z0-9][a-z0-9\-]*"
            onChange={(e) => {
              setSlug(e.target.value.trim())
            }}
          />
          <div className="sm:col-span-2">
            <FormError error={create.error} />
            <Button type="submit" disabled={create.isPending}>
              {create.isPending ? t('workspaces.creating') : t('workspaces.create')}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  )
}

function MoveCard({ workspaces }: { workspaces: Workspace[] }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const userId = useId()
  const targetId = useId()
  const users = useQuery(workspaceUsersQueryOptions)
  const [user, setUser] = useState('')
  const [target, setTarget] = useState('')
  const move = useMutation({
    mutationFn: async () => {
      expectOk(
        await api.PUT('/api/v1/users/{userId}/workspace', {
          params: { path: { userId: user } },
          body: { workspaceId: target },
        }),
      )
    },
    onSuccess: async () => {
      toast.success(t('workspaces.moved'))
      await queryClient.invalidateQueries({ queryKey: workspacesQueryOptions.queryKey })
    },
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('workspaces.moveTitle')}</CardTitle>
        <CardDescription>{t('workspaces.moveHint')}</CardDescription>
      </CardHeader>
      <CardContent>
        <form
          className="grid gap-4 sm:grid-cols-2"
          onSubmit={(e) => {
            e.preventDefault()
            move.mutate()
          }}
        >
          <div className="grid gap-2">
            <Label htmlFor={userId}>{t('workspaces.user')}</Label>
            <NativeSelect
              id={userId}
              required
              value={user}
              onChange={(e) => {
                setUser(e.target.value)
              }}
            >
              <option value="">{t('workspaces.choose')}</option>
              {(users.data ?? []).map((u) => (
                <option key={u.id} value={u.id}>
                  {u.displayName} ({u.email})
                </option>
              ))}
            </NativeSelect>
          </div>
          <div className="grid gap-2">
            <Label htmlFor={targetId}>{t('workspaces.target')}</Label>
            <NativeSelect
              id={targetId}
              required
              value={target}
              onChange={(e) => {
                setTarget(e.target.value)
              }}
            >
              <option value="">{t('workspaces.choose')}</option>
              {workspaces.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.name}
                </option>
              ))}
            </NativeSelect>
          </div>
          <div className="sm:col-span-2">
            <FormError error={move.error} />
            <Button type="submit" disabled={move.isPending}>
              {move.isPending ? t('workspaces.moving') : t('workspaces.move')}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  )
}
