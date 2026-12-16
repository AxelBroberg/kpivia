// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { dataSourcesQueryOptions } from '@/api/datasources'
import {
  type InputTable,
  inputPublicationOptions,
  publishInputTable,
  unpublishInputTable,
} from '@/api/inputs'
import { useErrorMessage } from '@/components/auth/hooks'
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
import { NativeSelect } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'

const NAME = /^[a-z][a-z0-9_]{0,62}$/

/** Publishes an input table to an uploads data source, or stops doing so. */
export function PublicationDialog({ table, onClose }: { table: InputTable; onClose: () => void }) {
  const { t } = useTranslation()
  const message = useErrorMessage()
  const qc = useQueryClient()
  const publication = useQuery(inputPublicationOptions(table.id))
  const sources = useQuery(dataSourcesQueryOptions)
  const uploads = (sources.data ?? []).filter((s) => s.kind === 'uploads')
  const [sourceId, setSourceId] = useState('')
  const [name, setName] = useState(table.slug)
  const done = async () => {
    await qc.invalidateQueries({ queryKey: ['input-table', table.id, 'publication'] })
  }
  const publish = useMutation({
    mutationFn: () => publishInputTable(table.id, sourceId, name),
    onSuccess: done,
  })
  const unpublish = useMutation({
    mutationFn: () => unpublishInputTable(table.id),
    onSuccess: done,
  })
  const current = publication.data
  const sourceName = (id: string) => sources.data?.find((s) => s.id === id)?.name ?? id

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('inputTables.publishTitle', { name: table.name })}</DialogTitle>
          <DialogDescription>{t('inputTables.publishHelp')}</DialogDescription>
        </DialogHeader>
        {publication.isPending ? (
          <Skeleton className="h-16 w-full" />
        ) : current ? (
          <div className="grid gap-2 text-sm">
            <p>
              {t('inputTables.publishedTo', {
                table: current.table,
                source: sourceName(current.sourceId),
              })}
            </p>
            <p className="text-muted-foreground">
              {current.error !== ''
                ? t('inputTables.refreshFailed', { error: current.error })
                : current.pending
                  ? t('inputTables.pending')
                  : current.publishedAt
                    ? t('inputTables.upToDate', {
                        date: new Intl.DateTimeFormat(defaultLocale(), {
                          dateStyle: 'medium',
                          timeStyle: 'short',
                        }).format(new Date(current.publishedAt)),
                      })
                    : ''}
            </p>
            {unpublish.isError && (
              <p role="alert" className="text-destructive">
                {message(unpublish.error)}
              </p>
            )}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={onClose}>
                {t('inputTables.close')}
              </Button>
              <Button
                type="button"
                variant="destructive"
                disabled={unpublish.isPending}
                onClick={() => {
                  unpublish.mutate()
                }}
              >
                {t('inputTables.unpublish')}
              </Button>
            </DialogFooter>
          </div>
        ) : (
          <form
            className="grid gap-3"
            onSubmit={(e) => {
              e.preventDefault()
              publish.mutate()
            }}
          >
            {uploads.length === 0 && (
              <p className="text-sm text-muted-foreground">{t('inputTables.noUploadSource')}</p>
            )}
            <label className="grid gap-1 text-sm">
              {t('inputTables.source')}
              <NativeSelect
                value={sourceId}
                onChange={(e) => {
                  setSourceId(e.target.value)
                }}
              >
                <option value="">{t('inputTables.chooseSource')}</option>
                {uploads.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.name}
                  </option>
                ))}
              </NativeSelect>
            </label>
            <label className="grid gap-1 text-sm">
              {t('inputTables.tableName')}
              <Input
                value={name}
                maxLength={63}
                onChange={(e) => {
                  setName(e.target.value)
                }}
              />
            </label>
            <p className="text-xs text-muted-foreground">{t('inputTables.leftOut')}</p>
            {publish.isError && (
              <p role="alert" className="text-sm text-destructive">
                {message(publish.error)}
              </p>
            )}
            <DialogFooter>
              <Button type="button" variant="outline" onClick={onClose}>
                {t('inputTables.close')}
              </Button>
              <Button
                type="submit"
                disabled={sourceId === '' || !NAME.test(name) || publish.isPending}
              >
                {t('inputTables.publish')}
              </Button>
            </DialogFooter>
          </form>
        )}
      </DialogContent>
    </Dialog>
  )
}
