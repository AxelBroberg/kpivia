import { useMutation, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, redirect, useNavigate } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { sessionQueryOptions, setupStatusQueryOptions, signedIn } from '@/api/auth'
import { api, unwrap } from '@/api/client'
import { AuthLayout } from '@/components/auth/auth-layout'
import { Field, FormError, PasswordField } from '@/components/auth/fields'
import { Button } from '@/components/ui/button'
import { safeRedirect } from '@/lib/safe-redirect'
import { formText } from '@/lib/form'

interface LoginSearch {
  redirect?: string
}

export const Route = createFileRoute('/login')({
  validateSearch: (search: Record<string, unknown>): LoginSearch =>
    typeof search.redirect === 'string' ? { redirect: search.redirect } : {},
  beforeLoad: async ({ context, search }) => {
    const session = await context.queryClient.query({ ...sessionQueryOptions, staleTime: 'static' })
    if (session) redirect({ href: safeRedirect(search.redirect), throw: true })
    const setup = await context.queryClient.query(setupStatusQueryOptions)
    if (setup.required) redirect({ to: '/setup', throw: true })
  },
  component: LoginPage,
})

function LoginPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const search = Route.useSearch()

  const login = useMutation({
    mutationFn: async (body: { email: string; password: string }) =>
      unwrap(await api.POST('/api/v1/auth/login', { body })),
    onSuccess: async (session) => {
      signedIn(queryClient, session)
      await navigate({ href: safeRedirect(search.redirect), replace: true })
    },
  })

  return (
    <AuthLayout
      title={t('auth.login.title')}
      description={t('auth.login.description')}
      footer={
        <Link
          to="/forgot-password"
          className="text-muted-foreground underline-offset-4 hover:underline"
        >
          {t('auth.login.forgot')}
        </Link>
      }
    >
      <form
        className="grid gap-4"
        onSubmit={(e) => {
          e.preventDefault()
          const form = new FormData(e.currentTarget)
          login.mutate({ email: formText(form, 'email'), password: formText(form, 'password') })
        }}
      >
        <FormError error={login.error} />
        <Field label={t('auth.email')} name="email" type="email" autoComplete="username" required />
        <PasswordField
          label={t('auth.password')}
          name="password"
          autoComplete="current-password"
          required
        />
        <Button type="submit" disabled={login.isPending}>
          {login.isPending ? t('auth.working') : t('auth.login.submit')}
        </Button>
      </form>
    </AuthLayout>
  )
}
