// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Design mode: create and edit the drill hierarchies of a document. A level is
 * added from the Dimensions list by a tap on its Add button or by dragging it
 * in; levels are reordered with the Up and Down buttons or by dragging. Every
 * control is at least 44 px and nothing needs hover.
 */

import { useQuery } from '@tanstack/react-query'
import { ArrowDown, ArrowUp, GripVertical, Plus, Trash2, X } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { modelsQueryOptions } from '@/api/semantic'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { buildFields } from '@/lib/query-builder'
import { cn } from '@/lib/utils'

import type { DragPayload } from './dnd'
import { dropRing, useDraggable, useDropTarget } from './dnd-context'
import {
  MAX_HIERARCHIES,
  MAX_LEVELS,
  addHierarchy,
  addLevel,
  hierarchiesOf,
  hierarchyReady,
  isLevel,
  moveLevel,
  removeHierarchy,
  removeLevel,
  renameHierarchy,
  type DocumentHierarchy,
} from './hierarchies'
import { MAX_NAME, parseQuery, type DocumentDefinition } from './model'
import { useCanQuery } from './use-results'

interface Dimension {
  ref: string
  label: string
  group: string
}

/** The dimensions a level can be: those of the semantic models (when the viewer may see them) and of the document's queries. */
function useDimensions(definition: DocumentDefinition): Dimension[] {
  const canQuery = useCanQuery()
  const models = useQuery({ ...modelsQueryOptions, enabled: canQuery })
  return useMemo(() => {
    const out = new Map<string, Dimension>()
    for (const f of buildFields(models.data ?? [])) {
      if (f.kind === 'dimension')
        out.set(f.ref, { ref: f.ref, label: f.label, group: f.modelLabel })
    }
    for (const q of definition.queries) {
      const parsed = parseQuery(q.query)
      if (parsed?.kind !== 'semantic') continue
      for (const d of parsed.dimensions ?? []) {
        if (!out.has(d.field)) {
          const [model = '', ...rest] = d.field.split('.')
          out.set(d.field, { ref: d.field, label: rest.join('.'), group: model })
        }
      }
    }
    return [...out.values()].filter((d) => isLevel(d.ref))
  }, [models.data, definition.queries])
}

const MAX_HEIGHT_NAME = MAX_NAME

export function HierarchiesDialog({
  definition,
  onCommit,
  onClose,
}: {
  definition: DocumentDefinition
  /** One undoable change of the definition. */
  onCommit: (d: DocumentDefinition) => void
  onClose: () => void
}) {
  const { t } = useTranslation()
  // Edited as a draft: a hierarchy needs two levels, so nothing is saved half done.
  const [draft, setDraft] = useState(definition)
  const list = hierarchiesOf(draft)
  const [selectedId, setSelectedId] = useState(list[0]?.id)
  const selected = list.find((h) => h.id === selectedId) ?? list[0]
  const dims = useDimensions(definition)
  const labelOf = useMemo(() => new Map(dims.map((d) => [d.ref, d])), [dims])
  const incomplete = list.filter((h) => !hierarchyReady(h))

  const [filter, setFilter] = useState('')
  const shown = dims.filter((d) =>
    `${d.group} ${d.label} ${d.ref}`.toLowerCase().includes(filter.trim().toLowerCase()),
  )

  const save = () => {
    if (incomplete.length > 0) return
    if (JSON.stringify(draft.hierarchies ?? []) !== JSON.stringify(definition.hierarchies ?? [])) {
      onCommit(draft)
    }
    onClose()
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent className="max-h-[94dvh] grid-rows-[auto_minmax(0,1fr)] overflow-hidden sm:max-w-4xl">
        <DialogHeader className="flex-row items-center gap-3 text-left">
          <div className="min-w-0 flex-1">
            <DialogTitle>{t('documents.hierarchies.title')}</DialogTitle>
            <DialogDescription>{t('documents.hierarchies.intro')}</DialogDescription>
          </div>
          <Button variant="outline" className="min-h-11" onClick={onClose}>
            {t('documents.cancel')}
          </Button>
          <Button className="min-h-11" disabled={incomplete.length > 0} onClick={save}>
            {t('documents.hierarchies.save')}
          </Button>
        </DialogHeader>
        <div className="grid min-h-0 gap-4 overflow-y-auto min-[760px]:grid-cols-[13rem_minmax(0,1fr)_16rem]">
          <nav aria-label={t('documents.hierarchies.list')} className="flex flex-col gap-2">
            <ul className="grid gap-1">
              {list.map((h) => (
                <li key={h.id}>
                  <button
                    type="button"
                    aria-current={h.id === selected?.id ? 'true' : undefined}
                    onClick={() => {
                      setSelectedId(h.id)
                    }}
                    className={cn(
                      'flex min-h-11 w-full touch-manipulation items-center gap-2 rounded-md border px-2 text-left text-sm outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50',
                      h.id === selected?.id
                        ? 'border-primary bg-primary/10 font-medium text-primary'
                        : 'hover:bg-accent',
                    )}
                  >
                    <span className="truncate">{h.name}</span>
                    {!hierarchyReady(h) && (
                      <span className="ml-auto shrink-0 text-xs text-destructive">
                        {t('documents.hierarchies.incompleteShort')}
                      </span>
                    )}
                  </button>
                </li>
              ))}
            </ul>
            <Button
              variant="outline"
              className="min-h-11 justify-start"
              disabled={list.length >= MAX_HIERARCHIES}
              onClick={() => {
                const r = addHierarchy(draft, t('documents.hierarchies.newName'))
                setDraft(r.definition)
                setSelectedId(r.id)
              }}
            >
              <Plus aria-hidden="true" />
              {t('documents.hierarchies.add')}
            </Button>
            <p className="text-xs text-muted-foreground">
              {t('documents.hierarchies.count', { used: list.length, max: MAX_HIERARCHIES })}
            </p>
          </nav>

          <div className="min-w-0">
            {selected ? (
              <HierarchyForm
                key={selected.id}
                hierarchy={selected}
                labelOf={(ref) => labelOf.get(ref)?.label ?? ref.split('.').slice(1).join('.')}
                onRename={(name) => {
                  setDraft((d) => renameHierarchy(d, selected.id, name))
                }}
                onMove={(from, to) => {
                  setDraft((d) => moveLevel(d, selected.id, from, to))
                }}
                onAdd={(field, at) => {
                  setDraft((d) => {
                    const added = addLevel(d, selected.id, field)
                    const h = hierarchiesOf(added).find((x) => x.id === selected.id)
                    const from = h?.levels.indexOf(field) ?? -1
                    return at === undefined || from < 0
                      ? added
                      : moveLevel(added, selected.id, from, at)
                  })
                }}
                onRemoveLevel={(field) => {
                  setDraft((d) => removeLevel(d, selected.id, field))
                }}
                onDelete={() => {
                  setDraft((d) => removeHierarchy(d, selected.id))
                  setSelectedId(undefined)
                }}
              />
            ) : (
              <div className="rounded-lg border border-dashed p-6 text-sm">
                <p className="font-medium">{t('documents.hierarchies.empty')}</p>
                <p className="mt-1 text-muted-foreground">{t('documents.hierarchies.emptyBody')}</p>
              </div>
            )}
            {incomplete.length > 0 && (
              <p role="status" className="mt-3 text-sm text-destructive">
                {t('documents.hierarchies.incomplete', { count: incomplete.length })}
              </p>
            )}
          </div>

          <section
            aria-label={t('documents.hierarchies.dimensions')}
            className="flex min-h-0 flex-col gap-2"
          >
            <h3 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
              {t('documents.hierarchies.dimensions')}
            </h3>
            <Input
              aria-label={t('documents.hierarchies.filter')}
              placeholder={t('documents.hierarchies.filter')}
              className="h-11"
              value={filter}
              onChange={(e) => {
                setFilter(e.target.value)
              }}
            />
            {shown.length === 0 ? (
              <p className="text-sm text-muted-foreground">
                {t('documents.hierarchies.noDimensions')}
              </p>
            ) : (
              <ul className="grid max-h-80 gap-1 overflow-y-auto">
                {shown.map((d) => (
                  <DimensionRow
                    key={d.ref}
                    dimension={d}
                    used={selected?.levels.includes(d.ref) ?? false}
                    canAdd={selected !== undefined && selected.levels.length < MAX_LEVELS}
                    onAdd={() => {
                      if (selected) setDraft((x) => addLevel(x, selected.id, d.ref))
                    }}
                  />
                ))}
              </ul>
            )}
          </section>
        </div>
      </DialogContent>
    </Dialog>
  )
}

function DimensionRow({
  dimension,
  used,
  canAdd,
  onAdd,
}: {
  dimension: Dimension
  used: boolean
  canAdd: boolean
  onAdd: () => void
}) {
  const { t } = useTranslation()
  const drag = useDraggable(
    { type: 'field', field: dimension.ref, from: 'tree' },
    dimension.label,
    !canAdd,
  )
  return (
    <li className="flex items-center gap-1 rounded-md border bg-card" {...drag}>
      <GripVertical aria-hidden="true" className="ml-1 size-4 shrink-0 text-muted-foreground" />
      <span className="min-w-0 flex-1 py-1 text-sm">
        <span className="block truncate">{dimension.label}</span>
        <span className="block truncate text-xs text-muted-foreground">{dimension.group}</span>
      </span>
      <Button
        variant="ghost"
        size="icon"
        className="size-11 shrink-0 touch-manipulation"
        disabled={used || !canAdd}
        aria-label={t('documents.hierarchies.addLevel', { name: dimension.label })}
        onPointerDown={(e) => {
          e.stopPropagation()
        }}
        onClick={onAdd}
      >
        <Plus aria-hidden="true" />
      </Button>
    </li>
  )
}

function HierarchyForm({
  hierarchy,
  labelOf,
  onRename,
  onMove,
  onAdd,
  onRemoveLevel,
  onDelete,
}: {
  hierarchy: DocumentHierarchy
  labelOf: (ref: string) => string
  onRename: (name: string) => void
  onMove: (from: number, to: number) => void
  onAdd: (field: string, at?: number) => void
  onRemoveLevel: (field: string) => void
  onDelete: () => void
}) {
  const { t } = useTranslation()
  const [name, setName] = useState(hierarchy.name)
  const last = hierarchy.levels.length - 1
  // A drop on a row lands before it (or after it in the lower half); the end zone appends.
  const drop = (p: DragPayload, index: number) => {
    if (p.type !== 'field') return
    const from = hierarchy.levels.indexOf(p.field)
    if (from >= 0) onMove(from, index)
    else onAdd(p.field, index)
  }
  return (
    <div className="grid gap-3">
      <div className="grid gap-1">
        <Label htmlFor="hierarchy-name">{t('documents.hierarchies.name')}</Label>
        <Input
          id="hierarchy-name"
          className="h-11"
          maxLength={MAX_HEIGHT_NAME}
          value={name}
          onChange={(e) => {
            setName(e.target.value)
          }}
          onBlur={() => {
            if (name.trim() !== '' && name !== hierarchy.name) onRename(name)
            else setName(hierarchy.name)
          }}
        />
      </div>
      <section aria-label={t('documents.hierarchies.levels')} className="grid gap-1">
        <h3 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
          {t('documents.hierarchies.levels')}
        </h3>
        <p className="text-xs text-muted-foreground">{t('documents.hierarchies.levelsHint')}</p>
        {hierarchy.levels.length === 0 ? (
          <EndZone
            empty
            onDrop={(p) => {
              drop(p, 0)
            }}
          />
        ) : (
          <ol className="grid gap-1">
            {hierarchy.levels.map((field, i) => (
              <LevelRow
                key={field}
                index={i}
                label={labelOf(field)}
                field={field}
                first={i === 0}
                last={i === last}
                onDrop={drop}
                onUp={() => {
                  onMove(i, i - 1)
                }}
                onDown={() => {
                  onMove(i, i + 2)
                }}
                onRemove={() => {
                  onRemoveLevel(field)
                }}
              />
            ))}
            <li>
              <EndZone
                onDrop={(p) => {
                  drop(p, hierarchy.levels.length)
                }}
              />
            </li>
          </ol>
        )}
      </section>
      <div>
        <Button variant="outline" className="min-h-11 text-destructive" onClick={onDelete}>
          <Trash2 aria-hidden="true" />
          {t('documents.hierarchies.delete')}
        </Button>
      </div>
    </div>
  )
}

function LevelRow({
  index,
  field,
  label,
  first,
  last,
  onDrop,
  onUp,
  onDown,
  onRemove,
}: {
  index: number
  field: string
  label: string
  first: boolean
  last: boolean
  onDrop: (p: DragPayload, index: number) => void
  onUp: () => void
  onDown: () => void
  onRemove: () => void
}) {
  const { t } = useTranslation()
  const drag = useDraggable({ type: 'field', field, from: 'result' }, label)
  const [ref, state] = useDropTarget<HTMLLIElement>({
    priority: 100,
    accepts: (p) => p.type === 'field' && p.field !== field,
    onDrop: (p, at, el) => {
      const r = el.getBoundingClientRect()
      onDrop(p, at.y > (r.top + r.bottom) / 2 ? index + 1 : index)
    },
  })
  return (
    <li
      ref={ref}
      className={cn('flex items-center gap-1 rounded-md border bg-card', dropRing(state))}
    >
      <span
        {...drag}
        className="flex min-h-11 min-w-11 touch-manipulation items-center justify-center"
      >
        <GripVertical aria-hidden="true" className="size-4 text-muted-foreground" />
      </span>
      <span className="w-5 shrink-0 text-xs text-muted-foreground tabular-nums">{index + 1}</span>
      <span className="min-w-0 flex-1 truncate text-sm">{label}</span>
      <Button
        variant="ghost"
        size="icon"
        className="size-11 shrink-0"
        disabled={first}
        aria-label={t('documents.hierarchies.up', { name: label })}
        onClick={onUp}
      >
        <ArrowUp aria-hidden="true" />
      </Button>
      <Button
        variant="ghost"
        size="icon"
        className="size-11 shrink-0"
        disabled={last}
        aria-label={t('documents.hierarchies.down', { name: label })}
        onClick={onDown}
      >
        <ArrowDown aria-hidden="true" />
      </Button>
      <Button
        variant="ghost"
        size="icon"
        className="size-11 shrink-0"
        aria-label={t('documents.hierarchies.removeLevel', { name: label })}
        onClick={onRemove}
      >
        <X aria-hidden="true" />
      </Button>
    </li>
  )
}

function EndZone({ empty, onDrop }: { empty?: boolean; onDrop: (p: DragPayload) => void }) {
  const { t } = useTranslation()
  const [ref, state] = useDropTarget<HTMLDivElement>({
    priority: 100,
    accepts: (p) => p.type === 'field',
    onDrop: (p) => {
      onDrop(p)
    },
  })
  return (
    <div
      ref={ref}
      className={cn(
        'flex min-h-11 items-center justify-center rounded-md border border-dashed px-2 text-xs text-muted-foreground',
        dropRing(state),
      )}
    >
      {empty ? t('documents.hierarchies.noLevels') : t('documents.hierarchies.dropHere')}
    </div>
  )
}
