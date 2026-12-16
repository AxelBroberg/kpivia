// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link, useNavigate } from '@tanstack/react-router'
import { LogOut, User } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { sessionQueryOptions, signedOut } from '@/api/auth'
import { api } from '@/api/client'
import { Avatar, AvatarFallback } from '@/components/ui/avatar'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'

/** Up to two initials of a display name, for the avatar. */
function initials(name: string): string {
  const parts = name.trim().split(/\s+/).filter(Boolean)
  const first = parts[0]?.[0] ?? ''
  const last = parts.length > 1 ? (parts[parts.length - 1]?.[0] ?? '') : ''
  return (first + last).toUpperCase()
}

/** Account menu: who is signed in, account settings and sign out. */
export function UserMenu() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const { data: session } = useQuery(sessionQueryOptions)
  const user = session?.user

  const logout = useMutation({
    mutationFn: async () => {
      const result = await api.POST('/api/v1/auth/logout')
      if (!result.response.ok) throw new Error(String(result.response.status))
    },
    onSuccess: async () => {
      signedOut(queryClient)
      await navigate({ to: '/login' })
    },
    onError: (error) => {
      toast.error(t('shell.signOutFailed', { message: error.message }))
    },
  })

  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={user ? `${t('shell.userMenu')}: ${user.displayName}` : t('shell.userMenu')}
          className="rounded-full"
        >
          <Avatar size="sm" className="size-7">
            <AvatarFallback className="bg-brand-subtle text-2xs font-semibold text-brand">
              {user ? initials(user.displayName) : <User aria-hidden="true" className="size-4" />}
            </AvatarFallback>
          </Avatar>
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-60">
        <DropdownMenuLabel className="flex flex-col gap-0.5">
          <span className="truncate">{user?.displayName ?? t('shell.signedOut')}</span>
          {user && (
            <span className="truncate text-xs font-normal text-muted-foreground">{user.email}</span>
          )}
        </DropdownMenuLabel>
        <DropdownMenuSeparator />
        <DropdownMenuItem asChild>
          <Link to="/account">
            <User aria-hidden="true" />
            {t('shell.account')}
          </Link>
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          disabled={!user || logout.isPending}
          onSelect={() => {
            logout.mutate()
          }}
        >
          <LogOut aria-hidden="true" />
          {t('shell.signOut')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
