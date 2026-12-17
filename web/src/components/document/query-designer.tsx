// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * The document query panel's designer: an object tree of the semantic models,
 * the result objects, the query filters, the query properties, a data preview
 * and a run button. Objects are dragged (pointer events, see dnd-react.tsx) or
 * added with the buttons on each row, so it works without a mouse.
 */

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  ArrowDown,
  ArrowUp,
  Calendar,
  Compass,
  Filter,
  GripVertical,
  Hash,
  Info,
  Layers,
  ListPlus,
  Play,
  Plus,
  RefreshCw,
  Search,
  Tag,
  X,
} from 'lucide-react'
import { useContext, useEffect, useId, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import {
  modelsQueryOptions,
  runSemanticQuery,
  type SemanticModel,
  type TimeGrain,
} from '@/api/semantic'
import { QueryError } from '@/components/admin/common'
import { FormError } from '@/components/auth/fields'
import { FreshnessBadge } from '@/components/explore/freshness-badge'
import { FreshnessRefresh } from '@/components/explore/freshness-refresh'
import { EmptyState } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'
import {
  MAX_LIMIT,
  buildFields,
  isTemporal,
  type BuilderField,
  type FilterOp,
  type SemanticQuery,
} from '@/lib/query-builder'
import {
  MAX_GROUP_DEPTH,
  addNode,
  addResult,
  clampLimit,
  fromPanelQuery,
  groupEntries,
  inputKind,
  isGroup,
  mapNode,
  modelOf,
  moveFilter,
  moveResult,
  newFilter,
  newGroup,
  objectTree,
  panelArity,
  panelOpsFor,
  parentIds,
  removeResult,
  resultRefs,
  runnable,
  setGrain,
  splitEntries,
  takesQueryScalar,
  takesQuerySource,
  toStoredQuery,
  withOp,
  withQuerySource,
  type GroupEntry,
  type GroupId,
  type GroupMode,
  type InputKind,
  type PanelFilter,
  type PanelGroup,
  type PanelNode,
  type PanelOp,
  type PanelState,
  type QueryFilterSource,
} from '@/lib/query-panel'
import { cn } from '@/lib/utils'
import { withModelFormats } from '@/viz/model-format'
import { Visualization } from '@/viz/Visualization'

import { AskAssistant } from './ask-assistant'
import { dropRing, useDraggable, useDropTarget } from './dnd-context'
import { hasQueryFilters, withoutQueryFilters } from './filter-query'
import type { FilterQueryChoice } from './filter-query-choices'
import {
  applyPrompts,
  compatiblePrompts,
  newPrompt,
  promptOpTakesList,
  promptTypeOf,
  type DocumentPrompt,
} from './prompts'
import { PromptsContext, resultKey } from './use-results'

const PREVIEW_SIZES = [10, 20, 50, 100] as const
const GROUP_ICON: Record<GroupId, typeof Tag> = {
  dimensions: Layers,
  details: Tag,
  time: Calendar,
  measures: Hash,
}

export interface QueryDesignerProps {
  initial?: SemanticQuery
  /** Called with the stored query after every change. */
  onQueryChange: (query: SemanticQuery) => void
  /** The document's prompts; with `onAddPrompt` a filter may take its value from one. */
  prompts?: readonly DocumentPrompt[]
  /** A prompt made on the fly for a filter ("Ask when opening"). */
  onAddPrompt?: (prompt: DocumentPrompt) => void
  /** The document's other queries a top-level filter may take its values from; none hides the option. */
  queryChoices?: readonly FilterQueryChoice[]
}

export function QueryDesigner({
  initial,
  onQueryChange,
  prompts,
  onAddPrompt,
  queryChoices,
}: QueryDesignerProps) {
  const { t } = useTranslation()
  const models = useQuery(modelsQueryOptions)
  const [state, setState] = useState<PanelState>(() => fromPanelQuery(initial))
  const [model, setModel] = useState<string | undefined>()
  const [search, setSearch] = useState('')
  const [announce, setAnnounce] = useState('')
  const fields = useMemo(() => buildFields(models.data ?? []), [models.data])
  const byRef = useMemo(() => new Map(fields.map((f) => [f.ref, f])), [fields])
  const chosen =
    model ?? modelOf(state, byRef) ?? (models.data?.length === 1 ? fields[0]?.model : undefined)

  if (models.isPending) return <Skeleton className="h-96 w-full" />
  if (models.isError) {
    return (
      <QueryError
        error={models.error}
        icon={Compass}
        title={t('builder.title')}
        permission="query.builder"
      />
    )
  }
  if (fields.length === 0) {
    return (
      <EmptyState icon={Layers} title={t('builder.noModelsTitle')}>
        {t('builder.noModelsBody')}
      </EmptyState>
    )
  }

  const commit = (next: PanelState, said?: string) => {
    setState(next)
    onQueryChange(toStoredQuery(next, byRef))
    if (said) setAnnounce(said)
  }
  const addToResults = (f: BuilderField, index?: number) => {
    if (resultRefs(state).includes(f.ref)) return
    commit(addResult(state, f, index), t('documents.queryPanel.addedResult', { name: f.label }))
  }
  const addAsFilter = (f: BuilderField, groupId?: string) => {
    commit(
      { ...state, filters: addNode(state.filters, newFilter(f), groupId) },
      t('documents.queryPanel.addedFilter', { name: f.label }),
    )
  }

  return (
    <div
      className="grid h-full min-h-0 gap-3 overflow-y-auto min-[1000px]:grid-cols-[minmax(15rem,19rem)_minmax(0,1fr)] min-[1000px]:overflow-visible"
      data-testid="query-designer"
    >
      <ObjectTree
        fields={fields}
        models={models.data.map((m) => ({
          name: m.model.name,
          label: m.model.label ?? m.model.name,
        }))}
        model={chosen}
        onModel={setModel}
        search={search}
        onSearch={setSearch}
        used={resultRefs(state)}
        onAddResult={(f) => {
          addToResults(f)
        }}
        onAddFilter={addAsFilter}
      />
      <div className="grid min-h-0 min-w-0 content-start gap-3 pr-1 min-[1000px]:overflow-y-auto">
        <AskAssistant
          onQuery={(query) => {
            commit(fromPanelQuery(query), t('documents.queryPanel.ask.applied'))
          }}
        />
        <div className="grid gap-3 min-[1300px]:grid-cols-2">
          <ResultObjects
            state={state}
            byRef={byRef}
            onAdd={addToResults}
            onChange={(next, said) => {
              commit(next, said)
            }}
          />
          <Properties state={state} byRef={byRef} onChange={commit} />
        </div>
        <QueryFilters
          state={state}
          byRef={byRef}
          prompts={onAddPrompt ? (prompts ?? []) : undefined}
          onAddPrompt={onAddPrompt}
          queryChoices={queryChoices}
          onAdd={addAsFilter}
          onChange={(filters, said) => {
            commit({ ...state, filters }, said)
          }}
        />
        <PreviewAndRun
          query={toStoredQuery(state, byRef)}
          models={models.data}
          limit={state.limit}
        />
      </div>
      <p role="status" className="sr-only">
        {announce}
      </p>
    </div>
  )
}

function Section({
  title,
  hint,
  children,
  className,
  ...rest
}: {
  title: string
  hint?: string
  children: React.ReactNode
  className?: string
} & React.HTMLAttributes<HTMLElement>) {
  const id = useId()
  return (
    <section
      aria-labelledby={id}
      className={cn('grid content-start gap-2 rounded-lg border bg-card p-3', className)}
      {...rest}
    >
      <div>
        <h3 id={id} className="text-sm font-semibold">
          {title}
        </h3>
        {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
      </div>
      {children}
    </section>
  )
}

function FieldIcon({
  field,
  ...props
}: { field: BuilderField } & React.ComponentProps<typeof Hash>) {
  if (field.kind === 'measure') return <Hash {...props} />
  return isTemporal(field) ? <Calendar {...props} /> : <Layers {...props} />
}

function KindIcon({ field }: { field: BuilderField }) {
  const { t } = useTranslation()
  return (
    <FieldIcon
      field={field}
      role="img"
      aria-label={t(
        field.kind === 'measure'
          ? 'documents.queryPanel.kindMeasure'
          : 'documents.queryPanel.kindDimension',
      )}
      className={cn(
        'size-4 shrink-0',
        field.kind === 'measure' ? 'text-amber-600' : 'text-sky-600',
      )}
    />
  )
}

/* ---------------------------------------------------------------- object tree */

function ObjectTree({
  fields,
  models,
  model,
  onModel,
  search,
  onSearch,
  used,
  onAddResult,
  onAddFilter,
}: {
  fields: readonly BuilderField[]
  models: { name: string; label: string }[]
  model: string | undefined
  onModel: (m: string | undefined) => void
  search: string
  onSearch: (s: string) => void
  used: string[]
  onAddResult: (f: BuilderField) => void
  onAddFilter: (f: BuilderField) => void
}) {
  const { t } = useTranslation()
  const groups = objectTree(fields, { model, search })
  return (
    <section
      aria-label={t('documents.queryPanel.objects')}
      className="flex max-h-96 min-h-0 flex-col gap-2 rounded-lg border bg-card p-3 min-[1000px]:max-h-none"
    >
      <div className="grid gap-1">
        <Label htmlFor="qp-model">{t('documents.queryPanel.model')}</Label>
        <NativeSelect
          id="qp-model"
          value={model ?? ''}
          onChange={(e) => {
            onModel(e.target.value || undefined)
          }}
        >
          {models.length > 1 && <option value="">{t('documents.queryPanel.allModels')}</option>}
          {models.map((m) => (
            <option key={m.name} value={m.name}>
              {m.label}
            </option>
          ))}
        </NativeSelect>
      </div>
      <div className="relative">
        <Label htmlFor="qp-find" className="sr-only">
          {t('documents.queryPanel.findObject')}
        </Label>
        <Search
          aria-hidden="true"
          className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted-foreground"
        />
        <Input
          id="qp-find"
          type="search"
          className="pl-9"
          placeholder={t('documents.queryPanel.findObject')}
          value={search}
          onChange={(e) => {
            onSearch(e.target.value)
          }}
        />
      </div>
      <p className="text-xs text-muted-foreground">{t('documents.queryPanel.dragHint')}</p>
      <div className="min-h-0 flex-1 overflow-y-auto" data-testid="object-tree">
        {groups.length === 0 && (
          <p className="p-2 text-sm text-muted-foreground">{t('documents.queryPanel.noMatch')}</p>
        )}
        {groups.map((g) => {
          const Icon = GROUP_ICON[g.id]
          return (
            <details key={g.id} open className="group mb-1">
              <summary className="flex min-h-11 cursor-pointer items-center gap-2 rounded-md px-1 text-sm font-medium select-none">
                <Icon aria-hidden="true" className="size-4 text-muted-foreground" />
                {t(`documents.queryPanel.group.${g.id}`)}
                <span className="ml-auto rounded-full bg-muted px-2 text-xs text-muted-foreground">
                  {g.fields.length}
                </span>
              </summary>
              <ul className="grid gap-0.5">
                {g.fields.map((f) => (
                  <ObjectRow
                    key={f.ref}
                    field={f}
                    inResults={used.includes(f.ref)}
                    showModel={!model}
                    onAddResult={onAddResult}
                    onAddFilter={onAddFilter}
                  />
                ))}
              </ul>
            </details>
          )
        })}
      </div>
    </section>
  )
}

function ObjectRow({
  field,
  inResults,
  showModel,
  onAddResult,
  onAddFilter,
}: {
  field: BuilderField
  inResults: boolean
  showModel: boolean
  onAddResult: (f: BuilderField) => void
  onAddFilter: (f: BuilderField) => void
}) {
  const { t } = useTranslation()
  const [open, setOpen] = useState(false)
  const drag = useDraggable({ type: 'field', field: field.ref, from: 'tree' }, field.label)
  const descId = useId()
  return (
    <li className="rounded-md hover:bg-accent/50">
      <div
        {...drag}
        data-testid={`object-${field.ref}`}
        className="flex min-h-11 cursor-grab touch-manipulation items-center gap-1 pl-1 select-none [-webkit-touch-callout:none]"
      >
        <GripVertical aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
        <KindIcon field={field} />
        <span className="min-w-0 flex-1 truncate text-sm" title={field.description}>
          {field.label}
          {showModel && (
            <span className="ml-1 text-xs text-muted-foreground">{field.modelLabel}</span>
          )}
        </span>
        <Button
          variant="ghost"
          size="icon"
          className="size-11 shrink-0"
          aria-expanded={open}
          aria-controls={descId}
          aria-label={t('documents.queryPanel.info', { name: field.label })}
          onClick={() => {
            setOpen((v) => !v)
          }}
        >
          <Info aria-hidden="true" />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          className="size-11 shrink-0"
          disabled={inResults}
          aria-label={t('documents.queryPanel.addToResults', { name: field.label })}
          onClick={() => {
            onAddResult(field)
          }}
        >
          <ListPlus aria-hidden="true" />
        </Button>
        <Button
          variant="ghost"
          size="icon"
          className="size-11 shrink-0"
          aria-label={t('documents.queryPanel.addAsFilter', { name: field.label })}
          onClick={() => {
            onAddFilter(field)
          }}
        >
          <Filter aria-hidden="true" />
        </Button>
      </div>
      {open && (
        <p id={descId} className="px-3 pb-2 text-xs text-muted-foreground">
          {field.description ?? t('documents.queryPanel.noDescription')}
          <span className="ml-1 font-mono">{field.ref}</span>
        </p>
      )}
    </li>
  )
}

/* -------------------------------------------------------------- result objects */

function ResultObjects({
  state,
  byRef,
  onAdd,
  onChange,
}: {
  state: PanelState
  byRef: ReadonlyMap<string, BuilderField>
  onAdd: (f: BuilderField, index?: number) => void
  onChange: (next: PanelState, said?: string) => void
}) {
  const { t } = useTranslation()
  const [zone, drop] = useDropTarget<HTMLDivElement>({
    accepts: (p) => p.type === 'field',
    onDrop: (p) => {
      const f = p.type === 'field' ? byRef.get(p.field) : undefined
      if (f) onAdd(f)
    },
  })
  const rows = [
    ...state.dimensions.map((d, i) => ({ ref: d.field, kind: 'dimension' as const, index: i })),
    ...state.measures.map((m, i) => ({ ref: m, kind: 'measure' as const, index: i })),
  ]
  return (
    <Section
      title={t('documents.queryPanel.results')}
      hint={t('documents.queryPanel.resultsHint')}
      data-testid="result-objects"
    >
      <div
        ref={zone}
        data-testid="result-zone"
        className={cn('grid min-h-24 content-start gap-1 rounded-md', dropRing(drop))}
      >
        {rows.length === 0 && (
          <p className="p-3 text-sm text-muted-foreground">
            {t('documents.queryPanel.resultsEmpty')}
          </p>
        )}
        <ol
          hidden={rows.length === 0}
          aria-label={t('documents.queryPanel.results')}
          className="grid gap-1"
        >
          {rows.map((r) => {
            const f = byRef.get(r.ref)
            if (!f) return null
            const count = r.kind === 'measure' ? state.measures.length : state.dimensions.length
            return (
              <ResultRow
                key={r.ref}
                field={f}
                index={r.index}
                count={count}
                onDropOn={(dragged, after) => {
                  const d = byRef.get(dragged)
                  if (!d) return
                  const to = r.index + (after ? 1 : 0)
                  const list =
                    d.kind === 'measure' ? state.measures : state.dimensions.map((x) => x.field)
                  const from = list.indexOf(d.ref)
                  if (d.kind !== r.kind) onAdd(d)
                  else if (from >= 0) onChange(moveResult(state, r.kind, from, to))
                  else onAdd(d, to)
                }}
                grain={state.dimensions.find((d) => d.field === r.ref)?.grain}
                onMove={(from, to) => {
                  onChange(moveResult(state, r.kind, from, to))
                }}
                onGrain={(g) => {
                  onChange(setGrain(state, r.ref, g))
                }}
                onRemove={() => {
                  onChange(
                    removeResult(state, r.ref),
                    t('documents.queryPanel.removedResult', { name: f.label }),
                  )
                }}
              />
            )
          })}
        </ol>
      </div>
    </Section>
  )
}

function ResultRow({
  field,
  index,
  count,
  grain,
  onDropOn,
  onMove,
  onGrain,
  onRemove,
}: {
  field: BuilderField
  index: number
  count: number
  grain: TimeGrain | undefined
  onDropOn: (dragged: string, after: boolean) => void
  onMove: (from: number, to: number) => void
  onGrain: (g: PanelState['dimensions'][number]['grain']) => void
  onRemove: () => void
}) {
  const { t } = useTranslation()
  const drag = useDraggable({ type: 'field', field: field.ref, from: 'result' }, field.label)
  const [ref, drop] = useDropTarget<HTMLLIElement>({
    priority: 1,
    accepts: (p) => p.type === 'field' && p.field !== field.ref,
    onDrop: (p, at, el) => {
      if (p.type !== 'field') return
      const r = el.getBoundingClientRect()
      onDropOn(p.field, at.y > (r.top + r.bottom) / 2)
    },
  })
  return (
    <li
      ref={ref}
      {...drag}
      data-testid={`result-${field.ref}`}
      className={cn(
        'flex min-h-11 touch-manipulation items-center gap-1 rounded-md border bg-background pl-1 select-none [-webkit-touch-callout:none]',
        dropRing(drop),
      )}
    >
      <GripVertical aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
      <KindIcon field={field} />
      <span className="min-w-0 flex-1 truncate text-sm">{field.label}</span>
      {isTemporal(field) && (
        <NativeSelect
          aria-label={t('builder.grainOf', { name: field.label })}
          className="w-28 shrink-0"
          value={grain ?? ''}
          onChange={(e) => {
            onGrain(field.grains.find((g) => g === e.target.value))
          }}
        >
          <option value="">{t('builder.rawValue')}</option>
          {field.grains.map((g) => (
            <option key={g} value={g}>
              {t(`builder.grain.${g}`)}
            </option>
          ))}
        </NativeSelect>
      )}
      <Button
        variant="ghost"
        size="icon"
        className="size-11 shrink-0"
        disabled={index === 0}
        aria-label={t('documents.queryPanel.moveEarlier', { name: field.label })}
        onClick={() => {
          onMove(index, index - 1)
        }}
      >
        <ArrowUp aria-hidden="true" />
      </Button>
      <Button
        variant="ghost"
        size="icon"
        className="size-11 shrink-0"
        disabled={index >= count - 1}
        aria-label={t('documents.queryPanel.moveLater', { name: field.label })}
        onClick={() => {
          onMove(index, index + 2)
        }}
      >
        <ArrowDown aria-hidden="true" />
      </Button>
      <Button
        variant="ghost"
        size="icon"
        className="size-11 shrink-0"
        aria-label={t('documents.queryPanel.removeResult', { name: field.label })}
        onClick={onRemove}
      >
        <X aria-hidden="true" />
      </Button>
    </li>
  )
}

/* --------------------------------------------------------------- query filters */

function QueryFilters({
  state,
  byRef,
  prompts,
  onAddPrompt,
  queryChoices,
  onAdd,
  onChange,
}: {
  state: PanelState
  byRef: ReadonlyMap<string, BuilderField>
  prompts?: readonly DocumentPrompt[]
  onAddPrompt?: (prompt: DocumentPrompt) => void
  queryChoices?: readonly FilterQueryChoice[]
  onAdd: (f: BuilderField, groupId?: string) => void
  onChange: (filters: PanelNode[], said?: string) => void
}) {
  const { t } = useTranslation()
  const [zone, drop] = useDropTarget<HTMLDivElement>({
    accepts: (p) => p.type === 'field',
    onDrop: (p) => {
      const f = p.type === 'field' ? byRef.get(p.field) : undefined
      if (f) onAdd(f)
    },
  })
  const groups = groupEntries(state.filters)
  const nameOf = (id: string) => {
    const g = groups.find((x) => x.id === id)
    return g ? t(`documents.queryPanel.groupName_${g.mode}`, { n: g.n }) : ''
  }
  const addGroup = (mode: GroupMode, into?: string) => {
    const g = newGroup(mode)
    const next = addNode(state.filters, g, into)
    const n = groupEntries(next).find((x) => x.id === g.id)
    onChange(
      next,
      t('documents.queryPanel.addedGroup', {
        name: t(`documents.queryPanel.groupName_${mode}`, { n: n?.n ?? 1 }),
      }),
    )
  }
  const ctx: NodeContext = {
    byRef,
    prompts,
    onAddPrompt,
    queryChoices,
    groups,
    nameOf,
    parents: parentIds(state.filters),
    onAdd,
    onChange: (id, next) => {
      onChange(mapNode(state.filters, id, () => next))
    },
    onRemove: (id) => {
      onChange(mapNode(state.filters, id, () => undefined))
    },
    onMove: (id, into) => {
      onChange(moveFilter(state.filters, id, into))
    },
    onAddGroup: addGroup,
  }
  return (
    <Section
      title={t('documents.queryPanel.filters')}
      hint={t('documents.queryPanel.filtersHint')}
      data-testid="query-filters"
    >
      <div
        ref={zone}
        data-testid="filter-zone"
        className={cn('grid min-h-20 content-start gap-2 rounded-md', dropRing(drop))}
      >
        {state.filters.length === 0 && (
          <p className="p-3 text-sm text-muted-foreground">
            {t('documents.queryPanel.filtersEmpty')}
          </p>
        )}
        <NodeList
          nodes={state.filters}
          depth={0}
          ctx={ctx}
          label={t('documents.queryPanel.filters')}
        />
      </div>
      <div className="flex flex-wrap gap-2">
        <Button
          variant="outline"
          className="min-h-11"
          onClick={() => {
            addGroup('or')
          }}
        >
          <Plus aria-hidden="true" />
          {t('documents.queryPanel.addGroupOr')}
        </Button>
        <Button
          variant="outline"
          className="min-h-11"
          onClick={() => {
            addGroup('and')
          }}
        >
          <Plus aria-hidden="true" />
          {t('documents.queryPanel.addGroupAnd')}
        </Button>
      </div>
    </Section>
  )
}

interface NodeContext {
  byRef: ReadonlyMap<string, BuilderField>
  prompts?: readonly DocumentPrompt[]
  onAddPrompt?: (prompt: DocumentPrompt) => void
  queryChoices?: readonly FilterQueryChoice[]
  groups: GroupEntry[]
  nameOf: (groupId: string) => string
  /** Parent group of every node; absent for top-level nodes. */
  parents: ReadonlyMap<string, string>
  onAdd: (f: BuilderField, groupId?: string) => void
  onChange: (id: string, next: PanelNode) => void
  onRemove: (id: string) => void
  onMove: (id: string, into: string | undefined) => void
  onAddGroup: (mode: GroupMode, into?: string) => void
}

function NodeList({
  nodes,
  depth,
  ctx,
  label,
}: {
  nodes: readonly PanelNode[]
  depth: number
  ctx: NodeContext
  label: string
}) {
  return (
    <ul hidden={nodes.length === 0} aria-label={label} className="grid gap-2">
      {nodes.map((n) => {
        if (isGroup(n)) return <GroupBox key={n.id} group={n} depth={depth + 1} ctx={ctx} />
        const field = ctx.byRef.get(n.field)
        if (!field) return null
        return (
          <FilterRow
            key={n.id}
            filter={n}
            field={field}
            prompts={ctx.prompts}
            onAddPrompt={ctx.onAddPrompt}
            queryChoices={ctx.queryChoices}
            groups={ctx.groups}
            nameOf={ctx.nameOf}
            parent={ctx.parents.get(n.id)}
            onMove={(into) => {
              ctx.onMove(n.id, into)
            }}
            onChange={(next) => {
              ctx.onChange(n.id, next)
            }}
            onRemove={() => {
              ctx.onRemove(n.id)
            }}
          />
        )
      })}
    </ul>
  )
}

/** An "Any of" or "All of" group: a box of filters with its own drop zone and 44 px controls. */
function GroupBox({ group, depth, ctx }: { group: PanelGroup; depth: number; ctx: NodeContext }) {
  const { t } = useTranslation()
  const name = ctx.nameOf(group.id)
  const [zone, drop] = useDropTarget<HTMLDivElement>({
    accepts: (p) => p.type === 'field',
    onDrop: (p) => {
      const f = p.type === 'field' ? ctx.byRef.get(p.field) : undefined
      if (f) ctx.onAdd(f, group.id)
    },
  })
  return (
    <li
      data-testid={`group-${group.id}`}
      data-mode={group.group}
      className="grid gap-2 rounded-md border-2 border-primary/40 bg-primary/5 p-2"
    >
      <div role="group" aria-label={name} className="flex flex-wrap items-center gap-2">
        <div
          role="group"
          aria-label={t('documents.queryPanel.groupMatch', { name })}
          className="flex rounded-md border bg-background p-0.5"
        >
          {(['or', 'and'] as const).map((mode) => (
            <Button
              key={mode}
              variant={group.group === mode ? 'default' : 'ghost'}
              className="min-h-11"
              aria-pressed={group.group === mode}
              onClick={() => {
                ctx.onChange(group.id, { ...group, group: mode })
              }}
            >
              {t(mode === 'or' ? 'documents.queryPanel.groupAny' : 'documents.queryPanel.groupAll')}
            </Button>
          ))}
        </div>
        <span className="min-w-0 flex-1 text-xs text-muted-foreground">
          {t(`documents.queryPanel.groupHint_${group.group}`)}
        </span>
        {depth < MAX_GROUP_DEPTH && (
          <Button
            variant="outline"
            className="min-h-11"
            onClick={() => {
              ctx.onAddGroup('or', group.id)
            }}
          >
            <Plus aria-hidden="true" />
            {t('documents.queryPanel.addGroupInside', { name })}
          </Button>
        )}
        <Button
          variant="ghost"
          size="icon"
          className="size-11 shrink-0"
          aria-label={t('documents.queryPanel.groupRemove', { name })}
          onClick={() => {
            ctx.onRemove(group.id)
          }}
        >
          <X aria-hidden="true" />
        </Button>
      </div>
      <div
        ref={zone}
        data-testid={`group-zone-${group.id}`}
        className={cn('grid min-h-14 content-start gap-2 rounded-md', dropRing(drop))}
      >
        {group.children.length === 0 && (
          <p className="p-2 text-sm text-muted-foreground">
            {t('documents.queryPanel.groupEmpty')}
          </p>
        )}
        <NodeList nodes={group.children} depth={depth} ctx={ctx} label={name} />
      </div>
    </li>
  )
}

/** The query (and column) a filter takes its values from, with what to expect when it runs. */
function FilterQuerySource({
  name,
  source,
  choices,
  scalar,
  onChange,
}: {
  name: string
  source: QueryFilterSource
  choices: readonly FilterQueryChoice[]
  /** The filter compares with one value instead of taking a list. */
  scalar: boolean
  onChange: (next: QueryFilterSource) => void
}) {
  const { t } = useTranslation()
  const chosen = choices.find((c) => c.query.id === source.query)
  return (
    <>
      <NativeSelect
        aria-label={t('documents.filterQuery.query', { name })}
        className="w-64"
        value={source.query}
        onChange={(e) => {
          // Another query has other columns: start again from its first.
          onChange({ query: e.target.value })
        }}
      >
        {!chosen && <option value={source.query}>{t('documents.filterQuery.missing')}</option>}
        {choices.map((c) => (
          <option key={c.query.id} value={c.query.id}>
            {c.query.name}
          </option>
        ))}
      </NativeSelect>
      <NativeSelect
        aria-label={t('documents.filterQuery.column', { name })}
        className="w-64"
        value={source.column ?? ''}
        onChange={(e) => {
          onChange(
            e.target.value
              ? { query: source.query, column: e.target.value }
              : { query: source.query },
          )
        }}
      >
        <option value="">{t('documents.filterQuery.firstColumn')}</option>
        {(chosen?.columns ?? []).map((c) => (
          <option key={c.name} value={c.name}>
            {c.name}
          </option>
        ))}
      </NativeSelect>
      <span className="flex min-h-11 items-center text-sm text-muted-foreground">
        {scalar
          ? t('documents.filterQuery.compareHint')
          : t('documents.filterQuery.hint', { max: 1000 })}
      </span>
    </>
  )
}

function opLabel(t: (k: string) => string, op: PanelOp): string {
  if (op === 'not_between') return t('documents.queryPanel.notBetween')
  if (op === 'ends_with') return t('documents.queryPanel.endsWith')
  return t(`builder.op.${op}`)
}

function FilterRow({
  filter,
  field,
  prompts,
  onAddPrompt,
  queryChoices,
  groups,
  nameOf,
  parent,
  onMove,
  onChange,
  onRemove,
}: {
  filter: PanelFilter
  field: BuilderField
  /** Present when the filter may take its value from a prompt. */
  prompts?: readonly DocumentPrompt[]
  onAddPrompt?: (prompt: DocumentPrompt) => void
  /** Present when a top-level filter may take its values from another query of the document. */
  queryChoices?: readonly FilterQueryChoice[]
  /** The groups of the query: the tap alternative to dragging a filter into one. */
  groups: readonly GroupEntry[]
  nameOf: (groupId: string) => string
  parent: string | undefined
  onMove: (into: string | undefined) => void
  onChange: (f: PanelFilter) => void
  onRemove: () => void
}) {
  const { t } = useTranslation()
  const tr = (k: string) => t(k as never)
  const kind = inputKind(field.type)
  const ar = panelArity(filter.op)
  const asks = filter.prompt !== undefined
  // Operators without a value take no prompt.
  const canAsk = prompts !== undefined && ar !== 'none'
  // Only top-level filters on "is one of" take the result of another query (the server checks the same).
  const ofQuery = filter.ofQuery
  const canQuery =
    queryChoices !== undefined &&
    queryChoices.length > 0 &&
    parent === undefined &&
    takesQuerySource(filter.op)
  const canCompare =
    queryChoices !== undefined &&
    queryChoices.length > 0 &&
    parent === undefined &&
    takesQueryScalar(filter.op)
  const compares = ofQuery !== undefined && takesQueryScalar(filter.op)
  const source = ofQuery ? (compares ? 'compare' : 'query') : asks ? 'prompt' : 'fixed'
  const typed = !asks && !ofQuery
  const multi = promptOpTakesList(filter.op)
  const ptype = promptTypeOf(field.type)
  const fitting = prompts ? compatiblePrompts(prompts, ptype, multi) : []
  const unbind = (f: PanelFilter, op: FilterOp = f.op) =>
    withOp({ ...f, prompt: undefined }, op, field.type)
  /** Binds to the first prompt that fits, or makes one named after the field. */
  const bind = (f: PanelFilter, id?: string) => {
    let pid = id ?? compatiblePrompts(prompts ?? [], ptype, promptOpTakesList(f.op))[0]?.id
    if (!pid) {
      const made = newPrompt(prompts ?? [], {
        label: field.label,
        type: ptype,
        multi: promptOpTakesList(f.op) || undefined,
      })
      if (!made) return f
      onAddPrompt?.(made)
      pid = made.id
    }
    return { ...f, prompt: pid, values: [] }
  }
  return (
    <li
      data-testid={`filter-${filter.id}`}
      className="grid items-start gap-2 rounded-md border bg-background p-2 min-[700px]:grid-cols-[minmax(6rem,9rem)_11rem_minmax(0,1fr)_auto]"
    >
      <span className="flex min-h-11 min-w-0 items-center gap-1 text-sm font-medium">
        <KindIcon field={field} />
        {field.label}
      </span>
      <NativeSelect
        aria-label={t('builder.filterOperator', { name: field.label })}
        className="w-full"
        value={filter.op}
        onChange={(e) => {
          const next = panelOpsFor(field.type).find((o) => o === e.target.value)
          if (!next) return
          // A prompt keeps the filter only when it fits the new operator; otherwise it asks again.
          const stays =
            asks &&
            panelArity(next) !== 'none' &&
            prompts?.find((p) => p.id === filter.prompt)?.multi === promptOpTakesList(next)
          onChange(stays ? { ...filter, op: next } : unbind(filter, next))
        }}
      >
        {panelOpsFor(field.type)
          .filter((o) => !compares || takesQueryScalar(o))
          .map((o) => (
            <option key={o} value={o}>
              {opLabel(tr, o)}
            </option>
          ))}
      </NativeSelect>
      <div className="flex min-w-0 flex-wrap items-start gap-2">
        {(canAsk || canQuery || canCompare || ofQuery) && (
          <NativeSelect
            aria-label={t('documents.prompts.filter.source', { name: field.label })}
            className="w-64"
            value={source}
            onChange={(e) => {
              const first = queryChoices?.[0]
              if (e.target.value === 'query' && first) {
                onChange(withQuerySource(filter, { query: first.query.id }))
              } else if (e.target.value === 'compare' && first) {
                onChange(withQuerySource(filter, { query: first.query.id }, 'compare'))
              } else if (e.target.value === 'prompt') {
                onChange(bind(withQuerySource(filter, undefined)))
              } else {
                onChange(unbind(withQuerySource(filter, undefined)))
              }
            }}
          >
            <option value="fixed">{t('documents.prompts.filter.fixed')}</option>
            {canAsk && <option value="prompt">{t('documents.prompts.filter.ask')}</option>}
            {(canCompare || source === 'compare') && (
              <option value="compare">{t('documents.filterQuery.sourceCompare')}</option>
            )}
            {(canQuery || source === 'query') && (
              <option value="query">
                {t(
                  filter.op === 'not_in'
                    ? 'documents.filterQuery.sourceNotIn'
                    : 'documents.filterQuery.sourceIn',
                )}
              </option>
            )}
          </NativeSelect>
        )}
        {ofQuery && (
          <FilterQuerySource
            name={field.label}
            source={ofQuery}
            choices={queryChoices ?? []}
            scalar={compares}
            onChange={(next) => {
              onChange({ ...filter, ofQuery: next })
            }}
          />
        )}
        {asks && (
          <>
            <NativeSelect
              aria-label={t('documents.prompts.filter.promptFor', { name: field.label })}
              className="w-64"
              value={filter.prompt}
              onChange={(e) => {
                if (e.target.value !== '+') {
                  onChange(bind(filter, e.target.value))
                  return
                }
                // A new prompt, even if another one fits.
                const made = newPrompt(prompts ?? [], {
                  label: field.label,
                  type: ptype,
                  multi: multi || undefined,
                })
                if (!made) return
                onAddPrompt?.(made)
                onChange({ ...filter, prompt: made.id, values: [] })
              }}
            >
              {!prompts?.some((p) => p.id === filter.prompt) && (
                <option value={filter.prompt}>{t('documents.prompts.filter.missing')}</option>
              )}
              {fitting.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.label}
                </option>
              ))}
              <option value="+">{t('documents.prompts.filter.newPrompt')}</option>
            </NativeSelect>
            <span className="flex min-h-11 items-center text-sm text-muted-foreground">
              {t('documents.prompts.filter.hint')}
            </span>
          </>
        )}
        {typed && ar === 'one' && (
          <ValueInput
            kind={kind}
            label={t('builder.filterValue', { name: field.label })}
            value={filter.values[0] ?? ''}
            onChange={(v) => {
              onChange({ ...filter, values: [v] })
            }}
          />
        )}
        {typed && ar === 'two' && (
          <>
            <ValueInput
              kind={kind}
              label={t('documents.queryPanel.valueFrom', { name: field.label })}
              value={filter.values[0] ?? ''}
              onChange={(v) => {
                onChange({ ...filter, values: [v, filter.values[1] ?? ''] })
              }}
            />
            <ValueInput
              kind={kind}
              label={t('documents.queryPanel.valueTo', { name: field.label })}
              value={filter.values[1] ?? ''}
              onChange={(v) => {
                onChange({ ...filter, values: [filter.values[0] ?? '', v] })
              }}
            />
          </>
        )}
        {typed && ar === 'many' && (
          <ListEditor
            kind={kind}
            name={field.label}
            values={filter.values}
            onChange={(values) => {
              onChange({ ...filter, values })
            }}
          />
        )}
        {ar === 'none' && (
          <span className="flex min-h-11 items-center text-sm text-muted-foreground">
            {t('documents.queryPanel.noValue')}
          </span>
        )}
      </div>
      <Button
        variant="ghost"
        size="icon"
        className="size-11 shrink-0"
        aria-label={t('builder.removeFilter', { name: field.label })}
        onClick={onRemove}
      >
        <X aria-hidden="true" />
      </Button>
      {groups.length > 0 && (
        <div className="flex flex-wrap items-center gap-2 min-[700px]:col-span-4">
          <Label htmlFor={`move-${filter.id}`} className="text-xs text-muted-foreground">
            {t('documents.queryPanel.moveTo', { name: field.label })}
          </Label>
          <NativeSelect
            id={`move-${filter.id}`}
            className="w-56"
            value={parent ?? ''}
            onChange={(e) => {
              onMove(e.target.value === '' ? undefined : e.target.value)
            }}
          >
            <option value="">{t('documents.queryPanel.topLevel')}</option>
            {groups.map((g) => (
              <option key={g.id} value={g.id}>
                {`${'– '.repeat(g.depth - 1)}${nameOf(g.id)}`}
              </option>
            ))}
          </NativeSelect>
        </div>
      )}
    </li>
  )
}

const HTML_TYPE: Record<InputKind, string> = {
  text: 'text',
  number: 'number',
  date: 'date',
  datetime: 'datetime-local',
  boolean: 'text',
}

/** A timestamp from a date-time field is written with seconds, which the API takes. */
const normalise = (kind: InputKind, v: string) =>
  kind === 'datetime' && v.length === 16 ? `${v}:00` : v

function ValueInput({
  kind,
  label,
  value,
  onChange,
}: {
  kind: InputKind
  label: string
  value: string
  onChange: (v: string) => void
}) {
  const { t } = useTranslation()
  if (kind === 'boolean') {
    return (
      <NativeSelect
        aria-label={label}
        className="w-36"
        value={value === 'false' ? 'false' : 'true'}
        onChange={(e) => {
          onChange(e.target.value)
        }}
      >
        <option value="true">{t('documents.queryPanel.true')}</option>
        <option value="false">{t('documents.queryPanel.false')}</option>
      </NativeSelect>
    )
  }
  return (
    <Input
      aria-label={label}
      type={HTML_TYPE[kind]}
      step={kind === 'number' ? 'any' : kind === 'datetime' ? 1 : undefined}
      inputMode={kind === 'number' ? 'decimal' : undefined}
      className="w-48 min-w-0 flex-1"
      value={value}
      onChange={(e) => {
        onChange(normalise(kind, e.target.value))
      }}
    />
  )
}

/** Values of an "is one of" filter: chips and one input; Enter, comma or paste adds. */
function ListEditor({
  kind,
  name,
  values,
  onChange,
}: {
  kind: InputKind
  name: string
  values: string[]
  onChange: (v: string[]) => void
}) {
  const { t } = useTranslation()
  const [draft, setDraft] = useState('')
  const add = (text: string) => {
    const entries = kind === 'text' || kind === 'number' ? splitEntries(text) : [text.trim()]
    const fresh = entries.filter((e) => e !== '' && !values.includes(normalise(kind, e)))
    if (fresh.length > 0) onChange([...values, ...fresh.map((e) => normalise(kind, e))])
    setDraft('')
  }
  return (
    <div
      role="group"
      aria-label={t('documents.queryPanel.listValues', { name })}
      className="grid min-w-0 flex-1 gap-1"
    >
      {values.length > 0 && (
        <ul className="flex flex-wrap gap-1">
          {values.map((v) => (
            <li key={v}>
              <Badge variant="secondary" className="min-h-9 gap-1 pr-0 text-sm">
                {v}
                <button
                  type="button"
                  aria-label={t('documents.queryPanel.removeValue', { value: v })}
                  className="grid min-h-11 min-w-11 place-items-center rounded-full outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
                  onClick={() => {
                    onChange(values.filter((x) => x !== v))
                  }}
                >
                  <X aria-hidden="true" className="size-3.5" />
                </button>
              </Badge>
            </li>
          ))}
        </ul>
      )}
      <div className="flex gap-1">
        <Input
          aria-label={t('documents.queryPanel.addValueTo', { name })}
          type={HTML_TYPE[kind]}
          step={kind === 'number' ? 'any' : kind === 'datetime' ? 1 : undefined}
          className="min-w-0 flex-1"
          value={draft}
          onChange={(e) => {
            if (kind === 'text' && e.target.value.includes(',')) add(e.target.value)
            else setDraft(e.target.value)
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault()
              add(draft)
            }
          }}
          onPaste={(e) => {
            const text = e.clipboardData.getData('text')
            if (/[,\n]/.test(text)) {
              e.preventDefault()
              add(text)
            }
          }}
        />
        <Button
          variant="outline"
          className="min-h-11"
          disabled={draft.trim() === ''}
          onClick={() => {
            add(draft)
          }}
        >
          <Plus aria-hidden="true" />
          {t('documents.queryPanel.addValue')}
        </Button>
      </div>
    </div>
  )
}

/* ------------------------------------------------------------------ properties */

function Properties({
  state,
  byRef,
  onChange,
}: {
  state: PanelState
  byRef: ReadonlyMap<string, BuilderField>
  onChange: (next: PanelState) => void
}) {
  const { t } = useTranslation()
  const keyOf = (ref: string, grain?: string) => `${ref}|${grain ?? ''}`
  const sortable = [
    ...state.dimensions.map((d) => ({ ref: d.field, grain: d.grain })),
    ...state.measures.map((ref) => ({ ref, grain: undefined })),
  ]
  const value = state.sort ? keyOf(state.sort.field, state.sort.grain) : ''
  return (
    <Section title={t('documents.queryPanel.properties')} data-testid="query-properties">
      <div className="grid gap-1">
        <Label htmlFor="qp-limit">{t('documents.queryPanel.maxRows')}</Label>
        <Input
          id="qp-limit"
          type="number"
          min={1}
          max={MAX_LIMIT}
          value={state.limit}
          onChange={(e) => {
            onChange({ ...state, limit: Number(e.target.value) })
          }}
          onBlur={() => {
            if (state.limit !== clampLimit(state.limit)) {
              onChange({ ...state, limit: clampLimit(state.limit) })
            }
          }}
        />
        <p className="text-xs text-muted-foreground">
          {t('documents.queryPanel.maxRowsHint', { max: MAX_LIMIT.toLocaleString() })}
        </p>
      </div>
      <div className="grid grid-cols-[minmax(0,1fr)_auto] gap-2">
        <div className="grid gap-1">
          <Label htmlFor="qp-sort">{t('builder.sortBy')}</Label>
          <NativeSelect
            id="qp-sort"
            value={value}
            onChange={(e) => {
              const found = sortable.find((s) => keyOf(s.ref, s.grain) === e.target.value)
              onChange({
                ...state,
                sort: found
                  ? {
                      field: found.ref,
                      ...(found.grain ? { grain: found.grain } : {}),
                      desc: state.sort?.desc ?? found.grain === undefined,
                    }
                  : undefined,
              })
            }}
          >
            <option value="">{t('builder.noSort')}</option>
            {sortable.map((s) => (
              <option key={keyOf(s.ref, s.grain)} value={keyOf(s.ref, s.grain)}>
                {byRef.get(s.ref)?.label ?? s.ref}
              </option>
            ))}
          </NativeSelect>
        </div>
        <div className="grid gap-1">
          <Label htmlFor="qp-dir">{t('builder.sortDirection')}</Label>
          <NativeSelect
            id="qp-dir"
            className="w-36"
            disabled={!state.sort}
            value={state.sort?.desc ? 'desc' : 'asc'}
            onChange={(e) => {
              if (state.sort)
                onChange({ ...state, sort: { ...state.sort, desc: e.target.value === 'desc' } })
            }}
          >
            <option value="desc">{t('builder.descending')}</option>
            <option value="asc">{t('builder.ascending')}</option>
          </NativeSelect>
        </div>
      </div>
      <div className="grid gap-1">
        <label className="flex min-h-11 items-center gap-3 text-sm">
          <input
            type="checkbox"
            className="size-5 accent-primary"
            checked={Boolean(state.distinct)}
            aria-describedby="qp-distinct-hint"
            onChange={(e) => {
              onChange({ ...state, distinct: e.target.checked })
            }}
          />
          {t('documents.queryPanel.distinct')}
        </label>
        <p id="qp-distinct-hint" className="text-xs text-muted-foreground">
          {state.measures.length > 0
            ? t('documents.queryPanel.distinctNeedsNoMeasures')
            : t('documents.queryPanel.distinctHint')}
        </p>
      </div>
    </Section>
  )
}

/* ------------------------------------------------------------ preview and run */

function PreviewAndRun({
  query: stored,
  models,
  limit,
}: {
  query: SemanticQuery
  models: SemanticModel[]
  limit: number
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const ps = useContext(PromptsContext)
  const [size, setSize] = useState<number>(20)
  // Filters that ask a prompt run with the answers given when the document opened.
  // Filters on the result of another query are resolved by the server from the saved document.
  const query = useMemo(
    () => withoutQueryFilters(applyPrompts(stored, ps.prompts, ps.answers)),
    [stored, ps.prompts, ps.answers],
  )
  const afterSaving = hasQueryFilters(stored)
  const can = runnable(query)
  const previewQuery = useMemo(() => ({ ...query, limit: size }), [query, size])
  const defs = models.map((m) => m.model)

  const preview = useQuery({
    queryKey: ['semantic', 'preview', previewQuery],
    queryFn: async ({ signal }) =>
      withModelFormats(await runSemanticQuery(previewQuery, signal), defs),
    enabled: can,
    retry: false,
    staleTime: 30_000,
  })
  const run = useMutation({
    mutationFn: async (q: SemanticQuery) => ({ q, raw: await runSemanticQuery(q) }),
    onSuccess: ({ q, raw }) => {
      // The blocks of the document read the same entry, so the query is not run twice.
      queryClient.setQueryData(resultKey({ kind: 'semantic', ...q }), withModelFormats(raw, defs))
    },
  })
  // A changed query makes the last run stale.
  const last = useRef(JSON.stringify(query))
  useEffect(() => {
    if (last.current !== JSON.stringify(query)) {
      last.current = JSON.stringify(query)
      run.reset()
    }
  }, [query, run])

  const done = run.data?.raw
  return (
    <Section title={t('documents.queryPanel.previewRun')} data-testid="query-preview">
      <div className="flex flex-wrap items-end gap-2">
        <div className="grid gap-1">
          <Label htmlFor="qp-preview-size">{t('documents.queryPanel.previewSize')}</Label>
          <NativeSelect
            id="qp-preview-size"
            className="w-32"
            value={size}
            onChange={(e) => {
              setSize(Number(e.target.value))
            }}
          >
            {PREVIEW_SIZES.map((n) => (
              <option key={n} value={n}>
                {n}
              </option>
            ))}
          </NativeSelect>
        </div>
        <Button
          variant="outline"
          className="min-h-11"
          disabled={!can || preview.isFetching}
          onClick={() => {
            void preview.refetch()
          }}
        >
          <RefreshCw aria-hidden="true" />
          {t('documents.queryPanel.refreshPreview')}
        </Button>
        <Button
          className="ml-auto min-h-11"
          disabled={!can || run.isPending}
          onClick={() => {
            run.mutate({ ...query, limit: clampLimit(limit) })
          }}
        >
          <Play aria-hidden="true" />
          {t('documents.queryPanel.run')}
        </Button>
      </div>
      <p className="text-xs text-muted-foreground">{t('documents.queryPanel.runHint')}</p>
      {afterSaving && (
        <p role="note" data-testid="filter-query-note" className="text-sm text-muted-foreground">
          {t('documents.filterQuery.adHoc')}
        </p>
      )}
      {run.isPending && (
        <p role="status" className="text-sm text-muted-foreground">
          {t('builder.running')}
        </p>
      )}
      {run.isError && <FormError error={run.error} />}
      {done && (
        <p
          role="status"
          data-testid="run-summary"
          className="flex flex-wrap items-center gap-2 rounded-md bg-muted/50 p-2 text-sm"
        >
          <strong>{t('documents.queryPanel.ranTitle')}</strong>
          {t('sql.summary', { count: done.rowCount, ms: done.durationMs ?? 0 })}
          <Badge variant={done.cached ? 'secondary' : 'outline'}>
            {done.cached ? t('sql.cached') : t('documents.queryPanel.fresh')}
          </Badge>
          <FreshnessBadge freshness={done.freshness} />
          <FreshnessRefresh
            freshness={done.freshness}
            className="min-h-11"
            label={t('documents.queryPanel.refreshExtract')}
          />
          {done.truncated && <Badge variant="outline">{t('sql.truncated')}</Badge>}
        </p>
      )}
      {!can && <p className="text-sm text-muted-foreground">{t('builder.emptyBody')}</p>}
      {can && preview.isError && <FormError error={preview.error} />}
      {can && preview.isPending && (
        <p role="status" className="text-sm text-muted-foreground">
          {t('builder.running')}
        </p>
      )}
      {can && preview.data && (
        <div className="grid gap-1">
          <p role="status" className="text-sm text-muted-foreground">
            {t('documents.queryPanel.previewSummary', {
              count: preview.data.rowCount,
              size,
            })}
          </p>
          <div className="overflow-x-auto rounded-md border" data-testid="preview-table">
            <Visualization
              result={preview.data}
              type="table"
              height={Math.min(360, 80 + size * 8)}
            />
          </div>
        </div>
      )}
    </Section>
  )
}
