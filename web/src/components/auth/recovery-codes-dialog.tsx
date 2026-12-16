// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Check, Copy, Download } from 'lucide-react'
import { useState } from 'react'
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

/** Shows freshly generated recovery codes once, with copy and download. */
export function RecoveryCodesDialog({
  codes,
  onClose,
}: {
  codes: string[] | undefined
  onClose: () => void
}) {
  const { t } = useTranslation()
  const [copied, setCopied] = useState(false)
  const text = codes?.join('\n') ?? ''

  const download = () => {
    const url = URL.createObjectURL(
      new Blob([`${t('mfa.codes.fileHeader')}\n\n${text}\n`], { type: 'text/plain' }),
    )
    const link = document.createElement('a')
    link.href = url
    link.download = t('mfa.codes.fileName')
    link.click()
    URL.revokeObjectURL(url)
  }

  return (
    // Dismissing is possible only through the explicit button, so the codes
    // cannot vanish by a stray click.
    <Dialog open={codes !== undefined}>
      <DialogContent
        showCloseButton={false}
        onInteractOutside={(e) => {
          e.preventDefault()
        }}
        onEscapeKeyDown={(e) => {
          e.preventDefault()
        }}
      >
        <DialogHeader>
          <DialogTitle>{t('mfa.codes.title')}</DialogTitle>
          <DialogDescription>{t('mfa.codes.description')}</DialogDescription>
        </DialogHeader>
        <ul className="grid grid-cols-2 gap-2 rounded-md border bg-muted/40 p-3 font-mono text-sm">
          {codes?.map((c) => (
            <li key={c}>{c}</li>
          ))}
        </ul>
        <div className="flex gap-2">
          <Button
            variant="outline"
            onClick={() => {
              void navigator.clipboard.writeText(text).then(() => {
                setCopied(true)
              })
            }}
          >
            {copied ? <Check aria-hidden="true" /> : <Copy aria-hidden="true" />}
            {copied ? t('mfa.codes.copied') : t('mfa.codes.copy')}
          </Button>
          <Button variant="outline" onClick={download}>
            <Download aria-hidden="true" />
            {t('mfa.codes.download')}
          </Button>
        </div>
        <DialogFooter>
          <Button
            onClick={() => {
              setCopied(false)
              onClose()
            }}
          >
            {t('mfa.codes.saved')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
