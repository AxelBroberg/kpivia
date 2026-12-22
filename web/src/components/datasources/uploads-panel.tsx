// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Link } from '@tanstack/react-router'
import { Eye, FileUp, Trash2 } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, expectOk } from '@/api/client'
import {
  type DataSource,
  dataSourceKeys,
  previewUpload,
  type UploadPreview,
  type UploadRequest,
  uploadFile,
  uploadsQueryOptions,
} from '@/api/datasources'
import { myPermissionsQueryOptions } from '@/api/access'
import { Field, FormError } from '@/components/auth/fields'
import { useErrorMessage } from '@/components/auth/hooks'
import { SelectField } from '@/components/datasources/source-form'
import { EmptyState } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { tableNameFor } from '@/lib/table-name'
import { formatDateTime, formatRelative } from '@/lib/format-time'
import { formText } from '@/lib/form'

const ACCEPT = '.csv,.tsv,.txt,.xlsx,.parquet'

/** Lists the tables of an uploads source and loads new files into it. */
export function UploadsPanel({ source }: { source: DataSource }) {
  const { t, i18n } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const tables = useQuery(uploadsQueryOptions(source.id))
  const permissions = useQuery(myPermissionsQueryOptions)
  const canModel = permissions.data?.includes('models.manage') ?? false
  const canReport = canModel && (permissions.data?.includes('content.create') ?? false)

  const refresh = async () => {
    await queryClient.invalidateQueries({ queryKey: dataSourceKeys.uploads(source.id) })
    await queryClient.invalidateQueries({ queryKey: dataSourceKeys.catalog(source.id) })
  }
  const drop = useMutation({
    mutationFn: async (table: string) => {
      expectOk(
        await api.DELETE('/api/v1/datasources/{dataSourceId}/uploads/{table}', {
          params: { path: { dataSourceId: source.id, table } },
        }),
      )
    },
    onSuccess: async (_, table) => {
      toast.success(t('dataSources.files.dropped', { table }))
      await refresh()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  return (
    <div className="grid gap-6">
      <UploadForm sourceId={source.id} onUploaded={refresh} />
      {tables.isPending ? (
        <Skeleton className="h-32 w-full" />
      ) : tables.isError ? (
        <FormError error={tables.error} />
      ) : tables.data.length === 0 ? (
        <EmptyState icon={FileUp} title={t('dataSources.files.empty')}>
          {t('dataSources.files.emptyBody')}
        </EmptyState>
      ) : (
        <div className="rounded-xl border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('dataSources.files.table')}</TableHead>
                <TableHead className="hidden md:table-cell">
                  {t('dataSources.files.file')}
                </TableHead>
                <TableHead className="text-right">{t('dataSources.files.rows')}</TableHead>
                <TableHead className="hidden sm:table-cell">
                  {t('dataSources.files.updated')}
                </TableHead>
                <TableHead className="hidden lg:table-cell">
                  {t('dataSources.files.expires')}
                </TableHead>
                <TableHead>
                  <span className="sr-only">{t('dataSources.files.actions')}</span>
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {tables.data.map((tb) => (
                <TableRow key={tb.name}>
                  <TableCell className="font-mono text-xs font-medium">{tb.name}</TableCell>
                  <TableCell className="hidden max-w-60 truncate text-muted-foreground md:table-cell">
                    {tb.fileName}
                  </TableCell>
                  <TableCell className="text-right tabular-nums">
                    {tb.rowCount.toLocaleString(defaultLocale())}
                  </TableCell>
                  <TableCell
                    className="hidden text-muted-foreground sm:table-cell"
                    title={formatDateTime(tb.updatedAt, i18n.language)}
                  >
                    {formatRelative(tb.updatedAt, i18n.language)}
                  </TableCell>
                  <TableCell className="hidden text-muted-foreground lg:table-cell">
                    {tb.expiresAt
                      ? formatDateTime(tb.expiresAt, i18n.language)
                      : t('dataSources.files.keep')}
                  </TableCell>
                  <TableCell className="text-right whitespace-nowrap">
                    {canReport && (
                      <Button size="sm" asChild className="mr-2">
                        <Link
                          to="/documents/new"
                          search={{ fromSource: source.name, table: tb.name }}
                          aria-label={t('dataSources.files.createReportFrom', { table: tb.name })}
                        >
                          {t('dataSources.files.createReport')}
                        </Link>
                      </Button>
                    )}
                    {canModel && (
                      <Button variant="outline" size="sm" asChild className="mr-2">
                        <Link
                          to="/models/$modelId"
                          params={{ modelId: 'new' }}
                          search={{ source: source.name, table: tb.name }}
                          aria-label={t('dataSources.files.createModelFrom', { table: tb.name })}
                        >
                          {t('dataSources.files.createModel')}
                        </Link>
                      </Button>
                    )}
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t('dataSources.files.drop', { table: tb.name })}
                      disabled={drop.isPending}
                      onClick={() => {
                        drop.mutate(tb.name)
                      }}
                    >
                      <Trash2 aria-hidden="true" />
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
    </div>
  )
}

function UploadForm({
  sourceId,
  onUploaded,
}: {
  sourceId: string
  onUploaded: () => Promise<void>
}) {
  const { t } = useTranslation()
  const fileId = useId()
  const [file, setFile] = useState<File>()
  const [inputKey, setInputKey] = useState(0)
  const [table, setTable] = useState('')
  const [preview, setPreview] = useState<UploadPreview>()
  // Share of a large file sent so far, while it is being sent in pieces.
  const [sending, setSending] = useState<number>()

  const upload = useMutation({
    mutationFn: (req: UploadRequest) => uploadFile(sourceId, req, setSending),
    onSettled: () => {
      setSending(undefined)
    },
    onSuccess: async (tb) => {
      toast.success(t('dataSources.files.loaded', { table: tb.name, count: tb.rowCount }))
      setFile(undefined)
      setInputKey((k) => k + 1)
      setTable('')
      setPreview(undefined)
      await onUploaded()
    },
  })
  const look = useMutation({
    mutationFn: (f: File) => previewUpload(sourceId, f, setSending),
    onSuccess: setPreview,
    onSettled: () => {
      setSending(undefined)
    },
  })

  return (
    <form
      className="grid gap-4 rounded-xl border bg-card p-6"
      onSubmit={(e) => {
        e.preventDefault()
        if (!file) return
        const form = new FormData(e.currentTarget)
        const days = Number(formText(form, 'retentionDays'))
        upload.mutate({
          table,
          mode: formText(form, 'mode') as UploadRequest['mode'],
          retentionDays: days > 0 ? days : undefined,
          file,
        })
      }}
    >
      <div>
        <h2 className="text-base font-semibold">{t('dataSources.files.uploadTitle')}</h2>
        <p className="text-sm text-muted-foreground">{t('dataSources.files.uploadHint')}</p>
      </div>
      <FormError error={upload.error ?? look.error} />
      <div className="grid gap-2">
        <Label htmlFor={fileId}>{t('dataSources.files.file')}</Label>
        <Input
          id={fileId}
          type="file"
          accept={ACCEPT}
          // A new key clears the input after a successful upload.
          key={inputKey}
          onChange={(e) => {
            const f = e.target.files?.[0]
            setFile(f)
            setPreview(undefined)
            look.reset()
            upload.reset()
            if (f && !table) setTable(tableNameFor(f.name))
          }}
        />
      </div>
      <div className="grid gap-4 sm:grid-cols-3">
        <Field
          label={t('dataSources.files.table')}
          name="table"
          value={table}
          onChange={(e) => {
            setTable(e.target.value)
          }}
          pattern="[a-z_][a-z0-9_]{0,62}"
          title={t('dataSources.files.tableHint')}
          required
          autoComplete="off"
        />
        <SelectField label={t('dataSources.files.mode')} name="mode" defaultValue="create">
          <option value="create">{t('dataSources.files.modeCreate')}</option>
          <option value="replace">{t('dataSources.files.modeReplace')}</option>
          <option value="append">{t('dataSources.files.modeAppend')}</option>
        </SelectField>
        <Field
          label={t('dataSources.files.retention')}
          hint={t('dataSources.files.retentionHint')}
          name="retentionDays"
          type="number"
          min={0}
          max={3650}
          placeholder="0"
        />
      </div>
      <div className="flex flex-wrap gap-2">
        <Button type="submit" disabled={!file || upload.isPending || look.isPending}>
          <FileUp aria-hidden="true" />
          {upload.isPending ? t('dataSources.files.uploading') : t('dataSources.files.upload')}
        </Button>
        <Button
          type="button"
          variant="outline"
          disabled={!file || look.isPending || upload.isPending}
          onClick={() => {
            if (file) look.mutate(file)
          }}
        >
          <Eye aria-hidden="true" />
          {t('dataSources.files.preview')}
        </Button>
      </div>
      {sending !== undefined && sending < 1 && (
        <p role="status" className="text-sm text-muted-foreground">
          {t('dataSources.files.sending', { percent: Math.floor(sending * 100) })}
        </p>
      )}
      {preview && <PreviewTable preview={preview} />}
    </form>
  )
}

function PreviewTable({ preview }: { preview: UploadPreview }) {
  const { t } = useTranslation()
  return (
    <div className="overflow-x-auto rounded-lg border">
      <Table>
        <caption className="sr-only">{t('dataSources.files.previewCaption')}</caption>
        <TableHeader>
          <TableRow>
            {preview.columns.map((c) => (
              <TableHead key={c.name}>
                <span className="font-mono text-xs">{c.name}</span>
                <span className="ml-1.5 text-xs font-normal text-muted-foreground">{c.type}</span>
              </TableHead>
            ))}
          </TableRow>
        </TableHeader>
        <TableBody>
          {preview.rows.map((row, i) => (
            // Preview rows have no identity of their own.
            <TableRow key={i}>
              {row.map((v, j) => (
                <TableCell key={j} className="font-mono text-xs whitespace-nowrap">
                  {v ?? <span className="text-muted-foreground">null</span>}
                </TableCell>
              ))}
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}
