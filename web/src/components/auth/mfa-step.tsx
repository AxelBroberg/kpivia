// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation } from '@tanstack/react-query'
import { KeyRound } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Session } from '@/api/auth'
import { api, unwrap } from '@/api/client'
import type { MfaRequired } from '@/api/mfa'
import { Button } from '@/components/ui/button'
import { formText } from '@/lib/form'
import { getPasskey, PasskeyCancelled, webauthnSupported } from '@/lib/webauthn'

import { Field, FormError, FormNotice } from './fields'

type Method = MfaRequired['methods'][number]

/**
 * Second step of signing in: a code from an authenticator app, a recovery
 * code, or a passkey, whichever the account has.
 */
export function MfaStep({
  challenge,
  onSession,
  onCancel,
}: {
  challenge: MfaRequired
  onSession: (session: Session) => void
  onCancel: () => void
}) {
  const { t } = useTranslation()
  const passkeys = challenge.methods.includes('passkey') && webauthnSupported()
  const available = challenge.methods.filter((m) => m !== 'passkey' || passkeys)
  const [method, setMethod] = useState<Method>(available[0] ?? 'recovery')

  const verify = useMutation({
    mutationFn: async (body: {
      method: Method
      code?: string
      assertion?: Record<string, unknown>
    }) =>
      unwrap(
        await api.POST('/api/v1/auth/mfa/verify', {
          body: { challengeToken: challenge.challengeToken, ...body },
        }),
      ),
    onSuccess: onSession,
  })

  const withPasskey = useMutation({
    mutationFn: async () => {
      const options = unwrap(
        await api.POST('/api/v1/auth/mfa/passkey/options', {
          body: { challengeToken: challenge.challengeToken },
        }),
      )
      const assertion = await getPasskey(options)
      return unwrap(
        await api.POST('/api/v1/auth/mfa/verify', {
          body: { challengeToken: challenge.challengeToken, method: 'passkey', assertion },
        }),
      )
    },
    onSuccess: onSession,
  })

  const others = available.filter((m) => m !== method)
  const labels: Record<Method, string> = {
    totp: t('mfa.login.useTotp'),
    recovery: t('mfa.login.useRecovery'),
    passkey: t('mfa.login.usePasskey'),
  }
  const descriptions: Record<Method, string> = {
    totp: t('mfa.login.totpDescription'),
    recovery: t('mfa.login.recoveryDescription'),
    passkey: t('mfa.login.passkeyDescription'),
  }

  return (
    <div className="grid gap-4">
      <p className="text-sm text-muted-foreground">{descriptions[method]}</p>
      {method === 'passkey' ? (
        <div className="grid gap-4">
          {withPasskey.error instanceof PasskeyCancelled ? (
            <FormNotice>{t('mfa.login.cancelled')}</FormNotice>
          ) : (
            <FormError error={withPasskey.error} />
          )}
          <Button
            disabled={withPasskey.isPending}
            onClick={() => {
              withPasskey.mutate()
            }}
          >
            <KeyRound aria-hidden="true" />
            {withPasskey.isPending ? t('auth.working') : t('mfa.login.passkeyButton')}
          </Button>
        </div>
      ) : (
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            verify.mutate({ method, code: formText(new FormData(e.currentTarget), 'code') })
          }}
        >
          <FormError error={verify.error} />
          <Field
            key={method}
            label={method === 'totp' ? t('mfa.login.code') : t('mfa.login.recoveryCode')}
            name="code"
            inputMode={method === 'totp' ? 'numeric' : 'text'}
            autoComplete="one-time-code"
            autoCapitalize="characters"
            spellCheck={false}
            maxLength={32}
            // eslint-disable-next-line jsx-a11y/no-autofocus -- the only field of this step
            autoFocus
            required
          />
          <Button type="submit" disabled={verify.isPending}>
            {verify.isPending ? t('auth.working') : t('mfa.login.submit')}
          </Button>
        </form>
      )}
      <div className="grid gap-1">
        {others.map((m) => (
          <Button
            key={m}
            variant="link"
            className="justify-start px-0"
            onClick={() => {
              verify.reset()
              withPasskey.reset()
              setMethod(m)
            }}
          >
            {labels[m]}
          </Button>
        ))}
        <Button
          variant="link"
          className="justify-start px-0 text-muted-foreground"
          onClick={onCancel}
        >
          {t('mfa.login.startOver')}
        </Button>
      </div>
    </div>
  )
}
