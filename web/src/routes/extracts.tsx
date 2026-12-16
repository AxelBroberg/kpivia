// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { HardDrive, Pause, Pencil, Play, Plus, RefreshCw, Trash2, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { ApiError } from '@/api/client'
import { type DataSource, dataSourcesQueryOptions } from '@/api/datasources'
import {
  cancelExtractRefresh,
  createExtract,
  deleteExtract,
  type Extract,
  type ExtractInput,
  extractKeys,
  type ExtractSettings,
  extractSettingsQueryOptions,
  extractsQueryOptions,
  formatBytes,
  refreshExtract,
  setExtractPaused,
  updateExtract,
} from '@/api/extracts'
import { modelsQueryOptions } from '@/api/semantic'
import { FormError } from '@/components/auth/fields'
import { ExtractForm } from '@/components/extracts/extract-form'
import { EmptyState, PageHeader } from '@/components/shell/page'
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
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { formatDateTime, formatRelative } from '@/lib/format-time'

export const Route = createFileRoute('/extracts')({
  component: ExtractsPage,
})

const statusVariant = {
  idle: 'success',
  queued: 'info',
  refreshing: 'info',
  failed: 'destructive',
} as const

/**
 * Turns a failed extract call into a friendly message: 409 is a stale version
 * (or a refresh that is already queued), 422 carries the server's message.
 */
function useExtractError() {
  const { t } = useTranslation()
  return (error: unknown, conflictKey: 'extracts.errors.stale' | 'extracts.errors.busy') => {
    if (error instanceof ApiError) {
      if (error.status === 409) return t(conflictKey)
      if (error.status === 422) return t('extracts.errors.invalid', { message: error.message })
      if (error.status === 403) return t('extracts.errors.forbidden')
    }
    return undefined
  }
}

function ExtractsPage() {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const extractsQuery = useQuery(extractsQueryOptions)
  const settings = useQuery(extractSettingsQueryOptions)
  const dataSources = useQuery(dataSourcesQueryOptions)
  const models = useQuery(modelsQueryOptions)
  // The API does not list the caller's permissions, so manage actions are
  // shown until the server answers one with 403 (extracts.manage missing).
  const [manageDenied, setManageDenied] = useState(false)
  const [editing, setEditing] = useState<Extract | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Extract | null>(null)
  const message = useExtractError()

  const forbidden = extractsQuery.error instanceof ApiError && extractsQuery.error.status === 403
  const storageOff = settings.data?.enabled === false
  const canManage = !manageDenied && !forbidden

  const onActionError = (error: unknown) => {
    if (error instanceof ApiError && error.status === 403) setManageDenied(true)
    toast.error(message(error, 'extracts.errors.busy') ?? t('extracts.errors.generic'))
  }

  const refresh = useMutation({
    mutationFn: async (e: Extract) => refreshExtract(e.id),
    onSuccess: async (e) => {
      toast.success(t('extracts.refreshQueued', { name: e.name }))
      await queryClient.invalidateQueries({ queryKey: extractKeys.list() })
    },
    onError: onActionError,
  })
  const cancel = useMutation({
    mutationFn: async (e: Extract) => cancelExtractRefresh(e.id),
    onSuccess: async (e) => {
      toast.success(t('extracts.cancelRequested', { name: e.name }))
      await queryClient.invalidateQueries({ queryKey: extractKeys.list() })
    },
    onError: async (error) => {
      if (error instanceof ApiError && error.status === 409) {
        toast.error(t('extracts.errors.notRunning'))
        await queryClient.invalidateQueries({ queryKey: extractKeys.list() })
        return
      }
      onActionError(error)
    },
  })
  const pause = useMutation({
    mutationFn: async (e: Extract) => setExtractPaused(e.id, e.enabled),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: extractKeys.list() })
    },
    onError: onActionError,
  })

  const add = canManage ? (
    <Button
      onClick={() => {
        setEditing('new')
      }}
      disabled={storageOff || !dataSources.data}
    >
      <Plus aria-hidden="true" />
      {t('extracts.add')}
    </Button>
  ) : undefined

  return (
    <>
      <PageHeader
        title={t('extracts.title')}
        description={t('extracts.description')}
        actions={forbidden ? undefined : add}
      />
      {settings.data && <StorageNotice settings={settings.data} />}
      {extractsQuery.data && extractsQuery.data.length > 0 && (
        <p role="status" className="text-sm text-muted-foreground">
          {t('extracts.summary', {
            count: extractsQuery.data.length,
            failing: extractsQuery.data.filter((e) => e.status === 'failed').length,
          })}
        </p>
      )}
      {extractsQuery.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : extractsQuery.isError ? (
        forbidden ? (
          <EmptyState icon={HardDrive} title={t('extracts.title')}>
            {t('extracts.forbidden')}
          </EmptyState>
        ) : (
          <FormError error={extractsQuery.error} />
        )
      ) : extractsQuery.data.length === 0 ? (
        <EmptyState icon={HardDrive} title={t('extracts.emptyTitle')} action={add}>
          {t('extracts.emptyBody')}
        </EmptyState>
      ) : (
        <ExtractsTable
          extracts={extractsQuery.data}
          dataSources={dataSources.data ?? []}
          canManage={canManage}
          storageOff={storageOff}
          onEdit={setEditing}
          onDelete={setDeleting}
          onRefresh={(e) => {
            refresh.mutate(e)
          }}
          onCancel={(e) => {
            cancel.mutate(e)
          }}
          onTogglePause={(e) => {
            pause.mutate(e)
          }}
        />
      )}
      {canManage && dataSources.data && (
        <EditDialog
          // Remount for each extract so the form shows its stored values.
          key={editing === null ? 'closed' : editing === 'new' ? 'new' : editing.id}
          target={editing}
          onClose={() => {
            setEditing(null)
          }}
          dataSources={dataSources.data}
          models={models.data ?? []}
          onDenied={() => {
            setManageDenied(true)
          }}
        />
      )}
      <DeleteDialog
        extract={deleting}
        onClose={() => {
          setDeleting(null)
        }}
        onDenied={() => {
          setManageDenied(true)
        }}
      />
    </>
  )
}

function StorageNotice({ settings }: { settings: ExtractSettings }) {
  const { t, i18n } = useTranslation()
  if (!settings.enabled) {
    return (
      <p role="status" className="mb-6 rounded-md bg-warning/10 px-3 py-2 text-sm text-warning">
        {t('extracts.storageOff')}
      </p>
    )
  }
  if (settings.quotaBytes <= 0) return null
  const pct = Math.min(100, Math.round((settings.usedBytes / settings.quotaBytes) * 100))
  return (
    <p className="mb-6 text-sm text-muted-foreground">
      {t('extracts.quota', {
        used: formatBytes(settings.usedBytes, i18n.language),
        quota: formatBytes(settings.quotaBytes, i18n.language),
        percent: pct,
      })}
    </p>
  )
}

function sourceLabel(e: Extract, modelNames: Map<string, string>): string {
  if (e.sourceKind === 'model') return e.modelId ? (modelNames.get(e.modelId) ?? e.modelId) : ''
  return [e.sourceSchema, e.sourceTable].filter(Boolean).join('.')
}

interface TableProps {
  extracts: Extract[]
  dataSources: DataSource[]
  canManage: boolean
  storageOff: boolean
  onEdit: (e: Extract) => void
  onDelete: (e: Extract) => void
  onRefresh: (e: Extract) => void
  onCancel: (e: Extract) => void
  onTogglePause: (e: Extract) => void
}

function ExtractsTable({
  extracts,
  dataSources,
  canManage,
  storageOff,
  onEdit,
  onDelete,
  onRefresh,
  onCancel,
  onTogglePause,
}: TableProps) {
  const { t, i18n } = useTranslation()
  const models = useQuery(modelsQueryOptions)
  const modelNames = new Map(models.data?.map((m) => [m.id, m.model.label ?? m.model.name]))
  const sourceName = (id: string) => dataSources.find((d) => d.id === id)?.name ?? id
  return (
    <div className="rounded-xl border bg-card">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('extracts.form.name')}</TableHead>
            <TableHead>{t('extracts.columns.source')}</TableHead>
            <TableHead>{t('extracts.columns.status')}</TableHead>
            <TableHead>{t('extracts.columns.data')}</TableHead>
            <TableHead className="hidden lg:table-cell">{t('extracts.columns.schedule')}</TableHead>
            {canManage && (
              <TableHead>
                <span className="sr-only">{t('extracts.columns.actions')}</span>
              </TableHead>
            )}
          </TableRow>
        </TableHeader>
        <TableBody>
          {extracts.map((e) => (
            <TableRow key={e.id}>
              <TableCell className="font-medium">
                {e.name}
                {!e.enabled && (
                  <Badge variant="outline" className="ml-2">
                    {t('extracts.paused')}
                  </Badge>
                )}
              </TableCell>
              <TableCell>
                <span className="font-mono text-xs">{sourceLabel(e, modelNames)}</span>
                <p className="text-xs text-muted-foreground">{sourceName(e.dataSourceId)}</p>
              </TableCell>
              <TableCell>
                <Badge variant={statusVariant[e.status]}>{t(`extracts.status.${e.status}`)}</Badge>
                {e.status === 'refreshing' && (
                  <span className="ml-2 text-xs text-muted-foreground">
                    {t('extracts.loadingRows', {
                      formatted: new Intl.NumberFormat(defaultLocale()).format(e.progressRows),
                    })}
                  </span>
                )}
                {e.status === 'failed' && e.lastError && (
                  <p className="mt-1 max-w-56 text-xs text-destructive">{e.lastError}</p>
                )}
                {e.status === 'failed' && e.consecutiveFailures > 1 && (
                  <p className="mt-1 max-w-56 text-xs text-muted-foreground">
                    {t('extracts.failedInARow', { count: e.consecutiveFailures })}
                  </p>
                )}
              </TableCell>
              <TableCell className="text-sm">
                {e.serving ? (
                  <>
                    <p>
                      {t('extracts.dataAsOf', {
                        when: formatDateTime(e.serving.refreshedAt, i18n.language),
                      })}
                    </p>
                    <p className="text-xs text-muted-foreground">
                      {t('extracts.rows', {
                        formatted: new Intl.NumberFormat(defaultLocale()).format(
                          e.serving.rowCount,
                        ),
                      })}
                      {' · '}
                      {formatBytes(e.storedBytes, i18n.language)}
                    </p>
                  </>
                ) : (
                  <>
                    <p>{t('extracts.neverRefreshed')}</p>
                    <p className="text-xs text-muted-foreground">
                      {formatBytes(e.storedBytes, i18n.language)}
                    </p>
                  </>
                )}
              </TableCell>
              <TableCell className="hidden text-xs text-muted-foreground lg:table-cell">
                <p>
                  {t('extracts.lastRefresh')}:{' '}
                  {e.lastRefreshAt ? formatRelative(e.lastRefreshAt, i18n.language) : '-'}
                </p>
                <p>
                  {t('extracts.nextRefresh')}:{' '}
                  {e.enabled && e.nextRefreshAt
                    ? formatRelative(e.nextRefreshAt, i18n.language)
                    : '-'}
                </p>
              </TableCell>
              {canManage && (
                <TableCell>
                  <div className="flex justify-end gap-1">
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t('extracts.edit', { name: e.name })}
                      onClick={() => {
                        onEdit(e)
                      }}
                    >
                      <Pencil aria-hidden="true" />
                    </Button>
                    {e.status === 'refreshing' && (
                      <Button
                        variant="ghost"
                        size={e.cancelRequested ? 'sm' : 'icon-sm'}
                        aria-label={t('extracts.cancelRefresh', { name: e.name })}
                        disabled={e.cancelRequested}
                        onClick={() => {
                          onCancel(e)
                        }}
                      >
                        {e.cancelRequested ? t('extracts.cancelling') : <X aria-hidden="true" />}
                      </Button>
                    )}
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t('extracts.refreshNow', { name: e.name })}
                      disabled={storageOff}
                      onClick={() => {
                        onRefresh(e)
                      }}
                    >
                      <RefreshCw aria-hidden="true" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t(e.enabled ? 'extracts.pause' : 'extracts.resume', {
                        name: e.name,
                      })}
                      onClick={() => {
                        onTogglePause(e)
                      }}
                    >
                      {e.enabled ? <Pause aria-hidden="true" /> : <Play aria-hidden="true" />}
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t('extracts.delete', { name: e.name })}
                      onClick={() => {
                        onDelete(e)
                      }}
                    >
                      <Trash2 aria-hidden="true" />
                    </Button>
                  </div>
                </TableCell>
              )}
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

function EditDialog({
  target,
  onClose,
  dataSources,
  models,
  onDenied,
}: {
  target: Extract | 'new' | null
  onClose: () => void
  dataSources: DataSource[]
  models: React.ComponentProps<typeof ExtractForm>['models']
  onDenied: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const message = useExtractError()
  const extract = target === 'new' || target === null ? undefined : target
  const save = useMutation({
    mutationFn: async (input: ExtractInput) =>
      extract ? updateExtract(extract.id, input) : createExtract(input),
    onSuccess: async (saved) => {
      onClose()
      toast.success(t(extract ? 'extracts.saved' : 'extracts.created', { name: saved.name }))
      await queryClient.invalidateQueries({ queryKey: extractKeys.list() })
    },
    onError: async (error) => {
      if (error instanceof ApiError && error.status === 403) onDenied()
      // A stale version means someone else saved: reload so Edit shows theirs.
      if (error instanceof ApiError && error.status === 409) {
        await queryClient.invalidateQueries({ queryKey: extractKeys.list() })
      }
    },
  })
  const text = save.error ? message(save.error, 'extracts.errors.stale') : undefined
  return (
    <Dialog
      open={target !== null}
      onOpenChange={(o) => {
        if (!o) {
          save.reset()
          onClose()
        }
      }}
    >
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>{extract ? t('extracts.editTitle') : t('extracts.addTitle')}</DialogTitle>
          <DialogDescription>{t('extracts.addDescription')}</DialogDescription>
        </DialogHeader>
        {target !== null && (
          <ExtractForm
            id="extract-form"
            extract={extract}
            dataSources={dataSources}
            models={models}
            error={text ? new Error(text) : save.error}
            onSubmit={(input) => {
              save.mutate(input)
            }}
          />
        )}
        <DialogFooter>
          <Button type="submit" form="extract-form" disabled={save.isPending}>
            {save.isPending ? t('auth.working') : t(extract ? 'extracts.save' : 'extracts.create')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function DeleteDialog({
  extract,
  onClose,
  onDenied,
}: {
  extract: Extract | null
  onClose: () => void
  onDenied: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const message = useExtractError()
  const remove = useMutation({
    mutationFn: async (e: Extract) => {
      await deleteExtract(e.id)
      return e
    },
    onSuccess: async (e) => {
      onClose()
      toast.success(t('extracts.deleted', { name: e.name }))
      await queryClient.invalidateQueries({ queryKey: extractKeys.list() })
    },
    onError: (error) => {
      if (error instanceof ApiError && error.status === 403) onDenied()
    },
  })
  const text = remove.error ? message(remove.error, 'extracts.errors.busy') : undefined
  return (
    <Dialog
      open={extract !== null}
      onOpenChange={(o) => {
        if (!o) {
          remove.reset()
          onClose()
        }
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('extracts.deleteTitle', { name: extract?.name ?? '' })}</DialogTitle>
          <DialogDescription>{t('extracts.deleteDescription')}</DialogDescription>
        </DialogHeader>
        <FormError error={text ? new Error(text) : remove.error} />
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t('extracts.cancel')}
          </Button>
          <Button
            variant="destructive"
            disabled={remove.isPending}
            onClick={() => {
              if (extract) remove.mutate(extract)
            }}
          >
            {t('extracts.deleteConfirm')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
