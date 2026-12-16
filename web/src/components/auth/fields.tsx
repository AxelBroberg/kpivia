// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Eye, EyeOff } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

import { useErrorMessage } from './hooks'

interface FieldProps extends React.ComponentProps<typeof Input> {
  label: string
  hint?: string
}

/** Labelled input with an optional hint linked through aria-describedby. */
export function Field({ label, hint, id, ...props }: FieldProps) {
  const auto = useId()
  const inputId = id ?? auto
  const hintId = `${inputId}-hint`
  return (
    <div className="grid gap-2">
      <Label htmlFor={inputId}>{label}</Label>
      <Input id={inputId} aria-describedby={hint ? hintId : undefined} {...props} />
      {hint && (
        <p id={hintId} className="text-xs text-muted-foreground">
          {hint}
        </p>
      )}
    </div>
  )
}

/** Password input with a show/hide toggle. */
export function PasswordField({ label, hint, id, ...props }: FieldProps) {
  const { t } = useTranslation()
  const auto = useId()
  const inputId = id ?? auto
  const hintId = `${inputId}-hint`
  const [visible, setVisible] = useState(false)
  return (
    <div className="grid gap-2">
      <Label htmlFor={inputId}>{label}</Label>
      <div className="relative">
        <Input
          id={inputId}
          type={visible ? 'text' : 'password'}
          aria-describedby={hint ? hintId : undefined}
          className="pr-10"
          {...props}
        />
        <Button
          type="button"
          variant="ghost"
          size="icon-sm"
          className="absolute top-0.5 right-0.5"
          aria-label={visible ? t('auth.hidePassword') : t('auth.showPassword')}
          aria-pressed={visible}
          aria-controls={inputId}
          onClick={() => {
            setVisible((v) => !v)
          }}
        >
          {visible ? <EyeOff aria-hidden="true" /> : <Eye aria-hidden="true" />}
        </Button>
      </div>
      {hint && (
        <p id={hintId} className="text-xs text-muted-foreground">
          {hint}
        </p>
      )}
    </div>
  )
}

/** Form-level error, announced to screen readers. */
export function FormError({ error }: { error: unknown }) {
  const message = useErrorMessage()
  if (!error) return null
  return (
    <p role="alert" className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">
      {message(error)}
    </p>
  )
}

/** Form-level success or info message. */
export function FormNotice({ children }: { children: React.ReactNode }) {
  return (
    <p role="status" className="rounded-md bg-brand-subtle px-3 py-2 text-sm text-foreground">
      {children}
    </p>
  )
}
