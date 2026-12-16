// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, useRouterState } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { signedOut, tokenFromHash } from '@/api/auth'
import { api, unwrap } from '@/api/client'
import { AuthLayout } from '@/components/auth/auth-layout'
import { FormError, FormNotice, PasswordField } from '@/components/auth/fields'
import { usePasswordMinLength } from '@/components/auth/hooks'
import { Button } from '@/components/ui/button'
import { formText } from '@/lib/form'

export const Route = createFileRoute('/reset-password')({
  component: ResetPasswordPage,
})

function ResetPasswordPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const minLength = usePasswordMinLength()
  const hash = useRouterState({ select: (s) => s.location.hash })
  const token = tokenFromHash(hash)

  const reset = useMutation({
    mutationFn: async (password: string) => {
      const result = await api.POST('/api/v1/auth/password-reset/confirm', {
        body: { token, password },
      })
      if (result.response.status !== 204) unwrap(result)
    },
    // Every session of the user ended, including any in this browser.
    onSuccess: () => {
      signedOut(queryClient)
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

  return (
    <AuthLayout
      title={t('auth.reset.title')}
      description={t('auth.reset.description')}
      footer={back}
    >
      {!token ? (
        <p role="alert" className="text-sm">
          {t('auth.missingToken')}
        </p>
      ) : reset.isSuccess ? (
        <FormNotice>{t('auth.reset.done')}</FormNotice>
      ) : (
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            reset.mutate(formText(new FormData(e.currentTarget), 'password'))
          }}
        >
          <FormError error={reset.error} />
          <PasswordField
            label={t('auth.newPassword')}
            name="password"
            autoComplete="new-password"
            maxLength={256}
            hint={t('auth.passwordHint', { min: minLength })}
            required
          />
          <Button type="submit" disabled={reset.isPending}>
            {reset.isPending ? t('auth.working') : t('auth.reset.submit')}
          </Button>
        </form>
      )}
    </AuthLayout>
  )
}
