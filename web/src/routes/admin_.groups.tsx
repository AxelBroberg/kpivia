// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { MoreHorizontal, Plus, UserCog, X } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { type Group, groupMembersQueryOptions, groupsQueryOptions } from '@/api/access'
import { api, unwrap } from '@/api/client'
import { QueryError } from '@/components/admin/common'
import { usePrincipalNames } from '@/components/admin/use-principal-names'
import { Field, FormError } from '@/components/auth/fields'
import { useErrorMessage } from '@/components/auth/hooks'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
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
import { formText } from '@/lib/form'

export const Route = createFileRoute('/admin_/groups')({
  component: GroupsPage,
})

function GroupsPage() {
  const { t } = useTranslation()
  const groups = useQuery(groupsQueryOptions)
  const [creating, setCreating] = useState(false)
  const [members, setMembers] = useState<Group>()

  return (
    <>
      <PageHeader
        title={t('groups.title')}
        description={t('groups.description')}
        actions={
          <Button
            onClick={() => {
              setCreating(true)
            }}
          >
            <Plus aria-hidden="true" />
            {t('groups.create')}
          </Button>
        }
      />
      {groups.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : groups.isError ? (
        <QueryError
          error={groups.error}
          icon={UserCog}
          title={t('groups.title')}
          permission="users.read"
        />
      ) : groups.data.length === 0 ? (
        <EmptyState icon={UserCog} title={t('groups.empty')}>
          {t('groups.description')}
        </EmptyState>
      ) : (
        <GroupsTable groups={groups.data} onMembers={setMembers} />
      )}
      {creating && (
        <CreateGroupDialog
          onClose={() => {
            setCreating(false)
          }}
        />
      )}
      {members && (
        <MembersDialog
          group={members}
          onClose={() => {
            setMembers(undefined)
          }}
        />
      )}
    </>
  )
}

function GroupsTable({ groups, onMembers }: { groups: Group[]; onMembers: (g: Group) => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const remove = useMutation({
    mutationFn: async (group: Group) => {
      const result = await api.DELETE('/api/v1/groups/{groupId}', {
        params: { path: { groupId: group.id } },
      })
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: async (_, group) => {
      toast.success(t('groups.deleted', { name: group.name }))
      await queryClient.invalidateQueries({ queryKey: groupsQueryOptions.queryKey })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  return (
    <div className="rounded-xl border bg-card">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('groups.name')}</TableHead>
            <TableHead>{t('groups.members')}</TableHead>
            <TableHead className="w-12">
              <span className="sr-only">{t('groups.actions', { name: '' })}</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {groups.map((group) => (
            <TableRow key={group.id}>
              <TableCell className="max-w-md whitespace-normal">
                <div className="font-medium">{group.name}</div>
                {group.description && (
                  <p className="mt-0.5 text-xs text-muted-foreground">{group.description}</p>
                )}
              </TableCell>
              <TableCell className="text-muted-foreground">
                {t('groups.memberCount', { count: group.memberCount })}
              </TableCell>
              <TableCell>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t('groups.actions', { name: group.name })}
                    >
                      <MoreHorizontal aria-hidden="true" />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem
                      onSelect={() => {
                        onMembers(group)
                      }}
                    >
                      {t('groups.members')}
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      variant="destructive"
                      onSelect={() => {
                        remove.mutate(group)
                      }}
                    >
                      {t('groups.delete')}
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

function CreateGroupDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const create = useMutation({
    mutationFn: async (body: { name: string; description: string }) =>
      unwrap(await api.POST('/api/v1/groups', { body })),
    onSuccess: async (group) => {
      toast.success(t('groups.created', { name: group.name }))
      onClose()
      await queryClient.invalidateQueries({ queryKey: groupsQueryOptions.queryKey })
    },
  })
  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('groups.createTitle')}</DialogTitle>
          <DialogDescription>{t('groups.description')}</DialogDescription>
        </DialogHeader>
        <form
          id="group-form"
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            const form = new FormData(e.currentTarget)
            create.mutate({
              name: formText(form, 'name'),
              description: formText(form, 'description'),
            })
          }}
        >
          <FormError error={create.error} />
          <Field label={t('groups.name')} name="name" required maxLength={200} />
          <Field label={t('groups.descriptionLabel')} name="description" maxLength={2000} />
        </form>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t('access.cancel')}
          </Button>
          <Button type="submit" form="group-form" disabled={create.isPending}>
            {create.isPending ? t('access.working') : t('groups.create')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function MembersDialog({ group, onClose }: { group: Group; onClose: () => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const members = useQuery(groupMembersQueryOptions(group.id))
  const names = usePrincipalNames()
  const selectId = useId()
  const [choice, setChoice] = useState('')
  const refresh = () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: groupMembersQueryOptions(group.id).queryKey }),
      queryClient.invalidateQueries({ queryKey: groupsQueryOptions.queryKey, exact: true }),
    ])

  const add = useMutation({
    mutationFn: async (userId: string) => {
      const result = await api.PUT('/api/v1/groups/{groupId}/members/{userId}', {
        params: { path: { groupId: group.id, userId } },
      })
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: async () => {
      setChoice('')
      await refresh()
    },
  })
  const remove = useMutation({
    mutationFn: async (userId: string) => {
      const result = await api.DELETE('/api/v1/groups/{groupId}/members/{userId}', {
        params: { path: { groupId: group.id, userId } },
      })
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: refresh,
    onError: (error) => toast.error(errorMessage(error)),
  })

  const current = new Set(members.data)
  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('groups.membersTitle', { name: group.name })}</DialogTitle>
          <DialogDescription>{group.description}</DialogDescription>
        </DialogHeader>
        {members.isError ? (
          <FormError error={members.error} />
        ) : members.data?.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('groups.membersEmpty')}</p>
        ) : (
          <ul className="grid gap-1.5">
            {members.data?.map((id) => (
              <li
                key={id}
                className="flex items-center justify-between gap-2 rounded-md border px-3 py-1.5 text-sm"
              >
                <span className="truncate">{names.userName(id)}</span>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`${t('access.remove')}: ${names.userName(id)}`}
                  onClick={() => {
                    remove.mutate(id)
                  }}
                >
                  <X aria-hidden="true" />
                </Button>
              </li>
            ))}
          </ul>
        )}
        <form
          className="grid gap-2"
          onSubmit={(e) => {
            e.preventDefault()
            if (choice) add.mutate(choice)
          }}
        >
          <FormError error={add.error} />
          <Label htmlFor={selectId}>{t('groups.addMember')}</Label>
          <div className="flex gap-2">
            <NativeSelect
              id={selectId}
              value={choice}
              required
              onChange={(e) => {
                setChoice(e.currentTarget.value)
              }}
            >
              <option value="">{t('groups.choose')}</option>
              {names.users
                .filter((u) => !current.has(u.id))
                .map((u) => (
                  <option key={u.id} value={u.id}>
                    {names.userName(u.id)}
                  </option>
                ))}
            </NativeSelect>
            <Button type="submit" disabled={add.isPending}>
              {t('groups.addMember')}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}
