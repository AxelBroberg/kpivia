// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Check, Copy } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

/** A secret (link or token) shown once after it was created. */
export interface ShownSecret {
  title: string
  description: string
  /** The secret; absent when none could be created (the description says why). */
  url?: string
}

/** Shows a one-time secret with a copy button. */
export function SecretDialog({ link, onClose }: { link?: ShownSecret; onClose: () => void }) {
  const { t } = useTranslation()
  const [copied, setCopied] = useState(false)
  return (
    <Dialog
      open={link !== undefined}
      onOpenChange={(o) => {
        if (!o) {
          setCopied(false)
          onClose()
        }
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{link?.title}</DialogTitle>
          <DialogDescription>{link?.description}</DialogDescription>
        </DialogHeader>
        {link?.url && (
          <div className="grid gap-2">
            <Label htmlFor="shown-link" className="sr-only">
              {link.title}
            </Label>
            <div className="flex gap-2">
              <Input
                id="shown-link"
                readOnly
                value={link.url}
                onFocus={(e) => {
                  e.currentTarget.select()
                }}
                className="font-mono text-xs"
              />
              <Button
                variant="outline"
                onClick={() => {
                  void navigator.clipboard.writeText(link.url ?? '').then(() => {
                    setCopied(true)
                  })
                }}
              >
                {copied ? <Check aria-hidden="true" /> : <Copy aria-hidden="true" />}
                {copied ? t('users.copied') : t('users.copy')}
              </Button>
            </div>
            <p className="text-xs text-muted-foreground">{t('users.linkShownOnce')}</p>
          </div>
        )}
      </DialogContent>
    </Dialog>
  )
}
