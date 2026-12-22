// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { Database, FileUp, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, ApiError, unwrap } from '@/api/client'
import {
  type DataSource,
  type DataSourceInput,
  type DataSourceKind,
  dataSourceKeys,
  dataSourceKindsQueryOptions,
  dataSourcesQueryOptions,
  UPLOADS_KIND,
} from '@/api/datasources'
import { myPermissionsQueryOptions } from '@/api/access'
import { useErrorMessage } from '@/components/auth/hooks'
import { FormError } from '@/components/auth/fields'
import { SelectField, SourceForm } from '@/components/datasources/source-form'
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
import { formatRelative } from '@/lib/format-time'

export const Route = createFileRoute('/data-sources')({
  component: DataSourcesPage,
})

function DataSourcesPage() {
  const { t } = useTranslation()
  const sources = useQuery(dataSourcesQueryOptions)
  const kinds = useQuery(dataSourceKindsQueryOptions)
  const [createOpen, setCreateOpen] = useState(false)
  const forbidden = sources.error instanceof ApiError && sources.error.status === 403

  const add = (
    <Button
      onClick={() => {
        setCreateOpen(true)
      }}
      disabled={!kinds.data}
    >
      <Plus aria-hidden="true" />
      {t('dataSources.add')}
    </Button>
  )

  const empty = sources.data?.length === 0
  const actions = (
    <>
      {sources.data && kinds.data?.some((k) => k.kind === UPLOADS_KIND) && (
        <UploadButton sources={sources.data} />
      )}
      {add}
    </>
  )

  return (
    <>
      <PageHeader
        title={t('dataSources.title')}
        description={t('dataSources.description')}
        // An empty page offers both ways in the middle of it instead.
        actions={forbidden || empty || sources.isPending ? undefined : actions}
      />
      {sources.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : sources.isError ? (
        forbidden ? (
          <EmptyState icon={Database} title={t('dataSources.title')}>
            {t('dataSources.forbidden')}
          </EmptyState>
        ) : (
          <FormError error={sources.error} />
        )
      ) : sources.data.length === 0 ? (
        <EmptyState
          icon={Database}
          title={t('dataSources.emptyTitle')}
          action={<div className="flex flex-wrap justify-center gap-2">{actions}</div>}
        >
          {t('dataSources.emptyBody')}
        </EmptyState>
      ) : (
        <SourcesTable sources={sources.data} kinds={kinds.data ?? []} />
      )}
      {kinds.data && (
        <CreateDialog open={createOpen} onOpenChange={setCreateOpen} kinds={kinds.data} />
      )}
    </>
  )
}

/** Goes to where files are uploaded, creating that data source the first time. */
function UploadButton({ sources }: { sources: DataSource[] }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const permissions = useQuery(myPermissionsQueryOptions)
  const existing = sources.find((s) => s.kind === UPLOADS_KIND)
  const open = (dataSourceId: string) =>
    navigate({ to: '/data-sources/$dataSourceId', params: { dataSourceId } })
  const create = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST('/api/v1/datasources', {
          body: { name: t('dataSources.uploadedFiles'), kind: UPLOADS_KIND },
        }),
      ),
    onSuccess: async (src) => {
      await queryClient.invalidateQueries({ queryKey: dataSourceKeys.all })
      await open(src.id)
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  if (!existing && !permissions.data?.includes('datasources.manage')) return null
  return (
    <Button
      variant="outline"
      disabled={create.isPending}
      onClick={() => {
        if (existing) void open(existing.id)
        else create.mutate()
      }}
    >
      <FileUp aria-hidden="true" />
      {t('dataSources.uploadFile')}
    </Button>
  )
}

/** Where a source points, without secrets: host and database, or the file. */
export function sourceTarget(s: DataSource): string {
  if (s.host) {
    const host = s.port ? `${s.host}:${String(s.port)}` : s.host
    return s.database ? `${host} / ${s.database}` : host
  }
  return s.database
}

function SourcesTable({ sources, kinds }: { sources: DataSource[]; kinds: DataSourceKind[] }) {
  const { t, i18n } = useTranslation()
  const kindName = (k: string) => kinds.find((x) => x.kind === k)?.displayName ?? k
  return (
    <div className="rounded-xl border bg-card">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('dataSources.form.name')}</TableHead>
            <TableHead>{t('dataSources.kind')}</TableHead>
            <TableHead className="hidden md:table-cell">{t('dataSources.target')}</TableHead>
            <TableHead className="hidden sm:table-cell">{t('dataSources.updated')}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {sources.map((s) => (
            <TableRow key={s.id}>
              <TableCell className="font-medium">
                <Link
                  to="/data-sources/$dataSourceId"
                  params={{ dataSourceId: s.id }}
                  className="hover:underline pointer-coarse:inline-flex pointer-coarse:min-h-11 pointer-coarse:items-center"
                >
                  {s.name}
                </Link>
                {s.description && (
                  <p className="line-clamp-1 text-xs font-normal text-muted-foreground">
                    {s.description}
                  </p>
                )}
              </TableCell>
              <TableCell>
                <Badge variant="outline">{kindName(s.kind)}</Badge>
              </TableCell>
              <TableCell className="hidden max-w-72 truncate font-mono text-xs md:table-cell">
                {sourceTarget(s)}
              </TableCell>
              <TableCell className="hidden text-muted-foreground sm:table-cell">
                {formatRelative(s.updatedAt, i18n.language)}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

// The databases most people connect, listed first; the others keep their order.
const COMMON = ['postgres', 'mysql', 'mssql']
const rank = (k: DataSourceKind) => COMMON.indexOf(k.kind) + 1 || COMMON.length + 1

function CreateDialog({
  open,
  onOpenChange,
  kinds,
}: {
  open: boolean
  onOpenChange: (open: boolean) => void
  kinds: DataSourceKind[]
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const sorted = [...kinds].sort((a, b) => rank(a) - rank(b))
  const [kind, setKind] = useState(sorted[0]?.kind ?? '')
  const sources = useQuery(dataSourcesQueryOptions)
  const selected = kinds.find((k) => k.kind === kind)
  const create = useMutation({
    mutationFn: async (body: DataSourceInput) =>
      unwrap(await api.POST('/api/v1/datasources', { body })),
    onSuccess: async (src) => {
      onOpenChange(false)
      toast.success(t('dataSources.created', { name: src.name }))
      await queryClient.invalidateQueries({ queryKey: dataSourceKeys.all })
      await navigate({ to: '/data-sources/$dataSourceId', params: { dataSourceId: src.id } })
    },
  })

  return (
    <Dialog
      open={open}
      onOpenChange={(o) => {
        if (!o) create.reset()
        onOpenChange(o)
      }}
    >
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-xl">
        <DialogHeader>
          <DialogTitle>{t('dataSources.addTitle')}</DialogTitle>
          <DialogDescription>{t('dataSources.addDescription')}</DialogDescription>
        </DialogHeader>
        <SelectField
          label={t('dataSources.kind')}
          value={kind}
          onChange={(e) => {
            setKind(e.target.value)
            create.reset()
          }}
        >
          {sorted.map((k) => (
            <option key={k.kind} value={k.kind}>
              {k.displayName}
            </option>
          ))}
        </SelectField>
        {selected && (
          <SourceForm
            key={selected.kind}
            id="create-source-form"
            kind={selected}
            takenNames={new Set(sources.data?.map((s) => s.name))}
            error={create.error}
            onSubmit={(input) => {
              create.mutate(input)
            }}
          />
        )}
        <DialogFooter>
          <Button type="submit" form="create-source-form" disabled={create.isPending}>
            {create.isPending ? t('auth.working') : t('dataSources.create')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
