// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { KeyRound, MoreHorizontal, Plus, X } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  permissionsQueryOptions,
  type Principal,
  type Role,
  roleAssignmentsQueryOptions,
  rolesQueryOptions,
} from '@/api/access'
import { api, ApiError, unwrap } from '@/api/client'
import { QueryError } from '@/components/admin/common'
import { usePrincipalNames } from '@/components/admin/use-principal-names'
import { Field, FormError } from '@/components/auth/fields'
import { useErrorMessage } from '@/components/auth/hooks'
import { PageHeader } from '@/components/shell/page'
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

export const Route = createFileRoute('/admin_/roles')({
  component: RolesPage,
})

/** Which dialog is open: a new role, editing one, or its holders. */
type Open = { kind: 'create' } | { kind: 'edit'; role: Role } | { kind: 'holders'; role: Role }

function RolesPage() {
  const { t } = useTranslation()
  const roles = useQuery(rolesQueryOptions)
  const [open, setOpen] = useState<Open>()
  const close = () => {
    setOpen(undefined)
  }

  return (
    <>
      <PageHeader
        title={t('roles.title')}
        description={t('roles.description')}
        actions={
          <Button
            onClick={() => {
              setOpen({ kind: 'create' })
            }}
          >
            <Plus aria-hidden="true" />
            {t('roles.create')}
          </Button>
        }
      />
      {roles.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : roles.isError ? (
        <QueryError
          error={roles.error}
          icon={KeyRound}
          title={t('roles.title')}
          permission="users.read"
        />
      ) : (
        <RolesTable roles={roles.data} onOpen={setOpen} />
      )}
      {(open?.kind === 'create' || open?.kind === 'edit') && (
        <RoleDialog role={open.kind === 'edit' ? open.role : undefined} onClose={close} />
      )}
      {open?.kind === 'holders' && <HoldersDialog role={open.role} onClose={close} />}
    </>
  )
}

function RolesTable({ roles, onOpen }: { roles: Role[]; onOpen: (o: Open) => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const remove = useMutation({
    mutationFn: async (role: Role) => {
      const result = await api.DELETE('/api/v1/roles/{roleKey}', {
        params: { path: { roleKey: role.key } },
      })
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: async (_, role) => {
      toast.success(t('roles.deleted', { name: role.name }))
      await queryClient.invalidateQueries({ queryKey: rolesQueryOptions.queryKey })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  return (
    <div className="rounded-xl border bg-card">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('roles.name')}</TableHead>
            <TableHead className="hidden sm:table-cell">{t('roles.key')}</TableHead>
            <TableHead>{t('roles.permissions')}</TableHead>
            <TableHead className="w-12">
              <span className="sr-only">{t('roles.actions', { name: '' })}</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {roles.map((role) => (
            <TableRow key={role.id}>
              <TableCell className="max-w-md whitespace-normal">
                <div className="flex items-center gap-2 font-medium">
                  {role.name}
                  <Badge variant={role.builtIn ? 'secondary' : 'info'}>
                    {role.builtIn ? t('roles.builtIn') : t('roles.custom')}
                  </Badge>
                </div>
                {role.description && (
                  <p className="mt-0.5 text-xs text-muted-foreground">{role.description}</p>
                )}
              </TableCell>
              <TableCell className="hidden font-mono text-xs text-muted-foreground sm:table-cell">
                {role.key}
              </TableCell>
              <TableCell className="text-muted-foreground">
                {t('roles.permissionCount', { count: role.permissions.length })}
              </TableCell>
              <TableCell>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t('roles.actions', { name: role.name })}
                    >
                      <MoreHorizontal aria-hidden="true" />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem
                      onSelect={() => {
                        onOpen({ kind: 'holders', role })
                      }}
                    >
                      {t('roles.holders')}
                    </DropdownMenuItem>
                    {!role.builtIn && (
                      <>
                        <DropdownMenuItem
                          onSelect={() => {
                            onOpen({ kind: 'edit', role })
                          }}
                        >
                          {t('roles.edit')}
                        </DropdownMenuItem>
                        <DropdownMenuSeparator />
                        <DropdownMenuItem
                          variant="destructive"
                          onSelect={() => {
                            remove.mutate(role)
                          }}
                        >
                          {t('roles.delete')}
                        </DropdownMenuItem>
                      </>
                    )}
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

function RoleDialog({ role, onClose }: { role?: Role; onClose: () => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const permissions = useQuery(permissionsQueryOptions)
  const [selected, setSelected] = useState<Set<string>>(new Set(role?.permissions ?? []))
  const legendId = useId()
  const save = useMutation({
    mutationFn: async (body: { key: string; name: string; description: string }) => {
      const update = {
        name: body.name,
        description: body.description,
        permissions: [...selected].sort(),
      }
      if (!role) {
        unwrap(await api.POST('/api/v1/roles', { body: { ...update, key: body.key } }))
        return
      }
      const result = await api.PUT('/api/v1/roles/{roleKey}', {
        params: { path: { roleKey: role.key } },
        body: update,
      })
      if (!result.response.ok) unwrap(result)
    },
    onSuccess: async (_, body) => {
      toast.success(t('roles.saved', { name: body.name }))
      onClose()
      await queryClient.invalidateQueries({ queryKey: rolesQueryOptions.queryKey })
    },
  })

  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent className="max-h-[90dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>
            {role ? t('roles.editTitle', { name: role.name }) : t('roles.createTitle')}
          </DialogTitle>
          <DialogDescription>{t('roles.description')}</DialogDescription>
        </DialogHeader>
        <form
          id="role-form"
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            const form = new FormData(e.currentTarget)
            save.mutate({
              key: formText(form, 'key'),
              name: formText(form, 'name'),
              description: formText(form, 'description'),
            })
          }}
        >
          <FormError error={save.error} />
          {!role && (
            <Field
              label={t('roles.key')}
              name="key"
              required
              pattern="[a-z][a-z0-9_]{1,62}"
              hint={t('roles.keyHint')}
            />
          )}
          <Field
            label={t('roles.name')}
            name="name"
            required
            maxLength={200}
            defaultValue={role?.name}
          />
          <Field
            label={t('roles.descriptionLabel')}
            name="description"
            maxLength={2000}
            defaultValue={role?.description}
          />
          <fieldset className="grid gap-2" aria-labelledby={legendId}>
            <legend id={legendId} className="mb-1 text-sm font-medium">
              {t('roles.permissions')}
            </legend>
            {permissions.data?.map((p) => (
              <div key={p.key} className="flex items-start gap-2.5 text-sm">
                <input
                  id={`${legendId}-${p.key}`}
                  type="checkbox"
                  className="mt-0.5 size-4 accent-primary"
                  checked={selected.has(p.key)}
                  aria-describedby={`${legendId}-${p.key}-desc`}
                  onChange={(e) => {
                    const next = new Set(selected)
                    if (e.currentTarget.checked) next.add(p.key)
                    else next.delete(p.key)
                    setSelected(next)
                  }}
                />
                <span>
                  <label htmlFor={`${legendId}-${p.key}`} className="font-mono text-xs">
                    {p.key}
                  </label>
                  <span
                    id={`${legendId}-${p.key}-desc`}
                    className="block text-xs text-muted-foreground"
                  >
                    {p.description}
                  </span>
                </span>
              </div>
            ))}
          </fieldset>
        </form>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t('access.cancel')}
          </Button>
          <Button type="submit" form="role-form" disabled={save.isPending}>
            {save.isPending ? t('access.working') : t('access.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function HoldersDialog({ role, onClose }: { role: Role; onClose: () => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const holders = useQuery(roleAssignmentsQueryOptions(role.key))
  const names = usePrincipalNames()
  const selectId = useId()
  const [choice, setChoice] = useState('')
  const refresh = () =>
    queryClient.invalidateQueries({ queryKey: roleAssignmentsQueryOptions(role.key).queryKey })

  const assign = useMutation({
    mutationFn: async (p: Principal) => {
      const result = await api.POST('/api/v1/roles/{roleKey}/assignments', {
        params: { path: { roleKey: role.key } },
        body: p,
      })
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: async () => {
      setChoice('')
      await refresh()
    },
  })
  const unassign = useMutation({
    mutationFn: async (p: Principal) => {
      const result = await api.DELETE(
        '/api/v1/roles/{roleKey}/assignments/{principalType}/{principalId}',
        { params: { path: { roleKey: role.key, principalType: p.type, principalId: p.id } } },
      )
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: refresh,
    onError: (error) =>
      toast.error(
        error instanceof ApiError && error.status === 409
          ? t('roles.lastAdmin')
          : errorMessage(error),
      ),
  })

  const held = new Set(holders.data?.map((p) => `${p.type}:${p.id}`))
  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('roles.holdersTitle', { name: role.name })}</DialogTitle>
          <DialogDescription>{role.description}</DialogDescription>
        </DialogHeader>
        {holders.isError ? (
          <FormError error={holders.error} />
        ) : holders.data?.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('roles.holdersEmpty')}</p>
        ) : (
          <ul className="grid gap-1.5">
            {holders.data?.map((p) => (
              <li
                key={`${p.type}:${p.id}`}
                className="flex items-center justify-between gap-2 rounded-md border px-3 py-1.5 text-sm"
              >
                <span className="flex min-w-0 items-center gap-2">
                  <Badge variant="outline">
                    {p.type === 'user' ? t('access.user') : t('access.group')}
                  </Badge>
                  <span className="truncate">{names.name(p)}</span>
                </span>
                <Button
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`${t('access.remove')}: ${names.name(p)}`}
                  onClick={() => {
                    unassign.mutate(p)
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
            const [type, id] = choice.split(':')
            if ((type === 'user' || type === 'group') && id) assign.mutate({ type, id })
          }}
        >
          <FormError error={assign.error} />
          <Label htmlFor={selectId}>{t('roles.assignTo')}</Label>
          <div className="flex gap-2">
            <NativeSelect
              id={selectId}
              value={choice}
              required
              onChange={(e) => {
                setChoice(e.currentTarget.value)
              }}
            >
              <option value="">{t('roles.choose')}</option>
              <optgroup label={t('groups.title')}>
                {names.groups
                  .filter((g) => !held.has(`group:${g.id}`))
                  .map((g) => (
                    <option key={g.id} value={`group:${g.id}`}>
                      {g.name}
                    </option>
                  ))}
              </optgroup>
              <optgroup label={t('users.title')}>
                {names.users
                  .filter((u) => !held.has(`user:${u.id}`))
                  .map((u) => (
                    <option key={u.id} value={`user:${u.id}`}>
                      {names.userName(u.id)}
                    </option>
                  ))}
              </optgroup>
            </NativeSelect>
            <Button type="submit" disabled={assign.isPending}>
              {t('roles.assign')}
            </Button>
          </div>
        </form>
      </DialogContent>
    </Dialog>
  )
}
