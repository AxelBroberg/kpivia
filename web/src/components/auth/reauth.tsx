// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation } from '@tanstack/react-query'
import { useRef, useState } from 'react'

import { errorCode } from '@/api/auth'
import { api, unwrap } from '@/api/client'

import { ReauthDialog } from './reauth-dialog'

/** Thrown when the user closes the password prompt; callers should ignore it. */
export class ReauthCancelled extends Error {
  constructor() {
    super('re-authentication cancelled')
    this.name = 'ReauthCancelled'
  }
}

/**
 * Sensitive account operations answer 403 `reauth_required` when the password
 * was not confirmed recently. `guard(action)` runs the action and, on that
 * answer, asks for the password and retries once.
 */
export function useReauth() {
  const [open, setOpen] = useState(false)
  const pending = useRef<{ resolve: () => void; reject: (e: Error) => void }>(undefined)

  const confirm = useMutation({
    mutationFn: async (password: string) =>
      unwrap(await api.POST('/api/v1/auth/reauthenticate', { body: { password } })),
    onSuccess: () => {
      setOpen(false)
      pending.current?.resolve()
      pending.current = undefined
    },
  })

  const ask = () =>
    new Promise<void>((resolve, reject) => {
      pending.current = { resolve, reject }
      confirm.reset()
      setOpen(true)
    })

  async function guard<T>(action: () => Promise<T>): Promise<T> {
    try {
      return await action()
    } catch (error) {
      if (errorCode(error) !== 'reauth_required') throw error
      await ask()
      return action()
    }
  }

  const dialog = (
    <ReauthDialog
      open={open}
      pending={confirm.isPending}
      error={confirm.error}
      onSubmit={(password) => {
        confirm.mutate(password)
      }}
      onCancel={() => {
        setOpen(false)
        pending.current?.reject(new ReauthCancelled())
        pending.current = undefined
      }}
    />
  )
  return { guard, dialog }
}
