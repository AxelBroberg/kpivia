import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, redirect, useNavigate } from '@tanstack/react-router'
import { KeyRound } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { type Session, sessionQueryOptions, setupStatusQueryOptions, signedIn } from '@/api/auth'
import { api, unwrap } from '@/api/client'
import type { MfaRequired } from '@/api/mfa'
import { AuthLayout } from '@/components/auth/auth-layout'
import { Field, FormError, FormNotice, PasswordField } from '@/components/auth/fields'
import { MfaStep } from '@/components/auth/mfa-step'
import { Button } from '@/components/ui/button'
import { safeRedirect } from '@/lib/safe-redirect'
import { formText } from '@/lib/form'
import { getPasskey, PasskeyCancelled, webauthnSupported } from '@/lib/webauthn'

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

  const [challenge, setChallenge] = useState<MfaRequired>()
  const setup = useQuery(setupStatusQueryOptions)

  const finish = async (session: Session) => {
    signedIn(queryClient, session)
    await navigate({ href: safeRedirect(search.redirect), replace: true })
  }

  const login = useMutation({
    mutationFn: async (body: { email: string; password: string }) =>
      unwrap(await api.POST('/api/v1/auth/login', { body })),
    onSuccess: async (result) => {
      if ('mfaRequired' in result) setChallenge(result)
      else await finish(result)
    },
  })

  const passkeyLogin = useMutation({
    mutationFn: async () => {
      const { token, options } = unwrap(await api.POST('/api/v1/auth/passkey/login/options'))
      const assertion = await getPasskey(options)
      return unwrap(await api.POST('/api/v1/auth/passkey/login', { body: { token, assertion } }))
    },
    onSuccess: finish,
  })

  if (challenge) {
    return (
      <AuthLayout title={t('mfa.login.title')}>
        <MfaStep
          challenge={challenge}
          onSession={(session) => {
            void finish(session)
          }}
          onCancel={() => {
            setChallenge(undefined)
            login.reset()
          }}
        />
      </AuthLayout>
    )
  }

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
        {setup.data?.passkeyLogin && webauthnSupported() && (
          <>
            <p className="text-center text-xs text-muted-foreground">{t('mfa.login.or')}</p>
            {passkeyLogin.error instanceof PasskeyCancelled ? (
              <FormNotice>{t('mfa.login.cancelled')}</FormNotice>
            ) : (
              <FormError error={passkeyLogin.error} />
            )}
            <Button
              type="button"
              variant="outline"
              disabled={passkeyLogin.isPending}
              onClick={() => {
                passkeyLogin.mutate()
              }}
            >
              <KeyRound aria-hidden="true" />
              {t('mfa.login.withPasskey')}
            </Button>
          </>
        )}
      </form>
    </AuthLayout>
  )
}
