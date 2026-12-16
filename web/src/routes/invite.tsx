// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate, useRouterState } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { signedIn, tokenFromHash } from '@/api/auth'
import { api, unwrap } from '@/api/client'
import { AuthLayout } from '@/components/auth/auth-layout'
import { Field, FormError, PasswordField } from '@/components/auth/fields'
import { usePasswordMinLength } from '@/components/auth/hooks'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { formText } from '@/lib/form'

export const Route = createFileRoute('/invite')({
  component: InvitePage,
})

function InvitePage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const minLength = usePasswordMinLength()
  const hash = useRouterState({ select: (s) => s.location.hash })
  const token = tokenFromHash(hash)

  const invite = useQuery({
    queryKey: ['auth', 'invite', token],
    enabled: token !== '',
    // POST keeps the token out of URLs and server logs; it does not use it up.
    queryFn: async () => unwrap(await api.POST('/api/v1/auth/invite/lookup', { body: { token } })),
    retry: false,
    staleTime: Infinity,
  })

  const accept = useMutation({
    mutationFn: async (body: { displayName: string; password: string }) =>
      unwrap(await api.POST('/api/v1/auth/invite/accept', { body: { ...body, token } })),
    onSuccess: async (session) => {
      signedIn(queryClient, session)
      await navigate({ to: '/', replace: true })
    },
  })

  const back = (
    <Link
      to="/login"
      className="text-muted-foreground underline-offset-4 hover:underline pointer-coarse:inline-flex pointer-coarse:min-h-11 pointer-coarse:items-center"
    >
      {t('auth.backToLogin')}
    </Link>
  )

  if (!token) {
    return (
      <AuthLayout title={t('auth.invite.title')} footer={back}>
        <p role="alert" className="text-sm">
          {t('auth.missingToken')}
        </p>
      </AuthLayout>
    )
  }
  if (invite.isPending) {
    return (
      <AuthLayout title={t('auth.invite.title')} description={t('auth.invite.checking')}>
        <Skeleton className="h-40 w-full" />
      </AuthLayout>
    )
  }
  if (invite.isError) {
    return (
      <AuthLayout title={t('auth.invite.title')} footer={back}>
        <FormError error={invite.error} />
      </AuthLayout>
    )
  }

  return (
    <AuthLayout
      title={t('auth.invite.title')}
      description={t('auth.invite.description', { email: invite.data.email })}
    >
      <form
        className="grid gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          const form = new FormData(e.currentTarget)
          accept.mutate({
            displayName: formText(form, 'displayName'),
            password: formText(form, 'password'),
          })
        }}
      >
        <FormError error={accept.error} />
        {/* Lets password managers save the right account name. */}
        <input type="hidden" name="username" autoComplete="username" value={invite.data.email} />
        <Field
          label={t('auth.displayName')}
          name="displayName"
          autoComplete="name"
          defaultValue={invite.data.displayName}
          maxLength={200}
          required
        />
        <PasswordField
          label={t('auth.password')}
          name="password"
          autoComplete="new-password"
          maxLength={256}
          hint={t('auth.passwordHint', { min: minLength })}
          required
        />
        <Button type="submit" disabled={accept.isPending}>
          {accept.isPending ? t('auth.working') : t('auth.invite.submit')}
        </Button>
      </form>
    </AuthLayout>
  )
}
