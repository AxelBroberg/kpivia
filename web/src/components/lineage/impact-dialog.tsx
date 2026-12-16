// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useTranslation } from 'react-i18next'

import type { LineagePreview } from '@/api/lineage'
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

interface ImpactDialogProps {
  preview: LineagePreview | null
  saving: boolean
  onCancel: () => void
  onConfirm: () => void
}

/**
 * Shown before saving a model change that would affect other content: what
 * changes, what depends on it and who owns it. Saving is not possible when
 * the instance blocks breaking changes to certified models.
 */
export function ImpactDialog({ preview, saving, onCancel, onConfirm }: ImpactDialogProps) {
  const { t } = useTranslation()
  return (
    <Dialog
      open={preview !== null}
      onOpenChange={(open) => {
        if (!open) onCancel()
      }}
    >
      <DialogContent className="max-h-[85dvh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t('lineage.preview.title')}</DialogTitle>
          <DialogDescription>
            {preview?.blocked ? t('lineage.preview.blocked') : t('lineage.preview.description')}
          </DialogDescription>
        </DialogHeader>
        {preview && (
          <div className="space-y-4 text-sm">
            <section>
              <h3 className="mb-1 font-semibold">{t('lineage.preview.changes')}</h3>
              <ul className="space-y-0.5">
                {preview.changes.map((c) => (
                  <li key={c.node}>
                    <span className="text-muted-foreground">{t(`lineage.kinds.${c.kind}`)}</span>{' '}
                    <span className="font-medium">{c.name}</span>:{' '}
                    {t(`lineage.preview.change.${c.change}`)}
                  </li>
                ))}
              </ul>
            </section>
            <section>
              <h3 className="mb-1 font-semibold">
                {t('lineage.preview.affected', { count: preview.affected.length })}
              </h3>
              <ul className="space-y-1">
                {preview.affected.map((a) => (
                  <li key={a.node.id} className="flex flex-wrap items-center gap-x-2">
                    <span className="text-muted-foreground">
                      {t(`lineage.kinds.${a.node.kind}`)}
                    </span>
                    <span className="font-medium">{a.node.name}</span>
                    {a.node.owner && (
                      <span className="text-muted-foreground">
                        {t('lineage.preview.owner', { name: a.node.owner })}
                      </span>
                    )}
                    {a.confidence === 'best_effort' && (
                      <Badge variant="warning">
                        {t('lineage.bestEffort', { percent: Math.round(a.score * 100) })}
                      </Badge>
                    )}
                  </li>
                ))}
              </ul>
            </section>
            <p className="text-xs text-muted-foreground">{t('lineage.preview.visibleOnly')}</p>
          </div>
        )}
        <DialogFooter>
          <Button variant="outline" onClick={onCancel}>
            {t('lineage.preview.cancel')}
          </Button>
          <Button disabled={saving || preview?.blocked === true} onClick={onConfirm}>
            {t('lineage.preview.saveAnyway')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
