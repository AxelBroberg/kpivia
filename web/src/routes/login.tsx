// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, redirect, useNavigate } from '@tanstack/react-router'
import { KeyRound, LogIn } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { type Session, sessionQueryOptions, setupStatusQueryOptions, signedIn } from '@/api/auth'
import { api, unwrap } from '@/api/client'
import type { MfaRequired } from '@/api/mfa'
import {
  parseMfaFragment,
  ssoErrorCode,
  ssoLoginProvidersQueryOptions,
  loginStartUrl,
} from '@/api/sso'
import { AuthLayout } from '@/components/auth/auth-layout'
import { Field, FormError, FormNotice, PasswordField } from '@/components/auth/fields'
import { MfaStep } from '@/components/auth/mfa-step'
import { Button } from '@/components/ui/button'
import { safeRedirect } from '@/lib/safe-redirect'
import { formText } from '@/lib/form'
import { getPasskey, PasskeyCancelled, webauthnSupported } from '@/lib/webauthn'

interface LoginSearch {
  redirect?: string
  ssoError?: string
}

export const Route = createFileRoute('/login')({
  validateSearch: (search: Record<string, unknown>): LoginSearch => ({
    ...(typeof search.redirect === 'string' ? { redirect: search.redirect } : {}),
    ...(typeof search.ssoError === 'string' ? { ssoError: search.ssoError } : {}),
  }),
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

  // After a single sign-on that still needs a second factor, the server
  // sends the challenge in the URL fragment (never sent to any server).
  const [fromSso] = useState(() => parseMfaFragment(globalThis.location.hash))
  const [challenge, setChallenge] = useState<MfaRequired | undefined>(fromSso?.challenge)
  const [showLocal, setShowLocal] = useState(false)
  const setup = useQuery(setupStatusQueryOptions)
  const sso = useQuery(ssoLoginProvidersQueryOptions)
  const providers = sso.data?.items ?? []
  const enforced = sso.data?.enforced === true && providers.length > 0
  const ssoError = ssoErrorCode(search.ssoError)

  useEffect(() => {
    if (fromSso) globalThis.history.replaceState(null, '', globalThis.location.pathname)
  }, [fromSso])

  const target = fromSso?.redirect ?? search.redirect
  const finish = async (session: Session) => {
    signedIn(queryClient, session)
    await navigate({ href: safeRedirect(target), replace: true })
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
          className="text-muted-foreground underline-offset-4 hover:underline pointer-coarse:inline-flex pointer-coarse:min-h-11 pointer-coarse:items-center"
        >
          {t('auth.login.forgot')}
        </Link>
      }
    >
      {ssoError && (
        <p
          role="alert"
          className="mb-4 rounded-md border border-destructive/30 bg-destructive/5 px-3 py-2 text-sm text-destructive"
        >
          {t(`sso.login.errors.${ssoError}`)}
        </p>
      )}
      {providers.length > 0 && (
        <div className="mb-4 grid gap-2">
          {providers.map((p) => (
            <Button key={p.id} variant="outline" asChild>
              <a href={loginStartUrl(p, search.redirect)}>
                <LogIn aria-hidden="true" />
                {t('sso.login.with', { name: p.name })}
              </a>
            </Button>
          ))}
          {enforced ? (
            <>
              <p className="text-center text-xs text-muted-foreground">{t('sso.login.enforced')}</p>
              <Button
                type="button"
                variant="link"
                size="sm"
                aria-expanded={showLocal}
                onClick={() => {
                  setShowLocal((v) => !v)
                }}
              >
                {showLocal ? t('sso.login.hideLocal') : t('sso.login.showLocal')}
              </Button>
            </>
          ) : (
            <p className="text-center text-xs text-muted-foreground">{t('sso.login.or')}</p>
          )}
        </div>
      )}
      {(!enforced || showLocal) && (
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            const form = new FormData(e.currentTarget)
            login.mutate({ email: formText(form, 'email'), password: formText(form, 'password') })
          }}
        >
          <FormError error={login.error} />
          <Field
            label={t('auth.email')}
            name="email"
            type="email"
            autoComplete="username"
            required
          />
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
      )}
    </AuthLayout>
  )
}
