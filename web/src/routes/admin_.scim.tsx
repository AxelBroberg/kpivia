// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { KeySquare } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, expectOk, unwrap } from '@/api/client'
import { type ScimSettings, scimSettingsQueryOptions } from '@/api/scim'
import { ssoProvidersQueryOptions } from '@/api/sso'
import { QueryError } from '@/components/admin/common'
import { FormError } from '@/components/auth/fields'
import { SecretDialog, type ShownSecret } from '@/components/auth/secret-dialog'
import { PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'
import { formatDateTime } from '@/lib/format-time'
import { ensureSections } from '@/i18n/sections'

export const Route = createFileRoute('/admin_/scim')({
  loader: () => ensureSections('scim'),
  component: ScimPage,
})

function ScimPage() {
  const { t } = useTranslation()
  const settings = useQuery(scimSettingsQueryOptions)

  return (
    <>
      <PageHeader title={t('scim.title')} description={t('scim.description')} />
      <div className="grid gap-6">
        {settings.isPending ? (
          <Skeleton className="h-48 w-full" />
        ) : settings.isError ? (
          <QueryError
            error={settings.error}
            icon={KeySquare}
            title={t('scim.title')}
            permission="settings.manage"
          />
        ) : (
          <>
            <SettingsCard key={JSON.stringify(settings.data)} settings={settings.data} />
            <TokenCard settings={settings.data} />
          </>
        )}
      </div>
    </>
  )
}

function SettingsCard({ settings }: { settings: ScimSettings }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const providers = useQuery(ssoProvidersQueryOptions)
  const [enabled, setEnabled] = useState(settings.enabled)
  const [allowAdminGroups, setAllowAdminGroups] = useState(settings.allowAdminGroups)
  const [providerId, setProviderId] = useState(settings.providerId ?? '')
  const save = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.PUT('/api/v1/settings/scim', {
          body: { enabled, allowAdminGroups, providerId: providerId === '' ? null : providerId },
        }),
      ),
    onSuccess: async (saved) => {
      toast.success(t('scim.saved'))
      queryClient.setQueryData(scimSettingsQueryOptions.queryKey, saved)
      await Promise.resolve()
    },
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{t('scim.connection')}</h2>
        </CardTitle>
        <CardDescription>{t('scim.connectionDescription')}</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        {settings.baseUrl ? (
          <div className="grid gap-1">
            <Label htmlFor="scim-base-url">{t('scim.baseUrl')}</Label>
            <Input
              id="scim-base-url"
              readOnly
              value={settings.baseUrl}
              aria-describedby="scim-base-url-hint"
              className="font-mono text-xs"
              onFocus={(e) => {
                e.currentTarget.select()
              }}
            />
            <p id="scim-base-url-hint" className="text-xs text-muted-foreground">
              {t('scim.baseUrlHint')}
            </p>
          </div>
        ) : (
          <p role="status" className="rounded-md border bg-muted px-3 py-2 text-sm">
            {t('scim.noBaseUrl')}
          </p>
        )}
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            save.mutate()
          }}
        >
          <FormError error={save.error} />
          <div className="flex items-start gap-3">
            <input
              id="scim-enabled"
              type="checkbox"
              className="mt-1"
              checked={enabled}
              aria-describedby="scim-enabled-hint"
              onChange={(e) => {
                setEnabled(e.target.checked)
              }}
            />
            <div className="grid gap-0.5">
              <Label htmlFor="scim-enabled">{t('scim.enabled')}</Label>
              <p id="scim-enabled-hint" className="text-sm text-muted-foreground">
                {t('scim.enabledHint')}
              </p>
            </div>
          </div>
          <div className="grid gap-2">
            <Label htmlFor="scim-provider">{t('scim.provider')}</Label>
            <NativeSelect
              id="scim-provider"
              value={providerId}
              aria-describedby="scim-provider-hint"
              onChange={(e) => {
                setProviderId(e.target.value)
              }}
            >
              <option value="">{t('scim.noProvider')}</option>
              {(providers.data ?? []).map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </NativeSelect>
            <p id="scim-provider-hint" className="text-xs text-muted-foreground">
              {t('scim.providerHint')}
            </p>
          </div>
          <div className="flex items-start gap-3">
            <input
              id="scim-admin-groups"
              type="checkbox"
              className="mt-1"
              checked={allowAdminGroups}
              aria-describedby="scim-admin-groups-hint"
              onChange={(e) => {
                setAllowAdminGroups(e.target.checked)
              }}
            />
            <div className="grid gap-0.5">
              <Label htmlFor="scim-admin-groups">{t('scim.adminGroups')}</Label>
              <p id="scim-admin-groups-hint" className="text-sm text-muted-foreground">
                {t('scim.adminGroupsHint')}
              </p>
            </div>
          </div>
          <div>
            <Button type="submit" disabled={save.isPending}>
              {save.isPending ? t('scim.working') : t('scim.save')}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  )
}

function TokenCard({ settings }: { settings: ScimSettings }) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const [secret, setSecret] = useState<ShownSecret>()
  const [confirming, setConfirming] = useState<'rotate' | 'revoke'>()
  const [days, setDays] = useState('365')
  const token = settings.token
  const daysNumber = Number(days)
  const daysValid = Number.isInteger(daysNumber) && daysNumber >= 1 && daysNumber <= 730
  const [now] = useState(() => Date.now())
  const daysLeft = token ? (new Date(token.expiresAt).getTime() - now) / 86_400_000 : Infinity
  const expired = daysLeft <= 0
  const expiresSoon = daysLeft > 0 && daysLeft < 14

  const create = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST('/api/v1/settings/scim/token', { body: { expiresInDays: daysNumber } }),
      ),
    onSuccess: async (created) => {
      setConfirming(undefined)
      setSecret({
        title: t('scim.tokenShownTitle'),
        description: t('scim.tokenShownBody'),
        url: created.token,
      })
      await queryClient.invalidateQueries({ queryKey: scimSettingsQueryOptions.queryKey })
    },
  })
  const revoke = useMutation({
    mutationFn: async () => {
      expectOk(await api.DELETE('/api/v1/settings/scim/token'))
    },
    onSuccess: async () => {
      toast.success(t('scim.revoked'))
      setConfirming(undefined)
      await queryClient.invalidateQueries({ queryKey: scimSettingsQueryOptions.queryKey })
    },
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{t('scim.tokenTitle')}</h2>
        </CardTitle>
        <CardDescription>{t('scim.tokenDescription')}</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        {token ? (
          <dl className="grid gap-1 text-sm">
            <div className="flex gap-2">
              <dt className="text-muted-foreground">{t('scim.tokenPrefix')}</dt>
              <dd className="font-mono">{token.prefix}…</dd>
            </div>
            <div className="flex gap-2">
              <dt className="text-muted-foreground">{t('scim.tokenCreated')}</dt>
              <dd>{formatDateTime(token.createdAt, i18n.language)}</dd>
            </div>
            <div className="flex gap-2">
              <dt className="text-muted-foreground">{t('scim.tokenExpires')}</dt>
              <dd>
                {formatDateTime(token.expiresAt, i18n.language)}
                {expired && <strong className="ml-2">{t('scim.tokenExpired')}</strong>}
                {expiresSoon && <strong className="ml-2">{t('scim.tokenExpiresSoon')}</strong>}
              </dd>
            </div>
            <div className="flex gap-2">
              <dt className="text-muted-foreground">{t('scim.tokenLastUsed')}</dt>
              <dd>
                {token.lastUsedAt
                  ? formatDateTime(token.lastUsedAt, i18n.language)
                  : t('scim.tokenNeverUsed')}
              </dd>
            </div>
          </dl>
        ) : (
          <p className="text-sm text-muted-foreground">{t('scim.noToken')}</p>
        )}
        <div className="grid max-w-xs gap-1">
          <Label htmlFor="scim-token-days">{t('scim.tokenDays')}</Label>
          <Input
            id="scim-token-days"
            type="number"
            min={1}
            max={730}
            step={1}
            inputMode="numeric"
            value={days}
            aria-describedby="scim-token-days-hint"
            onChange={(e) => {
              setDays(e.target.value)
            }}
          />
          <p id="scim-token-days-hint" className="text-xs text-muted-foreground">
            {t('scim.tokenDaysHint')}
          </p>
        </div>
        <FormError error={create.error} />
        <div className="flex gap-2">
          {token ? (
            <>
              <Button
                onClick={() => {
                  setConfirming('rotate')
                }}
              >
                {t('scim.rotate')}
              </Button>
              <Button
                variant="outline"
                onClick={() => {
                  setConfirming('revoke')
                }}
              >
                {t('scim.revoke')}
              </Button>
            </>
          ) : (
            <Button
              disabled={create.isPending || !daysValid}
              onClick={() => {
                create.mutate()
              }}
            >
              {create.isPending ? t('scim.working') : t('scim.generate')}
            </Button>
          )}
        </div>
      </CardContent>
      <SecretDialog
        link={secret}
        onClose={() => {
          setSecret(undefined)
        }}
      />
      {confirming && (
        <Dialog
          open
          onOpenChange={(o) => {
            if (!o) setConfirming(undefined)
          }}
        >
          <DialogContent>
            <DialogHeader>
              <DialogTitle>
                {confirming === 'rotate' ? t('scim.rotateTitle') : t('scim.revokeTitle')}
              </DialogTitle>
              <DialogDescription>
                {confirming === 'rotate' ? t('scim.rotateBody') : t('scim.revokeBody')}
              </DialogDescription>
            </DialogHeader>
            <FormError error={confirming === 'rotate' ? create.error : revoke.error} />
            <DialogFooter>
              <Button
                variant="outline"
                onClick={() => {
                  setConfirming(undefined)
                }}
              >
                {t('scim.cancel')}
              </Button>
              <Button
                variant="destructive"
                disabled={
                  create.isPending || revoke.isPending || (confirming === 'rotate' && !daysValid)
                }
                onClick={() => {
                  if (confirming === 'rotate') create.mutate()
                  else revoke.mutate()
                }}
              >
                {confirming === 'rotate' ? t('scim.rotate') : t('scim.revoke')}
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
      )}
    </Card>
  )
}
