// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { saveGroupAsDimension } from '@/api/grid'
import { ApiError } from '@/api/client'
import { modelsQueryOptions } from '@/api/semantic'
import type { GridBucketStep } from '@/grid/contract'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { dimensionNameFor } from '@/grid/dimension-name'

/** Saves a group (bucket step) as a dimension of the analysis's semantic model. */
export function SaveDimensionDialog({
  bucket,
  model,
  onClose,
}: {
  bucket: GridBucketStep
  model: string
  onClose: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const models = useQuery(modelsQueryOptions)
  const current = models.data?.find((m) => m.model.name === model)
  const [label, setLabel] = useState(bucket.name)
  const [name, setName] = useState(dimensionNameFor(bucket.name))
  const [error, setError] = useState<string | null>(null)

  const save = useMutation({
    mutationFn: () => {
      if (!current) throw new Error('model not loaded')
      return saveGroupAsDimension({
        model,
        version: current.version,
        bucket,
        dimension: { name, label: label || undefined },
      })
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['semantic'] })
      toast.success(t('grid.saveDimension.saved', { name }))
      onClose()
    },
    onError: (e) => {
      setError(
        e instanceof ApiError && e.problem?.detail
          ? e.problem.detail
          : t('grid.saveDimension.failed'),
      )
    },
  })

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('grid.saveDimension.title')}</DialogTitle>
          <DialogDescription>{t('grid.saveDimension.hint', { model })}</DialogDescription>
        </DialogHeader>
        <form
          className="space-y-3"
          onSubmit={(e) => {
            e.preventDefault()
            setError(null)
            save.mutate()
          }}
        >
          <div className="space-y-1">
            <Label htmlFor="dim-label">{t('grid.saveDimension.label')}</Label>
            <Input
              id="dim-label"
              value={label}
              onChange={(e) => {
                setLabel(e.target.value)
              }}
            />
          </div>
          <div className="space-y-1">
            <Label htmlFor="dim-name">{t('grid.saveDimension.name')}</Label>
            <Input
              id="dim-name"
              value={name}
              pattern="[a-z][a-z0-9_]*"
              required
              onChange={(e) => {
                setName(e.target.value)
              }}
              aria-describedby="dim-name-hint"
            />
            <p id="dim-name-hint" className="text-xs text-muted-foreground">
              {t('grid.saveDimension.nameHint')}
            </p>
          </div>
          {error && (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              {t('grid.saveDimension.cancel')}
            </Button>
            <Button type="submit" disabled={!current || !name || save.isPending}>
              {t('grid.saveDimension.save')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
