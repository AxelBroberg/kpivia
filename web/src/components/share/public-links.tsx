// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Copy, Link2, Lock, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ApiError } from '@/api/client'
import { createPublicLink, publicLinksOptions, revokePublicLink } from '@/api/public-links'
import { useErrorMessage } from '@/components/auth/hooks'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

const DAY_MS = 24 * 60 * 60 * 1000

/** The public links of a dashboard: create, copy once, revoke. Off unless the server allows them. */
export function PublicLinksSection({ dashboardId }: { dashboardId: string }) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const [days, setDays] = useState('7')
  const [password, setPassword] = useState('')
  const [created, setCreated] = useState<string>()
  const links = useQuery(publicLinksOptions(dashboardId))
  const refresh = () => queryClient.invalidateQueries({ queryKey: ['public-links', dashboardId] })

  const maxDays = Math.max(1, Math.floor((links.data?.maxLifetimeHours ?? 24) / 24))
  const n = Math.min(Math.max(Number.parseInt(days, 10) || 1, 1), maxDays)

  const create = useMutation({
    mutationFn: () =>
      createPublicLink(dashboardId, {
        expiresAt: new Date(Date.now() + n * DAY_MS).toISOString(),
        ...(password === '' ? {} : { password }),
      }),
    onSuccess: async (r) => {
      setCreated(`${globalThis.location.origin}/p/${r.secret}`)
      setPassword('')
      await refresh()
    },
    onError: (e) =>
      toast.error(
        e instanceof ApiError && e.status === 403 ? t('publicLinks.denied') : errorMessage(e),
      ),
  })
  const revoke = useMutation({
    mutationFn: (id: string) => revokePublicLink(dashboardId, id),
    onSuccess: refresh,
    onError: (e) => toast.error(errorMessage(e)),
  })

  const copy = async (url: string) => {
    try {
      await navigator.clipboard.writeText(url)
      toast.success(t('publicLinks.copied'))
    } catch {
      // Clipboard access can be blocked; the link stays selectable on screen.
    }
  }

  if (links.isError) {
    // Without manage access the section is simply not offered.
    if (
      links.error instanceof ApiError &&
      (links.error.status === 403 || links.error.status === 404)
    ) {
      return null
    }
    return (
      <p role="alert" className="text-sm text-destructive">
        {errorMessage(links.error)}
      </p>
    )
  }
  if (!links.isSuccess) return null
  const now = links.dataUpdatedAt
  const date = (iso: string) => new Date(iso).toLocaleString(i18n.language)

  return (
    <section className="grid gap-2" aria-labelledby="public-links-title">
      <h3 id="public-links-title" className="flex items-center gap-2 text-sm font-medium">
        <Link2 aria-hidden="true" className="size-4" />
        {t('publicLinks.title')}
      </h3>
      {!links.data.enabled ? (
        <p className="text-sm text-muted-foreground">{t('publicLinks.disabled')}</p>
      ) : (
        <>
          <p className="text-xs text-muted-foreground">{t('publicLinks.intro')}</p>
          <form
            className="grid gap-2 sm:grid-cols-[8rem_1fr_auto] sm:items-end"
            onSubmit={(e) => {
              e.preventDefault()
              create.mutate()
            }}
          >
            <div className="grid gap-1">
              <Label htmlFor="public-link-days" className="text-xs">
                {t('publicLinks.expiresIn')}
              </Label>
              <div className="flex items-center gap-2">
                <Input
                  id="public-link-days"
                  type="number"
                  inputMode="numeric"
                  min={1}
                  max={maxDays}
                  value={days}
                  onChange={(e) => {
                    setDays(e.currentTarget.value)
                  }}
                />
                <span className="text-sm text-muted-foreground">
                  {t('publicLinks.days', { count: n })}
                </span>
              </div>
            </div>
            <div className="grid gap-1">
              <Label htmlFor="public-link-password-new" className="text-xs">
                {t('publicLinks.password')}
              </Label>
              <Input
                id="public-link-password-new"
                type="password"
                autoComplete="new-password"
                minLength={8}
                maxLength={128}
                value={password}
                aria-describedby="public-link-password-hint"
                onChange={(e) => {
                  setPassword(e.currentTarget.value)
                }}
              />
            </div>
            <Button
              type="submit"
              disabled={create.isPending || (password !== '' && password.length < 8)}
            >
              {t('publicLinks.create')}
            </Button>
          </form>
          <p id="public-link-password-hint" className="text-xs text-muted-foreground">
            {t('publicLinks.passwordHint')}
          </p>
          {created && (
            <div role="status" className="grid gap-1 rounded-md border bg-muted/40 p-2">
              <p className="text-sm font-medium">{t('publicLinks.created')}</p>
              <div className="flex items-center gap-2">
                <Input
                  readOnly
                  value={created}
                  aria-label={t('publicLinks.created')}
                  onFocus={(e) => {
                    e.currentTarget.select()
                  }}
                />
                <Button
                  variant="outline"
                  size="icon-sm"
                  aria-label={t('publicLinks.copy')}
                  onClick={() => void copy(created)}
                >
                  <Copy aria-hidden="true" />
                </Button>
              </div>
              <p className="text-xs text-muted-foreground">{t('publicLinks.createdHint')}</p>
            </div>
          )}
        </>
      )}
      {links.data.links.length === 0 ? (
        links.data.enabled && (
          <p className="text-sm text-muted-foreground">{t('publicLinks.none')}</p>
        )
      ) : (
        <ul className="grid gap-1">
          {links.data.links.map((l) => {
            const ended = l.revokedAt
              ? 'revoked'
              : new Date(l.expiresAt).getTime() <= now
                ? 'expired'
                : ''
            return (
              <li key={l.id} className="flex items-center gap-2 text-sm">
                <code className="shrink-0 rounded bg-muted px-1">{l.prefix}…</code>
                <span className="min-w-0 flex-1 truncate text-muted-foreground">
                  {ended === 'revoked'
                    ? t('publicLinks.revoked')
                    : ended === 'expired'
                      ? t('publicLinks.expired')
                      : `${t('publicLinks.expires')} ${date(l.expiresAt)}`}
                  {' · '}
                  {t('publicLinks.uses', { count: l.useCount })}
                </span>
                {l.hasPassword && (
                  <Lock
                    aria-label={t('publicLinks.withPassword')}
                    className="size-4 shrink-0 text-muted-foreground"
                  />
                )}
                {ended === '' && (
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t('publicLinks.revoke', { prefix: l.prefix })}
                    onClick={() => {
                      revoke.mutate(l.id)
                    }}
                  >
                    <X aria-hidden="true" />
                  </Button>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </section>
  )
}
