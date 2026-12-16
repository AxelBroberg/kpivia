// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { ArrowLeft, KeyRound, ShieldCheck, Smartphone } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { sessionKey } from '@/api/auth'
import { api, expectOk, unwrap } from '@/api/client'
import {
  mfaStatusQueryOptions,
  type MfaStatus,
  type Passkey,
  passkeysQueryOptions,
} from '@/api/mfa'
import { Field, FormError, FormNotice } from '@/components/auth/fields'
import { useErrorMessage } from '@/components/auth/hooks'
import { QrCode } from '@/components/auth/qr-code'
import { RecoveryCodesDialog } from '@/components/auth/recovery-codes-dialog'
import { ReauthCancelled, useReauth } from '@/components/auth/reauth'
import { PageHeader } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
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
import { Skeleton } from '@/components/ui/skeleton'
import { formatRelative } from '@/lib/format-time'
import { formText } from '@/lib/form'
import { createPasskey, PasskeyCancelled, webauthnSupported } from '@/lib/webauthn'

export const Route = createFileRoute('/account_/security')({
  component: SecurityPage,
})

/** Toast for failures, except the user backing out of a prompt. */
function useFailureToast() {
  const { t } = useTranslation()
  const errorMessage = useErrorMessage()
  return (error: unknown) => {
    if (error instanceof ReauthCancelled) return
    toast.error(
      error instanceof PasskeyCancelled
        ? t('mfa.security.passkeys.cancelled')
        : errorMessage(error),
    )
  }
}

function SecurityPage() {
  const { t } = useTranslation()
  const status = useQuery(mfaStatusQueryOptions)
  const [codes, setCodes] = useState<string[]>()
  const { guard, dialog } = useReauth()
  const queryClient = useQueryClient()

  /** Refreshes what an enrolment or removal changes, including the session's restrictions. */
  const refresh = async () => {
    await Promise.all([
      queryClient.invalidateQueries({ queryKey: mfaStatusQueryOptions.queryKey }),
      queryClient.invalidateQueries({ queryKey: passkeysQueryOptions.queryKey }),
      queryClient.invalidateQueries({ queryKey: sessionKey }),
    ])
  }

  return (
    <>
      <PageHeader
        title={t('mfa.security.title')}
        description={t('mfa.security.description')}
        actions={
          <Button variant="outline" asChild>
            <Link to="/account">
              <ArrowLeft aria-hidden="true" />
              {t('mfa.security.back')}
            </Link>
          </Button>
        }
      />
      {status.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : status.isError ? (
        <FormError error={status.error} />
      ) : (
        <div className="grid gap-6">
          {status.data.enrolmentRequired && (
            <div role="status" className="rounded-xl border border-brand/30 bg-brand-subtle p-4">
              <p className="font-medium">{t('mfa.security.requiredTitle')}</p>
              <p className="mt-1 text-sm text-muted-foreground">{t('mfa.security.requiredBody')}</p>
            </div>
          )}
          <div className="grid gap-6 lg:grid-cols-2">
            <TotpCard status={status.data} guard={guard} onCodes={setCodes} onChanged={refresh} />
            <PasskeysCard
              status={status.data}
              guard={guard}
              onCodes={setCodes}
              onChanged={refresh}
            />
            <div className="lg:col-span-2">
              <RecoveryCard
                status={status.data}
                guard={guard}
                onCodes={setCodes}
                onChanged={refresh}
              />
            </div>
          </div>
        </div>
      )}
      <RecoveryCodesDialog
        codes={codes}
        onClose={() => {
          setCodes(undefined)
        }}
      />
      {dialog}
    </>
  )
}

interface CardProps {
  status: MfaStatus
  guard: <T>(action: () => Promise<T>) => Promise<T>
  onCodes: (codes: string[]) => void
  onChanged: () => Promise<void>
}

function TotpCard({ status, guard, onCodes, onChanged }: CardProps) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const failed = useFailureToast()
  const remove = useMutation({
    mutationFn: () =>
      guard(async () => {
        expectOk(await api.DELETE('/api/v1/auth/mfa/totp'))
      }),
    onSuccess: async () => {
      toast.success(t('mfa.security.totp.removed'))
      await onChanged()
    },
    onError: failed,
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <Smartphone aria-hidden="true" className="size-4" />
          <h2>{t('mfa.security.totp.title')}</h2>
          <Badge variant={status.totpEnabled ? 'success' : 'outline'}>
            {status.totpEnabled ? t('mfa.security.totp.enabled') : t('mfa.security.totp.disabled')}
          </Badge>
        </CardTitle>
        <CardDescription>{t('mfa.security.totp.description')}</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3">
        {!status.totpAvailable && (
          <p className="text-sm text-muted-foreground">{t('mfa.security.totp.unavailable')}</p>
        )}
        {status.totpEnabled ? (
          <div>
            <Button
              variant="outline"
              disabled={remove.isPending}
              onClick={() => {
                remove.mutate()
              }}
            >
              {t('mfa.security.totp.remove')}
            </Button>
          </div>
        ) : (
          <div>
            <Button
              disabled={!status.totpAvailable}
              onClick={() => {
                setOpen(true)
              }}
            >
              {t('mfa.security.totp.setup')}
            </Button>
          </div>
        )}
      </CardContent>
      {open && (
        <TotpDialog
          onClose={() => {
            setOpen(false)
          }}
          onEnrolled={async (codes) => {
            setOpen(false)
            toast.success(t('mfa.security.totp.enrolled'))
            if (codes?.length) onCodes(codes)
            await onChanged()
          }}
        />
      )}
    </Card>
  )
}

function TotpDialog({
  onClose,
  onEnrolled,
}: {
  onClose: () => void
  onEnrolled: (codes: string[] | undefined) => Promise<void>
}) {
  const { t } = useTranslation()
  const start = useQuery({
    queryKey: ['auth', 'mfa', 'totp-start'],
    queryFn: async () => unwrap(await api.POST('/api/v1/auth/mfa/totp/start')),
    // A new secret per dialog: never cached, never refetched.
    gcTime: 0,
    staleTime: Infinity,
    retry: false,
  })
  const confirm = useMutation({
    mutationFn: async (code: string) =>
      unwrap(await api.POST('/api/v1/auth/mfa/totp/confirm', { body: { code } })),
    onSuccess: (result) => onEnrolled(result.recoveryCodes),
  })

  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('mfa.security.totp.dialogTitle')}</DialogTitle>
          <DialogDescription>{t('mfa.security.totp.scan')}</DialogDescription>
        </DialogHeader>
        {start.isPending ? (
          <Skeleton className="h-48 w-48" />
        ) : start.isError ? (
          <FormError error={start.error} />
        ) : (
          <div className="grid gap-4">
            <div className="flex justify-center">
              <QrCode text={start.data.uri} />
            </div>
            <div className="grid gap-1">
              <p className="text-xs text-muted-foreground">{t('mfa.security.totp.manual')}</p>
              <code className="rounded-md bg-muted px-2 py-1.5 font-mono text-sm break-all">
                {start.data.secret}
              </code>
              <p className="sr-only">
                {t('mfa.security.totp.uri')}: {start.data.uri}
              </p>
            </div>
            <form
              id="totp-confirm"
              className="grid gap-3"
              onSubmit={(e) => {
                e.preventDefault()
                confirm.mutate(formText(new FormData(e.currentTarget), 'code'))
              }}
            >
              <FormError error={confirm.error} />
              <Field
                label={t('mfa.security.totp.code')}
                name="code"
                inputMode="numeric"
                autoComplete="one-time-code"
                pattern="[0-9 ]*"
                maxLength={12}
                required
              />
            </form>
          </div>
        )}
        <DialogFooter>
          <Button
            type="submit"
            form="totp-confirm"
            disabled={!start.isSuccess || confirm.isPending}
          >
            {confirm.isPending ? t('auth.working') : t('mfa.security.totp.confirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function PasskeysCard({ status, guard, onCodes, onChanged }: CardProps) {
  const { t, i18n } = useTranslation()
  const failed = useFailureToast()
  const passkeys = useQuery(passkeysQueryOptions)
  const [adding, setAdding] = useState(false)
  const [renaming, setRenaming] = useState<Passkey>()
  const supported = webauthnSupported()

  const remove = useMutation({
    mutationFn: (p: Passkey) =>
      guard(async () => {
        expectOk(
          await api.DELETE('/api/v1/auth/passkeys/{passkeyId}', {
            params: { path: { passkeyId: p.id } },
          }),
        )
      }),
    onSuccess: async () => {
      toast.success(t('mfa.security.passkeys.removed'))
      await onChanged()
    },
    onError: failed,
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <KeyRound aria-hidden="true" className="size-4" />
          <h2>{t('mfa.security.passkeys.title')}</h2>
        </CardTitle>
        <CardDescription>{t('mfa.security.passkeys.description')}</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3">
        {passkeys.isPending ? (
          <Skeleton className="h-16 w-full" />
        ) : passkeys.isError ? (
          <FormError error={passkeys.error} />
        ) : passkeys.data.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('mfa.security.passkeys.empty')}</p>
        ) : (
          <ul className="divide-y rounded-md border">
            {passkeys.data.map((p) => (
              <li key={p.id} className="flex items-center gap-3 px-3 py-2.5">
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium">{p.name}</p>
                  <p className="truncate text-xs text-muted-foreground">
                    {p.lastUsedAt
                      ? t('mfa.security.passkeys.lastUsed', {
                          time: formatRelative(p.lastUsedAt, i18n.language),
                        })
                      : t('mfa.security.passkeys.neverUsed')}
                  </p>
                </div>
                <Button
                  variant="ghost"
                  size="sm"
                  aria-label={`${t('mfa.security.passkeys.rename')}: ${p.name}`}
                  onClick={() => {
                    setRenaming(p)
                  }}
                >
                  {t('mfa.security.passkeys.rename')}
                </Button>
                <Button
                  variant="ghost"
                  size="sm"
                  disabled={remove.isPending}
                  aria-label={`${t('mfa.security.passkeys.remove')}: ${p.name}`}
                  onClick={() => {
                    remove.mutate(p)
                  }}
                >
                  {t('mfa.security.passkeys.remove')}
                </Button>
              </li>
            ))}
          </ul>
        )}
        {!status.passkeysAvailable ? (
          <p className="text-sm text-muted-foreground">{t('mfa.security.passkeys.unavailable')}</p>
        ) : !supported ? (
          <p className="text-sm text-muted-foreground">{t('mfa.security.passkeys.unsupported')}</p>
        ) : (
          <div>
            <Button
              onClick={() => {
                setAdding(true)
              }}
            >
              {t('mfa.security.passkeys.add')}
            </Button>
          </div>
        )}
      </CardContent>
      {adding && (
        <AddPasskeyDialog
          onClose={() => {
            setAdding(false)
          }}
          onAdded={async (codes) => {
            setAdding(false)
            toast.success(t('mfa.security.passkeys.added'))
            if (codes?.length) onCodes(codes)
            await onChanged()
          }}
        />
      )}
      {renaming && (
        <RenamePasskeyDialog
          passkey={renaming}
          onClose={() => {
            setRenaming(undefined)
          }}
          onRenamed={async () => {
            setRenaming(undefined)
            toast.success(t('mfa.security.passkeys.renamed'))
            await onChanged()
          }}
        />
      )}
    </Card>
  )
}

function AddPasskeyDialog({
  onClose,
  onAdded,
}: {
  onClose: () => void
  onAdded: (codes: string[] | undefined) => Promise<void>
}) {
  const { t } = useTranslation()
  const add = useMutation({
    mutationFn: async (name: string) => {
      const { token, options } = unwrap(await api.POST('/api/v1/auth/passkeys/register/options'))
      const credential = await createPasskey(options)
      return unwrap(
        await api.POST('/api/v1/auth/passkeys/register', { body: { token, name, credential } }),
      )
    },
    onSuccess: (result) => onAdded(result.recoveryCodes),
  })
  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('mfa.security.passkeys.addTitle')}</DialogTitle>
          <DialogDescription>{t('mfa.security.passkeys.description')}</DialogDescription>
        </DialogHeader>
        <form
          id="add-passkey"
          className="grid gap-3"
          onSubmit={(e) => {
            e.preventDefault()
            add.mutate(formText(new FormData(e.currentTarget), 'name'))
          }}
        >
          {add.error instanceof PasskeyCancelled ? (
            <FormNotice>{t('mfa.security.passkeys.cancelled')}</FormNotice>
          ) : (
            <FormError error={add.error} />
          )}
          <Field
            label={t('mfa.security.passkeys.name')}
            name="name"
            placeholder={t('mfa.security.passkeys.namePlaceholder')}
            defaultValue={t('mfa.security.passkeys.defaultName')}
            maxLength={100}
            required
          />
        </form>
        <DialogFooter>
          <Button type="submit" form="add-passkey" disabled={add.isPending}>
            {add.isPending ? t('auth.working') : t('mfa.security.passkeys.create')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function RenamePasskeyDialog({
  passkey,
  onClose,
  onRenamed,
}: {
  passkey: Passkey
  onClose: () => void
  onRenamed: () => Promise<void>
}) {
  const { t } = useTranslation()
  const rename = useMutation({
    mutationFn: async (name: string) => {
      expectOk(
        await api.PATCH('/api/v1/auth/passkeys/{passkeyId}', {
          params: { path: { passkeyId: passkey.id } },
          body: { name },
        }),
      )
    },
    onSuccess: onRenamed,
  })
  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('mfa.security.passkeys.renameTitle')}</DialogTitle>
          <DialogDescription>{passkey.name}</DialogDescription>
        </DialogHeader>
        <form
          id="rename-passkey"
          className="grid gap-3"
          onSubmit={(e) => {
            e.preventDefault()
            rename.mutate(formText(new FormData(e.currentTarget), 'name'))
          }}
        >
          <FormError error={rename.error} />
          <Field
            label={t('mfa.security.passkeys.name')}
            name="name"
            defaultValue={passkey.name}
            maxLength={100}
            required
          />
        </form>
        <DialogFooter>
          <Button type="submit" form="rename-passkey" disabled={rename.isPending}>
            {rename.isPending ? t('auth.working') : t('mfa.security.passkeys.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function RecoveryCard({ status, guard, onCodes, onChanged }: CardProps) {
  const { t } = useTranslation()
  const failed = useFailureToast()
  const hasFactor = status.totpEnabled || status.passkeyCount > 0
  const regenerate = useMutation({
    mutationFn: () => guard(async () => unwrap(await api.POST('/api/v1/auth/mfa/recovery-codes'))),
    onSuccess: async (result) => {
      onCodes(result.recoveryCodes)
      await onChanged()
    },
    onError: failed,
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <ShieldCheck aria-hidden="true" className="size-4" />
          <h2>{t('mfa.security.recovery.title')}</h2>
        </CardTitle>
        <CardDescription>{t('mfa.security.recovery.description')}</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-3">
        {hasFactor ? (
          <>
            <p className="text-sm">
              {t('mfa.security.recovery.remaining', { count: status.recoveryCodesRemaining })}
            </p>
            <p className="text-xs text-muted-foreground">
              {t('mfa.security.recovery.regenerateNote')}
            </p>
            <div>
              <Button
                variant="outline"
                disabled={regenerate.isPending}
                onClick={() => {
                  regenerate.mutate()
                }}
              >
                {t('mfa.security.recovery.regenerate')}
              </Button>
            </div>
          </>
        ) : (
          <p className="text-sm text-muted-foreground">{t('mfa.security.recovery.none')}</p>
        )}
      </CardContent>
    </Card>
  )
}
