// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { ArrowLeft, Database, RefreshCw, Search, Trash2, Users } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, ApiError, expectOk, unwrap } from '@/api/client'
import {
  type CatalogColumn,
  type CatalogSync,
  type CatalogTable,
  catalogQueryOptions,
  type DataSource,
  type DataSourceInput,
  type DataSourceKind,
  dataSourceKeys,
  dataSourceKindsQueryOptions,
  dataSourceQueryOptions,
  UPLOADS_KIND,
} from '@/api/datasources'
import { myPermissionsQueryOptions } from '@/api/access'
import { FormError } from '@/components/auth/fields'
import { useErrorMessage } from '@/components/auth/hooks'
import { ExtractModeSelect } from '@/components/extracts/extract-mode'
import { SourceForm } from '@/components/datasources/source-form'
import { UploadsPanel } from '@/components/datasources/uploads-panel'
import { ShareDataSourceDialog } from '@/components/share/share-dialog'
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
import { Input } from '@/components/ui/input'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { formatDateTime, formatRelative } from '@/lib/format-time'

export const Route = createFileRoute('/data-sources_/$dataSourceId')({
  component: DataSourcePage,
})

function DataSourcePage() {
  const { t } = useTranslation()
  const { dataSourceId } = Route.useParams()
  const source = useQuery(dataSourceQueryOptions(dataSourceId))

  const back = (
    <Button variant="ghost" size="sm" asChild className="mb-2 -ml-2">
      <Link to="/data-sources">
        <ArrowLeft aria-hidden="true" />
        {t('dataSources.title')}
      </Link>
    </Button>
  )

  if (source.isPending) {
    return (
      <>
        {back}
        <Skeleton className="mb-8 h-10 w-64" />
        <Skeleton className="h-64 w-full" />
      </>
    )
  }
  if (source.isError) {
    const status = source.error instanceof ApiError ? source.error.status : 0
    return (
      <>
        {back}
        {status === 404 || status === 403 ? (
          <EmptyState
            icon={Database}
            title={status === 404 ? t('dataSources.notFound') : t('dataSources.title')}
          >
            {status === 403 ? t('dataSources.forbidden') : undefined}
          </EmptyState>
        ) : (
          <FormError error={source.error} />
        )}
      </>
    )
  }
  return (
    <>
      {back}
      <SourceDetail source={source.data} />
    </>
  )
}

function SourceDetail({ source }: { source: DataSource }) {
  const { t } = useTranslation()
  const kinds = useQuery(dataSourceKindsQueryOptions)
  const kind = kinds.data?.find((k) => k.kind === source.kind)
  const [deleteOpen, setDeleteOpen] = useState(false)
  const [shareOpen, setShareOpen] = useState(false)
  const permissions = useQuery(myPermissionsQueryOptions)
  const canShare = permissions.data?.some((p) => p === 'datasources.manage')
  const uploads = source.kind === UPLOADS_KIND

  return (
    <>
      <PageHeader
        title={source.name}
        description={source.description || kind?.displayName}
        actions={
          <>
            {canShare && (
              <Button
                variant="outline"
                onClick={() => {
                  setShareOpen(true)
                }}
              >
                <Users aria-hidden="true" />
                {t('dataSources.share')}
              </Button>
            )}
            <Button
              variant="outline"
              onClick={() => {
                setDeleteOpen(true)
              }}
            >
              <Trash2 aria-hidden="true" />
              {t('dataSources.delete')}
            </Button>
          </>
        }
      />
      <Tabs defaultValue={uploads ? 'files' : 'schema'}>
        <TabsList>
          {uploads && <TabsTrigger value="files">{t('dataSources.tabs.files')}</TabsTrigger>}
          <TabsTrigger value="schema">{t('dataSources.tabs.schema')}</TabsTrigger>
          <TabsTrigger value="settings">{t('dataSources.tabs.settings')}</TabsTrigger>
        </TabsList>
        {uploads && (
          <TabsContent value="files" className="mt-4">
            <UploadsPanel source={source} />
          </TabsContent>
        )}
        <TabsContent value="schema" className="mt-4">
          <SchemaPanel source={source} />
        </TabsContent>
        <TabsContent value="settings" className="mt-4">
          {kind ? <SettingsPanel source={source} kind={kind} /> : <Skeleton className="h-64" />}
          <ExtractModeSelect dataSourceId={source.id} />
        </TabsContent>
      </Tabs>
      {shareOpen && (
        <ShareDataSourceDialog
          dataSourceId={source.id}
          uploads={uploads}
          onClose={() => {
            setShareOpen(false)
          }}
        />
      )}
      <DeleteDialog source={source} open={deleteOpen} onOpenChange={setDeleteOpen} />
    </>
  )
}

function SettingsPanel({ source, kind }: { source: DataSource; kind: DataSourceKind }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: async (input: DataSourceInput) =>
      unwrap(
        await api.PUT('/api/v1/datasources/{dataSourceId}', {
          params: { path: { dataSourceId: source.id } },
          body: { ...input, version: source.version },
        }),
      ),
    onSuccess: async (src) => {
      queryClient.setQueryData(dataSourceKeys.detail(src.id), src)
      toast.success(t('dataSources.saved'))
      await queryClient.invalidateQueries({ queryKey: dataSourceKeys.list() })
      await queryClient.invalidateQueries({ queryKey: dataSourceKeys.catalog(src.id) })
    },
  })
  return (
    <div className="max-w-2xl rounded-xl border bg-card p-6">
      <SourceForm
        // Remount after a save so the form shows the stored values.
        key={source.version}
        id="edit-source-form"
        kind={kind}
        source={source}
        error={save.error}
        onSubmit={(input) => {
          save.mutate(input)
        }}
      />
      <div className="mt-6 flex justify-end">
        <Button type="submit" form="edit-source-form" disabled={save.isPending}>
          {save.isPending ? t('auth.working') : t('dataSources.save')}
        </Button>
      </div>
    </div>
  )
}

function SyncStatus({ sync }: { sync?: CatalogSync }) {
  const { t, i18n } = useTranslation()
  if (!sync) return <Badge variant="outline">{t('dataSources.sync.never')}</Badge>
  const variant = {
    queued: 'info',
    running: 'info',
    succeeded: 'success',
    failed: 'destructive',
  } as const
  const when = sync.finishedAt ?? sync.startedAt ?? sync.requestedAt
  return (
    <div className="flex flex-wrap items-center gap-2 text-sm text-muted-foreground">
      <Badge variant={variant[sync.status]}>{t(`dataSources.sync.${sync.status}`)}</Badge>
      <span title={formatDateTime(when, i18n.language)}>{formatRelative(when, i18n.language)}</span>
      {sync.status === 'succeeded' && (
        <span>· {t('dataSources.sync.tables', { count: sync.tableCount })}</span>
      )}
    </div>
  )
}

function SchemaPanel({ source }: { source: DataSource }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const catalog = useQuery(catalogQueryOptions(source.id))
  const [filter, setFilter] = useState('')
  const sync = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST('/api/v1/datasources/{dataSourceId}/sync', {
          params: { path: { dataSourceId: source.id } },
        }),
      ),
    onSuccess: async () => {
      toast.success(t('dataSources.sync.requested'))
      await queryClient.invalidateQueries({ queryKey: dataSourceKeys.catalog(source.id) })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const permissions = useQuery(myPermissionsQueryOptions)
  const canReport = ['models.manage', 'content.create'].every((p) =>
    permissions.data?.some((granted) => granted === p),
  )

  if (catalog.isPending) return <Skeleton className="h-64 w-full" />
  if (catalog.isError) return <FormError error={catalog.error} />
  const { tables, sync: last } = catalog.data
  const needle = filter.trim().toLowerCase()
  const shown = needle
    ? tables.filter(
        (tb) =>
          `${tb.schema}.${tb.name}`.toLowerCase().includes(needle) ||
          tb.columns.some((c) => c.name.toLowerCase().includes(needle)),
      )
    : tables
  const busy = last?.status === 'queued' || last?.status === 'running'

  return (
    <div className="grid gap-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <SyncStatus sync={last} />
        <Button
          variant="outline"
          size="sm"
          disabled={sync.isPending || busy}
          onClick={() => {
            sync.mutate()
          }}
        >
          <RefreshCw aria-hidden="true" className={busy ? 'animate-spin' : undefined} />
          {t('dataSources.sync.now')}
        </Button>
      </div>
      {last?.status === 'failed' && last.error && (
        <p role="alert" className="text-sm text-destructive">
          {last.error}
        </p>
      )}
      {tables.length === 0 ? (
        <EmptyState icon={Database} title={t('dataSources.schema.empty')}>
          {t('dataSources.schema.emptyBody')}
        </EmptyState>
      ) : (
        <>
          <div className="relative max-w-sm">
            <Search
              aria-hidden="true"
              className="pointer-events-none absolute top-2.5 left-2.5 size-4 text-muted-foreground"
            />
            <Input
              type="search"
              aria-label={t('dataSources.schema.filter')}
              placeholder={t('dataSources.schema.filter')}
              className="pl-8"
              value={filter}
              onChange={(e) => {
                setFilter(e.target.value)
              }}
            />
          </div>
          <div className="grid gap-2">
            {shown.map((tb) => (
              <div key={tb.id} className="flex items-start gap-2">
                <TableEntry table={tb} open={needle !== '' && shown.length <= 5} />
                {canReport && (
                  <Button variant="outline" size="sm" asChild className="mt-1 shrink-0">
                    <Link
                      to="/documents/new"
                      search={{
                        fromSource: source.name,
                        table: tb.name,
                        schema: tb.schema || undefined,
                      }}
                      aria-label={t('dataSources.files.createReportFrom', { table: tb.name })}
                    >
                      {t('dataSources.files.createReport')}
                    </Link>
                  </Button>
                )}
              </div>
            ))}
            {shown.length === 0 && (
              <p className="text-sm text-muted-foreground">{t('dataSources.schema.noMatch')}</p>
            )}
          </div>
        </>
      )}
    </div>
  )
}

function TableEntry({ table, open }: { table: CatalogTable; open: boolean }) {
  const { t } = useTranslation()
  const name = table.schema ? `${table.schema}.${table.name}` : table.name
  return (
    <details className="group min-w-0 flex-1 rounded-lg border bg-card" open={open || undefined}>
      <summary className="flex cursor-pointer items-center gap-3 px-4 py-2.5 text-sm">
        <span className="font-mono font-medium">{name}</span>
        {table.kind !== 'table' && (
          <Badge variant="outline">{t(`dataSources.schema.kind.${table.kind}`)}</Badge>
        )}
        <span className="ml-auto text-xs text-muted-foreground">
          {t('dataSources.schema.columns', { count: table.columns.length })}
          {table.rowEstimate > 0 &&
            ` · ${t('dataSources.schema.rows', { count: table.rowEstimate })}`}
        </span>
      </summary>
      {table.comment && <p className="px-4 pb-2 text-xs text-muted-foreground">{table.comment}</p>}
      <div className="border-t">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('dataSources.schema.column')}</TableHead>
              <TableHead>{t('dataSources.schema.type')}</TableHead>
              <TableHead className="hidden sm:table-cell">
                {t('dataSources.schema.semanticType')}
              </TableHead>
              <TableHead>{t('dataSources.schema.pii')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {table.columns.map((c) => (
              <ColumnRow key={c.id} column={c} primary={table.primaryKey} />
            ))}
          </TableBody>
        </Table>
      </div>
    </details>
  )
}

function ColumnRow({ column: c, primary }: { column: CatalogColumn; primary: string[] }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const togglePII = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.PUT('/api/v1/catalog/columns/{columnId}', {
          params: { path: { columnId: c.id } },
          body: {
            semanticType: c.semanticType !== c.inferredSemanticType ? c.semanticType : null,
            pii: !c.pii,
          },
        }),
      ),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: [...dataSourceKeys.all, 'catalog'] })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  return (
    <TableRow>
      <TableCell className="font-mono text-xs">
        {c.name}
        {primary.includes(c.name) && (
          <Badge variant="secondary" className="ml-2">
            {t('dataSources.schema.primaryKey')}
          </Badge>
        )}
      </TableCell>
      <TableCell className="font-mono text-xs text-muted-foreground">
        {c.databaseType}
        {!c.nullable && ' not null'}
      </TableCell>
      <TableCell className="hidden text-xs sm:table-cell">{c.semanticType || '–'}</TableCell>
      <TableCell>
        <Button
          variant={c.pii ? 'secondary' : 'ghost'}
          size="sm"
          aria-pressed={c.pii}
          aria-label={t('dataSources.schema.piiToggle', { column: c.name })}
          disabled={togglePII.isPending}
          onClick={() => {
            togglePII.mutate()
          }}
        >
          {c.pii ? t('dataSources.schema.piiYes') : t('dataSources.schema.piiNo')}
        </Button>
      </TableCell>
    </TableRow>
  )
}

function DeleteDialog({
  source,
  open,
  onOpenChange,
}: {
  source: DataSource
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const remove = useMutation({
    mutationFn: async () => {
      expectOk(
        await api.DELETE('/api/v1/datasources/{dataSourceId}', {
          params: { path: { dataSourceId: source.id } },
        }),
      )
    },
    onSuccess: async () => {
      onOpenChange(false)
      toast.success(t('dataSources.deleted', { name: source.name }))
      queryClient.removeQueries({ queryKey: dataSourceKeys.detail(source.id) })
      await queryClient.invalidateQueries({ queryKey: dataSourceKeys.list() })
      await navigate({ to: '/data-sources' })
    },
  })
  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) remove.reset()
        onOpenChange(o)
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('dataSources.deleteTitle', { name: source.name })}</DialogTitle>
          <DialogDescription>{t('dataSources.deleteDescription')}</DialogDescription>
        </DialogHeader>
        <FormError error={remove.error} />
        <DialogFooter>
          <Button
            variant="outline"
            onClick={() => {
              onOpenChange(false)
            }}
          >
            {t('dataSources.cancel')}
          </Button>
          <Button
            variant="destructive"
            disabled={remove.isPending}
            onClick={() => {
              remove.mutate()
            }}
          >
            {remove.isPending ? t('auth.working') : t('dataSources.delete')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
