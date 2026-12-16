// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, redirect, useNavigate } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { setupStatusQueryOptions, signedIn } from '@/api/auth'
import { api, unwrap } from '@/api/client'
import { AuthLayout } from '@/components/auth/auth-layout'
import { Field, FormError, PasswordField } from '@/components/auth/fields'
import { usePasswordMinLength } from '@/components/auth/hooks'
import { Button } from '@/components/ui/button'
import { formText } from '@/lib/form'

export const Route = createFileRoute('/setup')({
  beforeLoad: async ({ context }) => {
    const setup = await context.queryClient.query(setupStatusQueryOptions)
    if (!setup.required) redirect({ to: '/login', throw: true })
  },
  component: SetupPage,
})

function SetupPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const minLength = usePasswordMinLength()

  const setup = useMutation({
    mutationFn: async (body: { email: string; displayName: string; password: string }) =>
      unwrap(await api.POST('/api/v1/auth/setup', { body })),
    onSuccess: async (session) => {
      signedIn(queryClient, session)
      queryClient.setQueryData(setupStatusQueryOptions.queryKey, (old) =>
        old ? { ...old, required: false } : old,
      )
      await navigate({ to: '/', replace: true })
    },
  })

  return (
    <AuthLayout title={t('auth.setup.title')} description={t('auth.setup.description')}>
      <form
        className="grid gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          const form = new FormData(e.currentTarget)
          setup.mutate({
            displayName: formText(form, 'displayName'),
            email: formText(form, 'email'),
            password: formText(form, 'password'),
          })
        }}
      >
        <FormError error={setup.error} />
        <Field
          label={t('auth.displayName')}
          name="displayName"
          autoComplete="name"
          maxLength={200}
          required
        />
        <Field label={t('auth.email')} name="email" type="email" autoComplete="username" required />
        <PasswordField
          label={t('auth.password')}
          name="password"
          autoComplete="new-password"
          maxLength={256}
          hint={t('auth.passwordHint', { min: minLength })}
          required
        />
        <Button type="submit" disabled={setup.isPending}>
          {setup.isPending ? t('auth.working') : t('auth.setup.submit')}
        </Button>
      </form>
    </AuthLayout>
  )
}
