// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { Download, Laptop, LogOut, ShieldCheck } from 'lucide-react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { sessionQueryOptions, sessionsQueryOptions, signedOut } from '@/api/auth'
import { ownDataExportUrl } from '@/api/privacy'
import { api, unwrap } from '@/api/client'
import { FormatRegionCard } from '@/components/account/format-region-card'
import { FormError, FormNotice, PasswordField } from '@/components/auth/fields'
import { useErrorMessage, usePasswordMinLength } from '@/components/auth/hooks'
import { PageHeader } from '@/components/shell/page'
import { TokensCard } from '@/components/tokens/tokens-card'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Skeleton } from '@/components/ui/skeleton'
import { ensureSections } from '@/i18n/sections'
import { formatRelative } from '@/lib/format-time'
import { formText } from '@/lib/form'
import { describeUserAgent } from '@/lib/user-agent'

const ME = { kind: 'me' } as const

export const Route = createFileRoute('/account')({
  loader: () => ensureSections('privacy'),
  component: AccountPage,
})

function AccountPage() {
  const { t } = useTranslation()
  const { data: session } = useQuery(sessionQueryOptions)
  return (
    <>
      <PageHeader
        title={t('account.title')}
        description={
          session
            ? t('account.signedInAs', { email: session.user.email })
            : t('account.description')
        }
      />
      <div className="grid gap-6 *:min-w-0 lg:grid-cols-2">
        <ChangePasswordCard />
        <FormatRegionCard />
        <SecurityCard />
        <SessionsCard />
        <OwnDataCard />
        <div className="lg:col-span-2">
          <TokensCard owner={ME} description={t('tokens.mineDescription')} />
        </div>
      </div>
    </>
  )
}

function SecurityCard() {
  const { t } = useTranslation()
  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{t('mfa.security.accountCard')}</h2>
        </CardTitle>
        <CardDescription>{t('mfa.security.accountCardBody')}</CardDescription>
      </CardHeader>
      <CardContent>
        <Button variant="outline" asChild>
          <Link to="/account/security">
            <ShieldCheck aria-hidden="true" />
            {t('mfa.security.manage')}
          </Link>
        </Button>
      </CardContent>
    </Card>
  )
}

function ChangePasswordCard() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const minLength = usePasswordMinLength()
  const change = useMutation({
    mutationFn: async (body: { currentPassword: string; newPassword: string }) => {
      const result = await api.POST('/api/v1/auth/password', { body })
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: sessionsQueryOptions.queryKey })
    },
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{t('account.passwordTitle')}</h2>
        </CardTitle>
        <CardDescription>{t('account.passwordDescription')}</CardDescription>
      </CardHeader>
      <CardContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            const formEl = e.currentTarget
            const form = new FormData(formEl)
            change.mutate(
              {
                currentPassword: formText(form, 'currentPassword'),
                newPassword: formText(form, 'newPassword'),
              },
              {
                onSuccess: () => {
                  formEl.reset()
                },
              },
            )
          }}
        >
          {change.isSuccess && <FormNotice>{t('account.passwordChanged')}</FormNotice>}
          <FormError error={change.error} />
          <PasswordField
            label={t('auth.currentPassword')}
            name="currentPassword"
            autoComplete="current-password"
            required
          />
          <PasswordField
            label={t('auth.newPassword')}
            name="newPassword"
            autoComplete="new-password"
            maxLength={256}
            hint={t('auth.passwordHint', { min: minLength })}
            required
          />
          <div>
            <Button type="submit" disabled={change.isPending}>
              {change.isPending ? t('auth.working') : t('account.passwordSubmit')}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  )
}

function SessionsCard() {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const errorMessage = useErrorMessage()
  const sessions = useQuery(sessionsQueryOptions)

  const revoke = useMutation({
    mutationFn: async (sessionId: string) => {
      const result = await api.DELETE('/api/v1/auth/sessions/{sessionId}', {
        params: { path: { sessionId } },
      })
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: async () => {
      toast.success(t('account.sessionEnded'))
      await queryClient.invalidateQueries({ queryKey: sessionsQueryOptions.queryKey })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const everywhere = useMutation({
    mutationFn: async () => {
      const result = await api.POST('/api/v1/auth/logout-everywhere')
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: async () => {
      signedOut(queryClient)
      await navigate({ to: '/login' })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{t('account.sessionsTitle')}</h2>
        </CardTitle>
        <CardDescription>{t('account.sessionsDescription')}</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        {sessions.isPending ? (
          <Skeleton className="h-24 w-full" />
        ) : sessions.isError ? (
          <FormError error={sessions.error} />
        ) : (
          <ul className="min-w-0 divide-y rounded-md border">
            {sessions.data.map((s) => (
              <li key={s.id} className="flex items-center gap-3 px-3 py-2.5">
                <Laptop aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
                <div className="min-w-0 flex-1">
                  <p className="flex items-center gap-2 text-sm font-medium">
                    <span className="min-w-0 truncate">
                      {describeUserAgent(s.userAgent) ?? t('account.unknownDevice')}
                    </span>
                    {s.current && <Badge variant="info">{t('account.thisDevice')}</Badge>}
                  </p>
                  <p className="truncate text-xs text-muted-foreground">
                    {[
                      s.ip,
                      t('account.lastActive', {
                        time: formatRelative(s.lastSeenAt, i18n.language),
                      }),
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </p>
                </div>
                {!s.current && (
                  <Button
                    variant="ghost"
                    size="sm"
                    disabled={revoke.isPending}
                    onClick={() => {
                      revoke.mutate(s.id)
                    }}
                  >
                    {t('account.endSession')}
                  </Button>
                )}
              </li>
            ))}
          </ul>
        )}
        <div>
          <Button
            variant="outline"
            disabled={everywhere.isPending}
            onClick={() => {
              everywhere.mutate()
            }}
          >
            <LogOut aria-hidden="true" />
            {t('account.signOutEverywhere')}
          </Button>
        </div>
      </CardContent>
    </Card>
  )
}

function OwnDataCard() {
  const { t } = useTranslation()
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('privacy.account.title')}</CardTitle>
        <CardDescription>{t('privacy.account.description')}</CardDescription>
      </CardHeader>
      <CardContent>
        <Button variant="outline" asChild>
          <a href={ownDataExportUrl} download>
            <Download aria-hidden="true" />
            {t('privacy.account.download')}
          </a>
        </Button>
      </CardContent>
    </Card>
  )
}
