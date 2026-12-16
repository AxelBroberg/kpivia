// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { formText } from '@/lib/form'

import { FormError, PasswordField } from './fields'

/** Password prompt shown by useReauth. */
export function ReauthDialog({
  open,
  pending,
  error,
  onSubmit,
  onCancel,
}: {
  open: boolean
  pending: boolean
  error: unknown
  onSubmit: (password: string) => void
  onCancel: () => void
}) {
  const { t } = useTranslation()
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) onCancel()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('mfa.reauth.title')}</DialogTitle>
          <DialogDescription>{t('mfa.reauth.description')}</DialogDescription>
        </DialogHeader>
        <form
          id="reauth-form"
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            onSubmit(formText(new FormData(e.currentTarget), 'password'))
          }}
        >
          <FormError error={error} />
          <PasswordField
            label={t('auth.password')}
            name="password"
            autoComplete="current-password"
            required
          />
        </form>
        <DialogFooter>
          <Button type="submit" form="reauth-form" disabled={pending}>
            {pending ? t('auth.working') : t('mfa.reauth.submit')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
