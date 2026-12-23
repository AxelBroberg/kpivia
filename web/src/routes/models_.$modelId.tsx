// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { keepPreviousData, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import {
  AlertTriangle,
  ArrowLeft,
  CheckCircle2,
  FilePlus2,
  Plus,
  Save,
  Trash2,
  Users,
  XCircle,
} from 'lucide-react'
import { useEffect, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, unwrap } from '@/api/client'
import { runSql } from '@/api/sql'
import { type CatalogTable, catalogQueryOptions, UPLOADS_KIND } from '@/api/datasources'
import { myPermissionsQueryOptions } from '@/api/access'
import {
  aggregations,
  cleanDefinition,
  dataSourceDialectsQueryOptions,
  dataTypes,
  type Dialect,
  dialects,
  type Dimension,
  type Join,
  type Measure,
  type Metric,
  metricTypes,
  type ModelDefinition,
  modelQueryOptions,
  modelsQueryOptions,
  piiKinds,
  problemIssues,
  relationships,
  type SemanticIssue,
  type SemanticModel,
  timeGrains,
} from '@/api/semantic'
import { type LineagePreview, previewLineageChange } from '@/api/lineage'
import { FormError } from '@/components/auth/fields'
import { useErrorMessage } from '@/components/auth/hooks'
import { ImpactDialog } from '@/components/lineage/impact-dialog'
import { ColumnList } from '@/components/models/column-list'
import { ShareDataSourceDialog } from '@/components/share/share-dialog'
import { PageHeader } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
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
import { NativeSelect } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import {
  addColumns,
  columnOf,
  fieldName,
  findTable,
  removeColumns,
  uniqueName,
} from '@/lib/model-from-table'

/** A table to start a new model from, as linked from its data source. */
interface NewModelSearch {
  source?: string
  table?: string
}

export const Route = createFileRoute('/models_/$modelId')({
  validateSearch: (search: Record<string, unknown>): NewModelSearch => ({
    source: typeof search.source === 'string' ? search.source : undefined,
    table: typeof search.table === 'string' ? search.table : undefined,
  }),
  component: ModelEditorPage,
})

const emptyModel: ModelDefinition = {
  name: '',
  data_source: '',
  table: { name: '' },
  primary_key: [],
  dimensions: [],
  measures: [],
}

function ModelEditorPage() {
  const { modelId } = Route.useParams()
  const { source, table } = Route.useSearch()
  const isNew = modelId === 'new'
  const stored = useQuery({ ...modelQueryOptions(modelId), enabled: !isNew })
  if (isNew) {
    const initial = source
      ? { ...emptyModel, data_source: source, table: { name: table ?? '' } }
      : emptyModel
    return <ModelEditor key={`new:${source ?? ''}:${table ?? ''}`} initial={initial} />
  }
  if (stored.isPending) return <Skeleton className="h-96 w-full" />
  if (stored.isError) return <FormError error={stored.error} />
  return (
    <ModelEditor
      key={`${stored.data.id}@${String(stored.data.version)}`}
      stored={stored.data}
      initial={stored.data.model}
    />
  )
}

/** Returns value once it has not changed for `ms` milliseconds. */
function useDebounced<T>(value: T, ms = 400): T {
  const [debounced, setDebounced] = useState(value)
  useEffect(() => {
    const timer = setTimeout(() => {
      setDebounced(value)
    }, ms)
    return () => {
      clearTimeout(timer)
    }
  }, [value, ms])
  return debounced
}

const fieldsOf = (m: ModelDefinition) => JSON.stringify([m.dimensions ?? [], m.measures ?? []])

/**
 * Looks up the model's columns: its table's in the data source's catalogue,
 * or those its SQL query returns. In a new model, picking a table or reading
 * a query's columns adds a field for every column.
 */
function useTableColumns(
  draft: ModelDefinition,
  setDraft: (next: (d: ModelDefinition) => ModelDefinition) => void,
  isNew: boolean,
) {
  const { t } = useTranslation()
  const sources = useQuery(dataSourceDialectsQueryOptions)
  const models = useQuery(modelsQueryOptions)
  const sourceId = sources.data?.find((s) => s.name === draft.data_source)?.id
  const catalog = useQuery({
    ...catalogQueryOptions(sourceId ?? ''),
    enabled: sourceId !== undefined,
  })
  const tables = catalog.data?.tables ?? []

  // An SQL model has no catalogue entry: its columns come from running it.
  const queryKey = JSON.stringify([draft.data_source, draft.sql])
  const run = useMutation({
    mutationFn: async (input: { key: string; dataSourceId: string; sql: string }) => {
      const result = await runSql({
        dataSourceId: input.dataSourceId,
        sql: input.sql,
        queryId: crypto.randomUUID(),
      })
      return {
        key: input.key,
        table: {
          name: '',
          schema: '',
          primaryKey: [],
          columns: result.columns.map((c) => ({
            name: c.name,
            type: c.type,
            databaseType: c.type,
            pii: false,
            semanticType: '',
          })),
        } as unknown as CatalogTable,
      }
    },
  })
  const sql = draft.sql
  const queried = run.data?.key === queryKey ? run.data.table : undefined
  const table = sql === undefined ? findTable(tables, draft.table) : queried

  // What the last automatic fill produced, so an untouched one can be redone
  // when another table is picked.
  const [filled, setFilled] = useState<{ key: string; fields: string; name: string }>()

  const key = !table
    ? undefined
    : sql === undefined
      ? `${draft.data_source}\n${table.schema}\n${table.name}`
      : queryKey
  if (isNew && table && models.data && key !== undefined && key !== filled?.key) {
    const untouched = filled?.fields === fieldsOf(draft)
    // Fields of a table picked before have no place in this one.
    const known = new Set(table.columns.map((c) => c.name))
    const stale = [...(draft.dimensions ?? []), ...(draft.measures ?? [])]
      .map(columnOf)
      .filter((c): c is string => c !== undefined && !known.has(c))
    let base = untouched
      ? { ...draft, dimensions: [], measures: [], primary_key: [] }
      : removeColumns(draft, new Set(stale)).model
    let name = draft.name
    if (sql === undefined) {
      if (draft.name === '' || draft.name === filled?.name) {
        name = uniqueName(fieldName(table.name), new Set(models.data.map((m) => m.model.name)))
      }
      base = {
        ...base,
        name,
        table: { ...draft.table, name: table.name, schema: table.schema || undefined },
      }
    }
    const next = addColumns(base, table, t('models.rowsLabel'))
    setFilled({ key, fields: fieldsOf(next), name })
    setDraft(() => next)
  }

  return {
    sources: sources.data ?? [],
    tables,
    table,
    filled: filled !== undefined && filled.key === key,
    reading:
      !table &&
      Boolean(draft.table?.name) &&
      (catalog.data?.sync?.status === 'queued' || catalog.data?.sync?.status === 'running'),
    readQuery:
      sql !== undefined && !queried && sourceId !== undefined && sql.trim() !== ''
        ? () => {
            run.mutate({ key: queryKey, dataSourceId: sourceId, sql })
          }
        : undefined,
    readingQuery: run.isPending,
    queryError: run.error,
  }
}

function ColumnsSection({
  columns,
  draft,
  onChange,
}: {
  columns: ReturnType<typeof useTableColumns>
  draft: ModelDefinition
  onChange: (next: ModelDefinition) => void
}) {
  const { t } = useTranslation()
  const { table } = columns
  return (
    <>
      {columns.readQuery && (
        <div className="mt-4 grid justify-items-start gap-2">
          <Button variant="outline" onClick={columns.readQuery} disabled={columns.readingQuery}>
            <Plus aria-hidden="true" />
            {t('models.readQuery')}
          </Button>
          {columns.queryError && <FormError error={columns.queryError} />}
        </div>
      )}
      {(columns.reading || columns.filled) && (
        <p role="status" className="mt-4 text-sm text-muted-foreground">
          {t(columns.reading ? 'models.readingColumns' : 'models.filledColumns')}
        </p>
      )}
      {table && <ColumnList model={draft} table={table} onChange={onChange} />}
    </>
  )
}

type ListKey = 'dimensions' | 'measures' | 'metrics' | 'joins'
type Item<K extends ListKey> = NonNullable<ModelDefinition[K]>[number]

function ModelEditor({ stored, initial }: { stored?: SemanticModel; initial: ModelDefinition }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const [draft, setDraft] = useState<ModelDefinition>(initial)
  const [confirmDelete, setConfirmDelete] = useState(false)
  const [impact, setImpact] = useState<LineagePreview | null>(null)
  const columns = useTableColumns(draft, setDraft, !stored)
  const clean = cleanDefinition(draft)
  const permissions = useQuery(myPermissionsQueryOptions).data
  const canReport = permissions?.includes('content.create') === true
  // Access is granted on the data source the saved model reads from.
  const sources = useQuery(dataSourceDialectsQueryOptions).data
  const shareSource =
    stored && permissions?.includes('datasources.manage')
      ? sources?.find((s) => s.name === stored.model.data_source)
      : undefined
  const [sharing, setSharing] = useState(false)
  const checked = useDebounced(clean)

  const update = (patch: Partial<ModelDefinition>) => {
    setDraft((d) => ({ ...d, ...patch }))
  }
  const list = <K extends ListKey>(key: K) => ({
    items: (draft[key] ?? []) as Item<K>[],
    add: (item: Item<K>) => {
      setDraft((d) => ({ ...d, [key]: [...((d[key] ?? []) as Item<K>[]), item] }))
    },
    set: (i: number, patch: Partial<Item<K>>) => {
      setDraft((d) => ({
        ...d,
        [key]: ((d[key] ?? []) as Item<K>[]).map((x, j) => (j === i ? { ...x, ...patch } : x)),
      }))
    },
    remove: (i: number) => {
      setDraft((d) => ({ ...d, [key]: ((d[key] ?? []) as Item<K>[]).filter((_, j) => j !== i) }))
    },
  })

  const validation = useQuery({
    queryKey: ['semantic', 'validate', stored?.id, JSON.stringify(checked)],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.POST('/api/v1/semantic/validate', {
          body: { model: checked, replaces: stored?.id },
          signal,
        }),
      ),
    placeholderData: keepPreviousData,
    enabled: checked.name !== '' && checked.data_source !== '',
  })

  const save = useMutation({
    mutationFn: async () =>
      stored
        ? unwrap(
            await api.PUT('/api/v1/semantic/models/{modelId}', {
              params: { path: { modelId: stored.id } },
              body: { version: stored.version, model: clean },
            }),
          )
        : unwrap(await api.POST('/api/v1/semantic/models', { body: clean })),
    onSuccess: async (saved) => {
      toast.success(t('models.saved', { name: saved.model.name }))
      queryClient.setQueryData(modelQueryOptions(saved.id).queryKey, saved)
      await queryClient.invalidateQueries({ queryKey: modelsQueryOptions.queryKey })
      if (!stored) {
        await navigate({ to: '/models/$modelId', params: { modelId: saved.id } })
      }
    },
  })

  // Saving an existing model first previews what the change would affect. A
  // failed preview never stops a save: the server decides.
  const review = useMutation({
    mutationFn: async () => {
      if (!stored) return null
      try {
        return await previewLineageChange(stored.id, clean)
      } catch {
        return null
      }
    },
    onSuccess: (preview) => {
      if (preview && (preview.blocked || preview.affected.length > 0)) setImpact(preview)
      else save.mutate()
    },
  })

  const remove = useMutation({
    mutationFn: async () => {
      if (!stored) return
      unwrap(
        await api.DELETE('/api/v1/semantic/models/{modelId}', {
          params: { path: { modelId: stored.id }, query: { version: stored.version } },
        }),
      )
    },
    onSuccess: async () => {
      toast.success(t('models.deleted', { name: initial.name }))
      await queryClient.invalidateQueries({ queryKey: modelsQueryOptions.queryKey })
      await navigate({ to: '/models' })
    },
    onError: (error) => {
      setConfirmDelete(false)
      toast.error(errorMessage(error))
    },
  })

  const saveIssues = problemIssues(save.error)
  const issues = saveIssues.length > 0 ? saveIssues : (validation.data?.issues ?? [])
  const title = stored ? (stored.model.label ?? stored.model.name) : t('models.newTitle')

  return (
    <>
      <PageHeader
        title={title}
        description={t('models.editorDescription')}
        actions={
          <>
            <Button asChild variant="ghost">
              <Link to="/models">
                <ArrowLeft aria-hidden="true" />
                {t('models.back')}
              </Link>
            </Button>
            {shareSource && (
              <Button
                variant="outline"
                onClick={() => {
                  setSharing(true)
                }}
              >
                <Users aria-hidden="true" />
                {t('models.shareSource')}
              </Button>
            )}
            {stored && canReport && (
              <Button asChild variant="outline">
                <Link to="/documents/new" search={{ fromModel: stored.id }}>
                  <FilePlus2 aria-hidden="true" />
                  {t('models.createReport')}
                </Link>
              </Button>
            )}
            {stored && (
              <Button
                variant="outline"
                onClick={() => {
                  setConfirmDelete(true)
                }}
              >
                <Trash2 aria-hidden="true" />
                {t('models.delete')}
              </Button>
            )}
            <Button
              onClick={() => {
                review.mutate()
              }}
              disabled={save.isPending || review.isPending}
            >
              <Save aria-hidden="true" />
              {t('models.save')}
            </Button>
          </>
        }
      />
      {save.isError && saveIssues.length === 0 && (
        <div className="mb-6">
          <FormError error={save.error} />
        </div>
      )}
      <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_24rem]">
        <Tabs defaultValue="general" className="min-w-0">
          <TabsList className="flex-wrap">
            <TabsTrigger value="general">{t('models.tabGeneral')}</TabsTrigger>
            <TabsTrigger value="dimensions">
              {t('models.dimensions')} ({draft.dimensions?.length ?? 0})
            </TabsTrigger>
            <TabsTrigger value="measures">
              {t('models.measures')} ({draft.measures?.length ?? 0})
            </TabsTrigger>
            <TabsTrigger value="metrics">
              {t('models.metrics')} ({draft.metrics?.length ?? 0})
            </TabsTrigger>
            <TabsTrigger value="joins">
              {t('models.joins')} ({draft.joins?.length ?? 0})
            </TabsTrigger>
          </TabsList>
          <TabsContent value="general" className="mt-4">
            <GeneralSection
              draft={draft}
              update={update}
              sources={columns.sources}
              tables={columns.tables}
            />
            <ColumnsSection columns={columns} draft={draft} onChange={setDraft} />
          </TabsContent>
          <TabsContent value="dimensions" className="mt-4">
            <DimensionsSection {...list('dimensions')} />
          </TabsContent>
          <TabsContent value="measures" className="mt-4">
            <MeasuresSection {...list('measures')} />
          </TabsContent>
          <TabsContent value="metrics" className="mt-4">
            <MetricsSection {...list('metrics')} draft={draft} />
          </TabsContent>
          <TabsContent value="joins" className="mt-4">
            <JoinsSection {...list('joins')} />
          </TabsContent>
        </Tabs>
        <div className="space-y-6">
          <IssuesPanel
            issues={issues}
            checking={validation.isFetching}
            ready={checked.name !== '' && checked.data_source !== ''}
          />
          <PreviewPanel draft={checked} />
        </div>
      </div>
      {sharing && shareSource && (
        <ShareDataSourceDialog
          dataSourceId={shareSource.id}
          uploads={shareSource.kind === UPLOADS_KIND}
          onClose={() => {
            setSharing(false)
          }}
        />
      )}
      <ImpactDialog
        preview={impact}
        saving={save.isPending}
        onCancel={() => {
          setImpact(null)
        }}
        onConfirm={() => {
          setImpact(null)
          save.mutate()
        }}
      />
      <Dialog open={confirmDelete} onOpenChange={setConfirmDelete}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>{t('models.deleteTitle', { name: initial.name })}</DialogTitle>
            <DialogDescription>{t('models.deleteDescription')}</DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button
              variant="outline"
              onClick={() => {
                setConfirmDelete(false)
              }}
            >
              {t('models.cancel')}
            </Button>
            <Button
              variant="destructive"
              disabled={remove.isPending}
              onClick={() => {
                remove.mutate()
              }}
            >
              {t('models.delete')}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </>
  )
}

/* ---------- Small labelled controls ---------- */

function TextField({
  label,
  value,
  onChange,
  hint,
  mono,
  placeholder,
  suggestions,
}: {
  label: string
  value: string | undefined
  onChange: (v: string) => void
  hint?: string
  mono?: boolean
  placeholder?: string
  suggestions?: string[]
}) {
  const id = useId()
  return (
    <div className="grid content-start gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      {suggestions && suggestions.length > 0 && (
        <datalist id={`${id}-list`}>
          {suggestions.map((s) => (
            <option key={s} value={s} />
          ))}
        </datalist>
      )}
      <Input
        id={id}
        list={suggestions && suggestions.length > 0 ? `${id}-list` : undefined}
        value={value ?? ''}
        placeholder={placeholder}
        className={mono ? 'font-mono' : undefined}
        aria-describedby={hint ? `${id}-hint` : undefined}
        onChange={(e) => {
          onChange(e.target.value)
        }}
      />
      {hint && (
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      )}
    </div>
  )
}

function SelectField<V extends string>({
  label,
  value,
  options,
  onChange,
  optionLabel,
  allowEmpty,
}: {
  label: string
  value: V | undefined
  options: readonly V[]
  onChange: (v: V | undefined) => void
  optionLabel?: (v: V) => string
  allowEmpty?: string
}) {
  const id = useId()
  return (
    <div className="grid content-start gap-1.5">
      <Label htmlFor={id}>{label}</Label>
      <NativeSelect
        id={id}
        value={value ?? ''}
        onChange={(e) => {
          onChange(e.target.value === '' ? undefined : (e.target.value as V))
        }}
      >
        {allowEmpty !== undefined && <option value="">{allowEmpty}</option>}
        {options.map((o) => (
          <option key={o} value={o}>
            {optionLabel ? optionLabel(o) : o}
          </option>
        ))}
      </NativeSelect>
    </div>
  )
}

function CheckField({
  label,
  checked,
  onChange,
}: {
  label: string
  checked: boolean
  onChange: (v: boolean) => void
}) {
  const id = useId()
  return (
    <div className="flex items-center gap-2 self-end pb-2">
      <input
        id={id}
        type="checkbox"
        className="size-4 accent-primary"
        checked={checked}
        onChange={(e) => {
          onChange(e.target.checked)
        }}
      />
      <Label htmlFor={id}>{label}</Label>
    </div>
  )
}

/** A removable card for one dimension, measure, metric or join. */
function ItemCard({
  title,
  onRemove,
  children,
}: {
  title: string
  onRemove: () => void
  children: React.ReactNode
}) {
  const { t } = useTranslation()
  return (
    <section aria-label={title} className="rounded-xl border bg-card p-4">
      <div className="mb-3 flex items-center justify-between gap-2">
        <h2 className="truncate font-mono text-sm font-medium">{title}</h2>
        <Button
          variant="ghost"
          size="icon-sm"
          aria-label={t('models.remove', { name: title })}
          onClick={onRemove}
        >
          <Trash2 aria-hidden="true" />
        </Button>
      </div>
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">{children}</div>
    </section>
  )
}

function ListSection({
  intro,
  addLabel,
  onAdd,
  children,
  empty,
}: {
  intro: string
  addLabel: string
  onAdd: () => void
  children: React.ReactNode
  empty: boolean
}) {
  const { t } = useTranslation()
  return (
    <div className="space-y-4">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
        <p className="text-sm text-muted-foreground">{intro}</p>
        <Button variant="outline" onClick={onAdd}>
          <Plus aria-hidden="true" />
          {addLabel}
        </Button>
      </div>
      {empty ? (
        <p className="rounded-xl border border-dashed px-4 py-8 text-center text-sm text-muted-foreground">
          {t('models.noneYet')}
        </p>
      ) : (
        children
      )}
    </div>
  )
}

/** Splits "a, b" into ["a", "b"]. */
function splitList(s: string): string[] {
  return s
    .split(',')
    .map((x) => x.trim())
    .filter((x) => x !== '')
}

/* ---------- Sections ---------- */

function GeneralSection({
  draft,
  update,
  sources,
  tables,
}: {
  draft: ModelDefinition
  update: (p: Partial<ModelDefinition>) => void
  sources: readonly { name: string }[]
  tables: readonly CatalogTable[]
}) {
  const { t } = useTranslation()
  const usesSQL = draft.sql !== undefined
  const [typing, setTyping] = useState(false)
  const picked = findTable(tables, draft.table)
  // Names are typed when there is nothing to pick from, the reference is not
  // in the list, or the user asks to.
  const typed =
    typing ||
    tables.length === 0 ||
    Boolean(draft.table?.catalog) ||
    (!!draft.table?.name && !picked)
  // The schema is shown only when it tells tables apart.
  const manySchemas = new Set(tables.map((x) => x.schema)).size > 1
  const tableLabel = (x: CatalogTable) => (manySchemas ? `${x.schema}.${x.name}` : x.name)
  return (
    <Card>
      <CardContent className="grid gap-4 pt-6 sm:grid-cols-2">
        <TextField
          label={t('models.name')}
          value={draft.name}
          mono
          hint={t('models.nameHint')}
          onChange={(name) => {
            update({ name })
          }}
        />
        <TextField
          label={t('models.label')}
          value={draft.label}
          onChange={(label) => {
            update({ label })
          }}
        />
        {sources.length > 0 ? (
          <SelectField
            label={t('models.dataSource')}
            value={draft.data_source || undefined}
            options={[
              ...new Set([
                ...sources.map((x) => x.name),
                ...(draft.data_source ? [draft.data_source] : []),
              ]),
            ]}
            allowEmpty={t('models.chooseSource')}
            onChange={(data_source) => {
              update({
                data_source: data_source ?? '',
                ...(usesSQL ? {} : { table: { name: '' } }),
              })
            }}
          />
        ) : (
          <TextField
            label={t('models.dataSource')}
            value={draft.data_source}
            mono
            hint={t('models.dataSourceHint')}
            onChange={(data_source) => {
              update({ data_source })
            }}
          />
        )}
        <TextField
          label={t('models.primaryKey')}
          value={draft.primary_key?.join(', ')}
          mono
          hint={t('models.primaryKeyHint')}
          onChange={(v) => {
            update({ primary_key: splitList(v) })
          }}
        />
        <div className="sm:col-span-2">
          <TextField
            label={t('models.descriptionField')}
            value={draft.description}
            onChange={(description) => {
              update({ description })
            }}
          />
        </div>
        <fieldset className="grid gap-3 sm:col-span-2">
          <legend className="mb-2 text-sm font-medium">{t('models.source')}</legend>
          <div className="flex flex-wrap gap-4 text-sm">
            <label className="flex items-center gap-2">
              <input
                type="radio"
                name="source"
                className="accent-primary"
                checked={!usesSQL}
                onChange={() => {
                  update({ sql: undefined, table: draft.table ?? { name: '' } })
                }}
              />
              {t('models.sourceTable')}
            </label>
            <label className="flex items-center gap-2">
              <input
                type="radio"
                name="source"
                className="accent-primary"
                checked={usesSQL}
                onChange={() => {
                  update({ sql: draft.sql ?? 'SELECT ', table: undefined })
                }}
              />
              {t('models.sourceSQL')}
            </label>
          </div>
          {usesSQL ? (
            <SQLField
              value={draft.sql ?? ''}
              onChange={(sql) => {
                update({ sql })
              }}
            />
          ) : (
            <div className="grid gap-3 sm:grid-cols-2">
              {typed ? (
                <>
                  <TextField
                    label={t('models.schema')}
                    value={draft.table?.schema}
                    mono
                    onChange={(schema) => {
                      update({ table: { ...(draft.table ?? { name: '' }), schema } })
                    }}
                  />
                  <TextField
                    label={t('models.table')}
                    value={draft.table?.name}
                    mono
                    onChange={(name) => {
                      update({ table: { ...draft.table, name } })
                    }}
                  />
                </>
              ) : (
                <SelectField
                  label={t('models.table')}
                  value={picked ? tableLabel(picked) : undefined}
                  options={tables.map(tableLabel)}
                  allowEmpty={t('models.chooseTable')}
                  onChange={(label) => {
                    const next = tables.find((x) => tableLabel(x) === label)
                    update({
                      table: next
                        ? { name: next.name, schema: next.schema || undefined }
                        : { name: '' },
                    })
                  }}
                />
              )}
              {tables.length > 0 && (
                <Button
                  variant="link"
                  className="justify-self-start px-0 sm:col-span-2 pointer-coarse:min-h-11"
                  onClick={() => {
                    setTyping(!typed)
                    if (typed && !picked) update({ table: { name: '' } })
                  }}
                >
                  {t(typed ? 'models.pickTable' : 'models.typeTable')}
                </Button>
              )}
            </div>
          )}
        </fieldset>
        <CheckField
          label={t('models.certified')}
          checked={draft.certified ?? false}
          onChange={(certified) => {
            update({ certified: certified || undefined })
          }}
        />
        <CheckField
          label={t('models.deprecated')}
          checked={draft.deprecated ?? false}
          onChange={(deprecated) => {
            update({ deprecated: deprecated || undefined })
          }}
        />
      </CardContent>
    </Card>
  )
}

function SQLField({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  const { t } = useTranslation()
  const id = useId()
  return (
    <div className="grid gap-1.5">
      <Label htmlFor={id}>{t('models.sourceSQL')}</Label>
      <textarea
        id={id}
        rows={6}
        spellCheck={false}
        value={value}
        aria-describedby={`${id}-hint`}
        className="w-full rounded-md border border-input bg-transparent px-3 py-2 font-mono text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 dark:bg-input/30"
        onChange={(e) => {
          onChange(e.target.value)
        }}
      />
      <p id={`${id}-hint`} className="text-xs text-muted-foreground">
        {t('models.sqlHint')}
      </p>
    </div>
  )
}

interface ListProps<T> {
  items: T[]
  add: (item: T) => void
  set: (i: number, patch: Partial<T>) => void
  remove: (i: number) => void
}

function DimensionsSection({ items, add, set, remove }: ListProps<Dimension>) {
  const { t } = useTranslation()
  return (
    <ListSection
      intro={t('models.dimensionsIntro')}
      addLabel={t('models.addDimension')}
      empty={items.length === 0}
      onAdd={() => {
        add({ name: `dimension_${String(items.length + 1)}`, type: 'string' })
      }}
    >
      {items.map((d, i) => (
        <ItemCard
          key={i}
          title={d.name || t('models.unnamed')}
          onRemove={() => {
            remove(i)
          }}
        >
          <TextField
            label={t('models.name')}
            value={d.name}
            mono
            onChange={(name) => {
              set(i, { name })
            }}
          />
          <SelectField
            label={t('models.type')}
            value={d.type}
            options={dataTypes}
            onChange={(type) => {
              set(i, { type: type ?? 'string' })
            }}
          />
          <TextField
            label={t('models.column')}
            value={d.column}
            mono
            placeholder={d.name}
            onChange={(column) => {
              set(i, { column })
            }}
          />
          <TextField
            label={t('models.expr')}
            value={d.expr}
            mono
            onChange={(expr) => {
              set(i, { expr })
            }}
          />
          <TextField
            label={t('models.label')}
            value={d.label}
            onChange={(label) => {
              set(i, { label })
            }}
          />
          <SelectField
            label={t('models.pii')}
            value={d.pii}
            options={piiKinds}
            allowEmpty={t('models.piiNone')}
            onChange={(pii) => {
              set(i, { pii })
            }}
          />
          <CheckField
            label={t('models.hidden')}
            checked={d.hidden ?? false}
            onChange={(hidden) => {
              set(i, { hidden: hidden || undefined })
            }}
          />
        </ItemCard>
      ))}
    </ListSection>
  )
}

function MeasuresSection({ items, add, set, remove }: ListProps<Measure>) {
  const { t } = useTranslation()
  return (
    <ListSection
      intro={t('models.measuresIntro')}
      addLabel={t('models.addMeasure')}
      empty={items.length === 0}
      onAdd={() => {
        add({ name: `measure_${String(items.length + 1)}`, agg: 'count' })
      }}
    >
      {items.map((m, i) => (
        <ItemCard
          key={i}
          title={m.name || t('models.unnamed')}
          onRemove={() => {
            remove(i)
          }}
        >
          <TextField
            label={t('models.name')}
            value={m.name}
            mono
            onChange={(name) => {
              set(i, { name })
            }}
          />
          <SelectField
            label={t('models.aggregation')}
            value={m.agg}
            options={aggregations}
            optionLabel={(a) => t(`models.agg.${a}`)}
            onChange={(agg) => {
              set(i, { agg: agg ?? 'count' })
            }}
          />
          <TextField
            label={t('models.column')}
            value={m.column}
            mono
            hint={m.agg === 'count' ? t('models.countHint') : undefined}
            onChange={(column) => {
              set(i, { column })
            }}
          />
          <TextField
            label={t('models.expr')}
            value={m.expr}
            mono
            onChange={(expr) => {
              set(i, { expr })
            }}
          />
          <TextField
            label={t('models.label')}
            value={m.label}
            onChange={(label) => {
              set(i, { label })
            }}
          />
          <TextField
            label={t('models.format')}
            value={m.format}
            mono
            onChange={(format) => {
              set(i, { format })
            }}
          />
          {m.filters && m.filters.length > 0 && (
            <p className="text-xs text-muted-foreground sm:col-span-2">
              {t('models.filtersKept', {
                count: m.filters.length,
                dims: m.filters.map((f) => f.dimension).join(', '),
              })}
            </p>
          )}
        </ItemCard>
      ))}
    </ListSection>
  )
}

function MetricsSection({
  items,
  add,
  set,
  remove,
  draft,
}: ListProps<Metric> & { draft: ModelDefinition }) {
  const { t } = useTranslation()
  const measureNames = (draft.measures ?? []).map((m) => m.name)
  const timeDims = (draft.dimensions ?? [])
    .filter((d) => ['date', 'timestamp', 'timestamptz'].includes(d.type))
    .map((d) => d.name)
  return (
    <ListSection
      intro={t('models.metricsIntro')}
      addLabel={t('models.addMetric')}
      empty={items.length === 0}
      onAdd={() => {
        add({ name: `metric_${String(items.length + 1)}`, type: 'ratio' })
      }}
    >
      {items.map((m, i) => (
        <ItemCard
          key={i}
          title={m.name || t('models.unnamed')}
          onRemove={() => {
            remove(i)
          }}
        >
          <TextField
            label={t('models.name')}
            value={m.name}
            mono
            onChange={(name) => {
              set(i, { name })
            }}
          />
          <SelectField
            label={t('models.metricType')}
            value={m.type}
            options={metricTypes}
            optionLabel={(x) => t(`models.metricTypes.${x}`)}
            onChange={(type) => {
              set(i, { type: type ?? 'ratio' })
            }}
          />
          {m.type === 'ratio' && (
            <>
              <TextField
                label={t('models.numerator')}
                value={m.numerator}
                mono
                hint={t('models.measureRefHint')}
                onChange={(numerator) => {
                  set(i, { numerator })
                }}
              />
              <TextField
                label={t('models.denominator')}
                value={m.denominator}
                mono
                onChange={(denominator) => {
                  set(i, { denominator })
                }}
              />
            </>
          )}
          {m.type === 'derived' && (
            <div className="sm:col-span-2">
              <TextField
                label={t('models.metricExpr')}
                value={m.expr}
                mono
                hint={t('models.metricExprHint')}
                onChange={(expr) => {
                  set(i, { expr })
                }}
              />
            </div>
          )}
          {(m.type === 'cumulative' || m.type === 'period_over_period') && (
            <>
              <SelectField
                label={t('models.measure')}
                value={m.measure}
                options={measureNames}
                allowEmpty="—"
                onChange={(measure) => {
                  set(i, { measure })
                }}
              />
              <SelectField
                label={t('models.timeDimension')}
                value={m.time_dimension}
                options={timeDims}
                allowEmpty="—"
                onChange={(time_dimension) => {
                  set(i, { time_dimension })
                }}
              />
            </>
          )}
          {m.type === 'period_over_period' && (
            <>
              <SelectField
                label={t('models.grain')}
                value={m.grain}
                options={timeGrains}
                allowEmpty="—"
                optionLabel={(g) => t(`models.grains.${g as (typeof timeGrains)[number]}`)}
                onChange={(grain) => {
                  set(i, { grain })
                }}
              />
              <SelectField
                label={t('models.comparison')}
                value={m.comparison}
                options={['ratio', 'difference', 'previous'] as const}
                optionLabel={(c) => t(`models.comparisons.${c}`)}
                onChange={(comparison) => {
                  set(i, { comparison })
                }}
              />
            </>
          )}
          <TextField
            label={t('models.label')}
            value={m.label}
            onChange={(label) => {
              set(i, { label })
            }}
          />
        </ItemCard>
      ))}
    </ListSection>
  )
}

function JoinsSection({ items, add, set, remove }: ListProps<Join>) {
  const { t } = useTranslation()
  const models = useQuery(modelsQueryOptions)
  const names = (models.data ?? []).map((m) => m.model.name)
  return (
    <ListSection
      intro={t('models.joinsIntro')}
      addLabel={t('models.addJoin')}
      empty={items.length === 0}
      onAdd={() => {
        add({ model: '', relationship: 'many_to_one', on: [{ from: '', to: '' }] })
      }}
    >
      {items.map((j, i) => (
        <ItemCard
          key={i}
          title={j.model || t('models.unnamed')}
          onRemove={() => {
            remove(i)
          }}
        >
          <SelectField
            label={t('models.joinModel')}
            value={j.model}
            options={names}
            allowEmpty="—"
            onChange={(model) => {
              set(i, { model: model ?? '' })
            }}
          />
          <SelectField
            label={t('models.relationship')}
            value={j.relationship}
            options={relationships}
            optionLabel={(r) => t(`models.relationships.${r}`)}
            onChange={(relationship) => {
              set(i, { relationship: relationship ?? 'many_to_one' })
            }}
          />
          <TextField
            label={t('models.joinFrom')}
            value={j.on.map((k) => k.from).join(', ')}
            mono
            hint={t('models.joinKeysHint')}
            onChange={(v) => {
              const from = splitList(v)
              set(i, { on: from.map((f, k) => ({ from: f, to: j.on[k]?.to ?? '' })) })
            }}
          />
          <TextField
            label={t('models.joinTo')}
            value={j.on.map((k) => k.to).join(', ')}
            mono
            onChange={(v) => {
              const to = splitList(v)
              set(i, { on: to.map((x, k) => ({ from: j.on[k]?.from ?? '', to: x })) })
            }}
          />
        </ItemCard>
      ))}
    </ListSection>
  )
}

/* ---------- Side panels ---------- */

function IssuesPanel({
  issues,
  checking,
  ready,
}: {
  issues: SemanticIssue[]
  checking: boolean
  ready: boolean
}) {
  const { t } = useTranslation()
  const errors = issues.filter((i) => i.severity === 'error')
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          {t('models.checks')}
          {checking && (
            <span className="text-xs font-normal text-muted-foreground">
              {t('models.checking')}
            </span>
          )}
        </CardTitle>
        <CardDescription>{t('models.checksDescription')}</CardDescription>
      </CardHeader>
      <CardContent>
        <div aria-live="polite">
          {!ready ? (
            <p className="text-sm text-muted-foreground">{t('models.checksNeedName')}</p>
          ) : issues.length === 0 ? (
            <p className="flex items-center gap-2 text-sm text-success">
              <CheckCircle2 aria-hidden="true" className="size-4" />
              {t('models.valid')}
            </p>
          ) : (
            <>
              <p className="mb-2 text-sm">
                <Badge variant={errors.length > 0 ? 'destructive' : 'warning'}>
                  {t('models.issueCount', { count: issues.length })}
                </Badge>
              </p>
              <ul className="space-y-2 text-sm">
                {issues.map((issue, i) => (
                  <li key={i} className="flex gap-2">
                    {issue.severity === 'error' ? (
                      <XCircle
                        aria-label={t('models.error')}
                        className="mt-0.5 size-4 shrink-0 text-destructive"
                      />
                    ) : (
                      <AlertTriangle
                        aria-label={t('models.warning')}
                        className="mt-0.5 size-4 shrink-0 text-warning"
                      />
                    )}
                    <span>
                      {issue.path && <code className="mr-1 text-xs">{issue.path}</code>}
                      {issue.message}
                    </span>
                  </li>
                ))}
              </ul>
            </>
          )}
        </div>
      </CardContent>
    </Card>
  )
}

function PreviewPanel({ draft }: { draft: ModelDefinition }) {
  const { t } = useTranslation()
  const sources = useQuery(dataSourceDialectsQueryOptions)
  const [chosen, setDialect] = useState<Dialect>()
  // Default to the dialect of the model's data source.
  const dialect =
    chosen ?? sources.data?.find((x) => x.name === draft.data_source)?.dialect ?? 'postgres'
  const [measure, setMeasure] = useState<string>()
  const [dimension, setDimension] = useState<string>()
  const fields = [...(draft.measures ?? []), ...(draft.metrics ?? [])].map((m) => m.name)
  const dims = (draft.dimensions ?? []).map((d) => d.name)
  const m = measure && fields.includes(measure) ? measure : fields[0]
  const d = dimension && dims.includes(dimension) ? dimension : undefined
  const ready =
    draft.name !== '' && draft.data_source !== '' && (m !== undefined || d !== undefined)
  const query = {
    measures: m ? [`${draft.name}.${m}`] : undefined,
    dimensions: d ? [{ field: `${draft.name}.${d}` }] : undefined,
    limit: 100,
  }
  const preview = useQuery({
    queryKey: ['semantic', 'compile', dialect, JSON.stringify(query), JSON.stringify(draft)],
    queryFn: async ({ signal }) =>
      unwrap(
        await api.POST('/api/v1/semantic/compile', {
          body: { dialect, query, draft },
          signal,
        }),
      ),
    enabled: ready,
    placeholderData: keepPreviousData,
    retry: false,
  })
  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-base">{t('models.preview')}</CardTitle>
        <CardDescription>{t('models.previewDescription')}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="grid gap-3 sm:grid-cols-3 xl:grid-cols-1">
          <SelectField
            label={t('models.dialect')}
            value={dialect}
            options={dialects}
            optionLabel={(x) => t(`models.dialects.${x}`)}
            onChange={(v) => {
              setDialect(v ?? 'postgres')
            }}
          />
          <SelectField
            label={t('models.measure')}
            value={m}
            options={fields}
            allowEmpty="—"
            onChange={setMeasure}
          />
          <SelectField
            label={t('models.groupBy')}
            value={d}
            options={dims}
            allowEmpty="—"
            onChange={setDimension}
          />
        </div>
        {!ready ? (
          <p className="text-sm text-muted-foreground">{t('models.previewNeedFields')}</p>
        ) : preview.isError ? (
          <PreviewError error={preview.error} />
        ) : preview.data ? (
          <div aria-live="polite" className="space-y-2">
            <pre
              // Scrollable, so it must be reachable by keyboard (WCAG 2.1.1).
              // eslint-disable-next-line jsx-a11y/no-noninteractive-tabindex
              tabIndex={0}
              aria-label={t('models.generatedSQL')}
              className="max-h-80 overflow-auto rounded-md bg-muted p-3 font-mono text-xs break-words whitespace-pre-wrap"
            >
              {preview.data.sql}
            </pre>
            {preview.data.parameters.length > 0 && (
              <p className="text-xs text-muted-foreground">
                {t('models.parameters')}:{' '}
                <code>{preview.data.parameters.map((p) => JSON.stringify(p)).join(', ')}</code>
              </p>
            )}
          </div>
        ) : (
          <Skeleton className="h-32 w-full" />
        )}
      </CardContent>
    </Card>
  )
}

function PreviewError({ error }: { error: unknown }) {
  const { t } = useTranslation()
  const issues = problemIssues(error)
  if (issues.length > 0) {
    return <p className="text-sm text-muted-foreground">{t('models.previewInvalid')}</p>
  }
  return <FormError error={error} />
}
