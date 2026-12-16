// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { api, unwrap } from '@/api/client'
import { AuthLayout } from '@/components/auth/auth-layout'
import { Field, FormError, FormNotice } from '@/components/auth/fields'
import { Button } from '@/components/ui/button'
import { formText } from '@/lib/form'

export const Route = createFileRoute('/forgot-password')({
  component: ForgotPasswordPage,
})

function ForgotPasswordPage() {
  const { t } = useTranslation()
  const request = useMutation({
    mutationFn: async (email: string) => {
      const result = await api.POST('/api/v1/auth/password-reset', { body: { email } })
      if (result.response.status !== 202) unwrap(result)
      return email
    },
  })

  return (
    <AuthLayout
      title={t('auth.forgot.title')}
      description={t('auth.forgot.description')}
      footer={
        <Link
          to="/login"
          className="text-muted-foreground underline-offset-4 hover:underline pointer-coarse:inline-flex pointer-coarse:min-h-11 pointer-coarse:items-center"
        >
          {t('auth.backToLogin')}
        </Link>
      }
    >
      {request.isSuccess ? (
        <div className="grid gap-3">
          <FormNotice>{t('auth.forgot.sent', { email: request.data })}</FormNotice>
          <p className="text-xs text-muted-foreground">{t('auth.forgot.noEmail')}</p>
        </div>
      ) : (
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            request.mutate(formText(new FormData(e.currentTarget), 'email'))
          }}
        >
          <FormError error={request.error} />
          <Field
            label={t('auth.email')}
            name="email"
            type="email"
            autoComplete="username"
            required
          />
          <Button type="submit" disabled={request.isPending}>
            {request.isPending ? t('auth.working') : t('auth.forgot.submit')}
          </Button>
        </form>
      )}
    </AuthLayout>
  )
}
