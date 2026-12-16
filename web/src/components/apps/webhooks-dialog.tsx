// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { appWebhooksOptions, clearWebhookSecret, rotateWebhookSecret } from '@/api/apps'
import { useErrorMessage } from '@/components/auth/hooks'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'

/** Signing secrets of an app's webhooks: shown once when created. */
export function WebhooksDialog({ appId, onClose }: { appId: string; onClose: () => void }) {
  const { t } = useTranslation()
  const message = useErrorMessage()
  const qc = useQueryClient()
  const hooks = useQuery(appWebhooksOptions(appId))
  const [shown, setShown] = useState<{ id: string; secret: string }>()
  const refresh = async () => {
    await qc.invalidateQueries({ queryKey: ['data-app', appId, 'webhooks'] })
  }
  const rotate = useMutation({
    mutationFn: (id: string) => rotateWebhookSecret(appId, id),
    onSuccess: async (secret, id) => {
      setShown({ id, secret })
      await refresh()
    },
  })
  const clear = useMutation({
    mutationFn: (id: string) => clearWebhookSecret(appId, id),
    onSuccess: async () => {
      setShown(undefined)
      await refresh()
    },
  })
  const error = rotate.error ?? clear.error ?? (hooks.isError ? hooks.error : null)

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('apps.webhooks')}</DialogTitle>
          <DialogDescription>{t('apps.webhooksHelp')}</DialogDescription>
        </DialogHeader>
        {hooks.isPending ? (
          <Skeleton className="h-16 w-full" />
        ) : hooks.data?.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('apps.noWebhooks')}</p>
        ) : (
          <ul className="grid gap-3">
            {hooks.data?.map((h) => (
              <li key={h.id} className="grid gap-2 rounded-md border p-3">
                <div className="flex items-center gap-2">
                  <span className="min-w-0 flex-1 truncate font-medium">{h.name}</span>
                  <Badge variant={h.signed ? 'secondary' : 'outline'}>
                    {t(h.signed ? 'apps.signed' : 'apps.unsigned')}
                  </Badge>
                </div>
                <div className="flex gap-2">
                  <Button
                    size="sm"
                    variant="outline"
                    disabled={rotate.isPending}
                    aria-label={`${t(h.signed ? 'apps.rotateSecret' : 'apps.createSecret')} ${h.name}`}
                    onClick={() => {
                      rotate.mutate(h.id)
                    }}
                  >
                    {t(h.signed ? 'apps.rotateSecret' : 'apps.createSecret')}
                  </Button>
                  {h.signed && (
                    <Button
                      size="sm"
                      variant="outline"
                      disabled={clear.isPending}
                      aria-label={`${t('apps.removeSecret')} ${h.name}`}
                      onClick={() => {
                        clear.mutate(h.id)
                      }}
                    >
                      {t('apps.removeSecret')}
                    </Button>
                  )}
                </div>
                {shown?.id === h.id && (
                  <div role="status" className="grid gap-1 text-sm">
                    <p>{t('apps.secretOnce')}</p>
                    <code className="rounded bg-muted p-2 text-xs break-all">{shown.secret}</code>
                  </div>
                )}
              </li>
            ))}
          </ul>
        )}
        {error && (
          <p role="alert" className="text-sm text-destructive">
            {message(error)}
          </p>
        )}
        <DialogFooter>
          <Button type="button" variant="outline" onClick={onClose}>
            {t('apps.close')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
