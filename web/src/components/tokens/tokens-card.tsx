// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { KeyRound, Plus } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  type APIToken,
  createToken,
  revokeToken,
  scopesQueryOptions,
  type TokenOwner,
  tokensQueryOptions,
} from '@/api/tokens'
import { Field, FormError } from '@/components/auth/fields'
import { useErrorMessage } from '@/components/auth/hooks'
import { SecretDialog, type ShownSecret } from '@/components/auth/secret-dialog'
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
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { formatDateTime, formatRelative } from '@/lib/format-time'
import { formText } from '@/lib/form'

const LIFETIMES = [7, 30, 90, 365] as const

/** API tokens of the signed-in user or of a service account. */
export function TokensCard({ owner, description }: { owner: TokenOwner; description: string }) {
  const { t } = useTranslation()
  const tokens = useQuery(tokensQueryOptions(owner))
  const [createOpen, setCreateOpen] = useState(false)
  const [secret, setSecret] = useState<ShownSecret>()

  return (
    <Card>
      <CardHeader className="flex flex-row items-start justify-between gap-4">
        <div className="grid gap-1.5">
          <CardTitle>
            <h2>{t('tokens.title')}</h2>
          </CardTitle>
          <CardDescription>{description}</CardDescription>
        </div>
        <Button
          variant="outline"
          onClick={() => {
            setCreateOpen(true)
          }}
        >
          <Plus aria-hidden="true" />
          {t('tokens.create')}
        </Button>
      </CardHeader>
      <CardContent>
        {tokens.isPending ? (
          <Skeleton className="h-12 w-full" />
        ) : tokens.isError ? (
          <FormError error={tokens.error} />
        ) : tokens.data.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('tokens.empty')}</p>
        ) : (
          <ul className="grid gap-2">
            {tokens.data.map((tok) => (
              <TokenRow key={tok.id} token={tok} owner={owner} />
            ))}
          </ul>
        )}
      </CardContent>
      <CreateTokenDialog
        owner={owner}
        open={createOpen}
        onOpenChange={setCreateOpen}
        onCreated={(tok) => {
          setSecret({
            title: t('tokens.createdTitle', { name: tok.name }),
            description: t('tokens.createdDescription'),
            url: tok.token,
          })
        }}
      />
      <SecretDialog
        link={secret}
        onClose={() => {
          setSecret(undefined)
        }}
      />
    </Card>
  )
}

function TokenRow({ token, owner }: { token: APIToken; owner: TokenOwner }) {
  const { t, i18n } = useTranslation()
  const [now] = useState(Date.now)
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const expired = new Date(token.expiresAt).getTime() <= now
  const revoke = useMutation({
    mutationFn: () => revokeToken(token.id),
    onSuccess: async () => {
      toast.success(t('tokens.revoked', { name: token.name }))
      await queryClient.invalidateQueries({ queryKey: tokensQueryOptions(owner).queryKey })
    },
    onError: (err) => {
      toast.error(errorMessage(err))
    },
  })
  return (
    <li className="flex items-center justify-between gap-4 rounded-md border px-3 py-2">
      <div className="flex min-w-0 items-start gap-3">
        <KeyRound aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-muted-foreground" />
        <div className="grid min-w-0 gap-0.5">
          <span className="truncate text-sm font-medium">
            {token.name} <code className="text-xs text-muted-foreground">{token.prefix}…</code>
          </span>
          <span className="text-xs text-muted-foreground">
            {token.scopes ? token.scopes.join(', ') : t('tokens.allPermissions')}
          </span>
          <span className="text-xs text-muted-foreground">
            {expired
              ? t('tokens.expired')
              : t('tokens.expires', { time: formatDateTime(token.expiresAt, i18n.language) })}
            {' · '}
            {token.lastUsedAt
              ? t('tokens.lastUsed', { time: formatRelative(token.lastUsedAt, i18n.language) })
              : t('tokens.neverUsed')}
          </span>
        </div>
      </div>
      <Button
        variant="outline"
        size="sm"
        disabled={revoke.isPending}
        aria-label={t('tokens.revokeLabel', { name: token.name })}
        onClick={() => {
          revoke.mutate()
        }}
      >
        {t('tokens.revoke')}
      </Button>
    </li>
  )
}

function CreateTokenDialog({
  owner,
  open,
  onOpenChange,
  onCreated,
}: {
  owner: TokenOwner
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: (token: { name: string; token: string }) => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const scopes = useQuery({ ...scopesQueryOptions, enabled: open })
  const [limit, setLimit] = useState(false)
  const lifetimeId = useId()
  const create = useMutation({
    mutationFn: (body: { name: string; days: number; scopes?: string[] }) =>
      createToken(owner, {
        name: body.name,
        scopes: body.scopes,
        expiresAt: new Date(Date.now() + body.days * 24 * 60 * 60 * 1000).toISOString(),
      }),
    onSuccess: async (tok) => {
      onOpenChange(false)
      onCreated({ name: tok.name, token: tok.token })
      await queryClient.invalidateQueries({ queryKey: tokensQueryOptions(owner).queryKey })
    },
  })

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) {
          create.reset()
          setLimit(false)
        }
        onOpenChange(o)
      }}
    >
      <DialogContent className="max-h-[90dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{t('tokens.createTitle')}</DialogTitle>
          <DialogDescription>{t('tokens.createDescription')}</DialogDescription>
        </DialogHeader>
        <form
          id="token-form"
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            const form = new FormData(e.currentTarget)
            create.mutate({
              name: formText(form, 'name'),
              days: Number(formText(form, 'lifetime')),
              scopes: limit
                ? form.getAll('scope').filter((v): v is string => typeof v === 'string')
                : undefined,
            })
          }}
        >
          <FormError error={create.error} />
          <Field
            label={t('tokens.name')}
            name="name"
            maxLength={100}
            hint={t('tokens.nameHint')}
            required
          />
          <div className="grid gap-2">
            <Label htmlFor={lifetimeId}>{t('tokens.lifetime')}</Label>
            <select
              id={lifetimeId}
              name="lifetime"
              defaultValue="90"
              className="h-9 rounded-md border border-input bg-transparent px-3 text-sm"
            >
              {LIFETIMES.map((d) => (
                <option key={d} value={d}>
                  {t('tokens.days', { count: d })}
                </option>
              ))}
            </select>
          </div>
          <fieldset className="grid gap-2">
            <legend className="mb-2 text-sm font-medium">{t('tokens.permissions')}</legend>
            <label className="flex items-center gap-2 text-sm">
              <input
                type="radio"
                name="limit"
                checked={!limit}
                onChange={() => {
                  setLimit(false)
                }}
              />
              {t('tokens.allPermissionsOption')}
            </label>
            <label className="flex items-center gap-2 text-sm">
              <input
                type="radio"
                name="limit"
                checked={limit}
                onChange={() => {
                  setLimit(true)
                }}
              />
              {t('tokens.limitOption')}
            </label>
            {limit && (
              <div className="ml-6 grid gap-1.5">
                {scopes.data?.map((s) => (
                  <div key={s.name} className="flex items-start gap-2 text-sm">
                    <input
                      type="checkbox"
                      id={`${lifetimeId}-${s.name}`}
                      name="scope"
                      value={s.name}
                      className="mt-1"
                    />
                    <label htmlFor={`${lifetimeId}-${s.name}`}>
                      <code className="text-xs">{s.name}</code>
                      <span className="block text-xs text-muted-foreground">{s.description}</span>
                    </label>
                  </div>
                ))}
              </div>
            )}
          </fieldset>
        </form>
        <DialogFooter>
          <Button type="submit" form="token-form" disabled={create.isPending}>
            {create.isPending ? t('auth.working') : t('tokens.createSubmit')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
