// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { Bot, MoreHorizontal, UserPlus, Users } from 'lucide-react'
import type { TFunction } from 'i18next'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { type Invitation, sessionQueryOptions, type User, usersQueryOptions } from '@/api/auth'
import { api, ApiError, unwrap } from '@/api/client'
import { Field, FormError } from '@/components/auth/fields'
import { useErrorMessage } from '@/components/auth/hooks'
import { SecretDialog, type ShownSecret } from '@/components/auth/secret-dialog'
import { EmptyState, PageHeader } from '@/components/shell/page'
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
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { formatRelative } from '@/lib/format-time'
import { formText } from '@/lib/form'

export const Route = createFileRoute('/admin_/users')({
  component: UsersPage,
})

function UsersPage() {
  const { t } = useTranslation()
  const users = useQuery(usersQueryOptions)
  const [inviteOpen, setInviteOpen] = useState(false)
  const [link, setLink] = useState<ShownSecret>()

  return (
    <>
      <PageHeader
        title={t('users.title')}
        description={t('users.description')}
        actions={
          <div className="flex gap-2">
            <Button variant="outline" asChild>
              <Link to="/admin/service-accounts">
                <Bot aria-hidden="true" />
                {t('serviceAccounts.title')}
              </Link>
            </Button>
            <Button
              onClick={() => {
                setInviteOpen(true)
              }}
            >
              <UserPlus aria-hidden="true" />
              {t('users.invite')}
            </Button>
          </div>
        }
      />
      {users.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : users.isError ? (
        users.error instanceof ApiError && users.error.status === 403 ? (
          <EmptyState icon={Users} title={t('users.title')}>
            {t('users.forbidden')}
          </EmptyState>
        ) : (
          <FormError error={users.error} />
        )
      ) : users.data.length === 0 ? (
        <EmptyState icon={Users} title={t('users.empty')} />
      ) : (
        <UsersTable users={users.data} onLink={setLink} />
      )}
      <InviteDialog open={inviteOpen} onOpenChange={setInviteOpen} onInvited={setLink} />
      <SecretDialog
        link={link}
        onClose={() => {
          setLink(undefined)
        }}
      />
    </>
  )
}

function StatusBadge({ status }: { status: User['status'] }) {
  const { t } = useTranslation()
  switch (status) {
    case 'active':
      return <Badge variant="success">{t('users.statusActive')}</Badge>
    case 'invited':
      return <Badge variant="info">{t('users.statusInvited')}</Badge>
    default:
      return <Badge variant="outline">{t('users.statusDisabled')}</Badge>
  }
}

function invitationLink(t: TFunction, inv: Invitation): ShownSecret {
  return {
    title: t('users.inviteLink'),
    description: !inv.url
      ? t('users.inviteNoLink')
      : inv.emailed
        ? t('users.inviteEmailed', { email: inv.user.email })
        : t('users.inviteNotEmailed', { email: inv.user.email }),
    url: inv.url,
  }
}

function UsersTable({ users, onLink }: { users: User[]; onLink: (l: ShownSecret) => void }) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const { data: session } = useQuery(sessionQueryOptions)
  const me = session?.user.id

  const refresh = () => queryClient.invalidateQueries({ queryKey: usersQueryOptions.queryKey })
  const onError = (error: unknown) => toast.error(errorMessage(error))

  const setDisabled = useMutation({
    mutationFn: async ({ user, disabled }: { user: User; disabled: boolean }) =>
      unwrap(
        await api.PATCH('/api/v1/users/{userId}', {
          params: { path: { userId: user.id } },
          body: { disabled },
        }),
      ),
    onSuccess: async (user, { disabled }) => {
      toast.success(t(disabled ? 'users.disabled' : 'users.enabled', { name: user.displayName }))
      await refresh()
    },
    onError,
  })

  const resend = useMutation({
    mutationFn: async (user: User) =>
      unwrap(
        await api.POST('/api/v1/users/{userId}/invite', { params: { path: { userId: user.id } } }),
      ),
    onSuccess: (inv) => {
      onLink(invitationLink(t, inv))
    },
    onError,
  })

  const resetLink = useMutation({
    mutationFn: async (user: User) =>
      unwrap(
        await api.POST('/api/v1/users/{userId}/password-reset-link', {
          params: { path: { userId: user.id } },
        }),
      ),
    onSuccess: (link, user) => {
      onLink({
        title: t('users.resetLinkTitle', { name: user.displayName }),
        description: t('users.resetLinkDescription'),
        url: link.url,
      })
    },
    onError,
  })

  const [resetting, setResetting] = useState<User>()
  const resetMfa = useMutation({
    mutationFn: async (user: User) => {
      const result = await api.DELETE('/api/v1/users/{userId}/mfa', {
        params: { path: { userId: user.id } },
      })
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: async (_, user) => {
      setResetting(undefined)
      toast.success(t('mfa.users.resetDone', { name: user.displayName }))
      await refresh()
    },
    onError,
  })

  const signOut = useMutation({
    mutationFn: async (user: User) => {
      const result = await api.DELETE('/api/v1/users/{userId}/sessions', {
        params: { path: { userId: user.id } },
      })
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: (_, user) => toast.success(t('users.signedOut', { name: user.displayName })),
    onError,
  })

  return (
    <div className="rounded-xl border bg-card">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('users.name')}</TableHead>
            <TableHead>{t('users.email')}</TableHead>
            <TableHead>{t('users.status')}</TableHead>
            <TableHead className="hidden md:table-cell">{t('users.lastLogin')}</TableHead>
            <TableHead className="w-12">
              <span className="sr-only">{t('users.actions', { name: '' })}</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {users.map((user) => (
            <TableRow key={user.id}>
              <TableCell className="font-medium">
                {user.displayName}
                {user.id === me && (
                  <span className="ml-1.5 text-xs font-normal text-muted-foreground">
                    ({t('users.you')})
                  </span>
                )}
              </TableCell>
              <TableCell className="text-muted-foreground">{user.email}</TableCell>
              <TableCell>
                <span className="inline-flex items-center gap-1.5">
                  <StatusBadge status={user.status} />
                  {user.mfaEnabled && <Badge variant="outline">{t('mfa.users.badge')}</Badge>}
                </span>
              </TableCell>
              <TableCell className="hidden text-muted-foreground md:table-cell">
                {user.lastLoginAt
                  ? formatRelative(user.lastLoginAt, i18n.language)
                  : t('users.never')}
              </TableCell>
              <TableCell>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t('users.actions', { name: user.displayName })}
                    >
                      <MoreHorizontal aria-hidden="true" />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    {user.status === 'invited' && (
                      <DropdownMenuItem
                        onSelect={() => {
                          resend.mutate(user)
                        }}
                      >
                        {t('users.resendInvite')}
                      </DropdownMenuItem>
                    )}
                    {user.status === 'active' && (
                      <DropdownMenuItem
                        onSelect={() => {
                          resetLink.mutate(user)
                        }}
                      >
                        {t('users.resetPassword')}
                      </DropdownMenuItem>
                    )}
                    {user.status === 'active' && (
                      <DropdownMenuItem
                        onSelect={() => {
                          signOut.mutate(user)
                        }}
                      >
                        {t('users.signOut')}
                      </DropdownMenuItem>
                    )}
                    {user.id !== me && user.mfaEnabled && (
                      <DropdownMenuItem
                        onSelect={() => {
                          setResetting(user)
                        }}
                      >
                        {t('mfa.users.reset')}
                      </DropdownMenuItem>
                    )}
                    {user.id !== me && (
                      <>
                        <DropdownMenuSeparator />
                        <DropdownMenuItem
                          variant={user.status === 'disabled' ? 'default' : 'destructive'}
                          onSelect={() => {
                            setDisabled.mutate({ user, disabled: user.status !== 'disabled' })
                          }}
                        >
                          {user.status === 'disabled' ? t('users.enable') : t('users.disable')}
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
      <Dialog
        open={resetting !== undefined}
        onOpenChange={(o) => {
          if (!o) setResetting(undefined)
        }}
      >
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('mfa.users.resetTitle', { name: resetting?.displayName })}</DialogTitle>
            <DialogDescription>{t('mfa.users.resetBody')}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              variant="destructive"
              disabled={resetMfa.isPending}
              onClick={() => {
                if (resetting) resetMfa.mutate(resetting)
              }}
            >
              {resetMfa.isPending ? t('auth.working') : t('mfa.users.resetConfirm')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}

function InviteDialog({
  open,
  onOpenChange,
  onInvited,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  onInvited: (link: ShownSecret) => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const invite = useMutation({
    mutationFn: async (body: { email: string; displayName: string }) =>
      unwrap(await api.POST('/api/v1/users', { body })),
    onSuccess: async (inv) => {
      onOpenChange(false)
      onInvited(invitationLink(t, inv))
      await queryClient.invalidateQueries({ queryKey: usersQueryOptions.queryKey })
    },
  })

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) invite.reset()
        onOpenChange(o)
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('users.inviteTitle')}</DialogTitle>
          <DialogDescription>{t('users.inviteDescription')}</DialogDescription>
        </DialogHeader>
        <form
          id="invite-form"
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            const form = new FormData(e.currentTarget)
            invite.mutate({
              email: formText(form, 'email'),
              displayName: formText(form, 'displayName'),
            })
          }}
        >
          <FormError error={invite.error} />
          <Field label={t('users.name')} name="displayName" maxLength={200} required />
          <Field label={t('users.email')} name="email" type="email" required />
        </form>
        <DialogFooter>
          <Button type="submit" form="invite-form" disabled={invite.isPending}>
            {invite.isPending ? t('auth.working') : t('users.inviteSubmit')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
