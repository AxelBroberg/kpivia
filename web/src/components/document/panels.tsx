// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { GripVertical, Pencil, Plus, Trash2, X } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

import { insertIndex, type DragPayload } from './dnd'
import { dropRing, useDraggable, useDropTarget } from './dnd-context'
import { kindLabel, parseSpec, specValue, tl } from './labels'
import {
  CELL_KINDS,
  CHART_KINDS,
  TABLE_KINDS,
  type BlockSpec,
  type DocumentBlock,
  type TreeNode,
} from './model'
import { type DataObject } from './objects'
import { readSlots, slotsFor, slotTakes, type Classify, type SlotDef, type SlotId } from './slots'

export const TURN_INTO_ID = 'document-turn-into'

function Section({
  title,
  children,
  className,
}: {
  title: string
  children: React.ReactNode
  className?: string
}) {
  return (
    <section className={cn('grid gap-2 border-b p-3', className)}>
      <h2 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
        {title}
      </h2>
      {children}
    </section>
  )
}

interface InspectorProps {
  block: DocumentBlock | undefined
  tree: TreeNode | undefined
  selectedId: string | undefined
  selectedSectionId: string | undefined
  instantApply: boolean
  readOnly: boolean
  onInstantApply: (v: boolean) => void
  onTurnInto: (spec: BlockSpec) => void
  onSelectBlock: (id: string) => void
  onSelectSection: (id: string) => void
  onSelectReport: () => void
  /** Labels of the assigned objects by result column name. */
  objectLabel: (field: string) => string
  /** The objects of the selected query, for the add menus of the slots. */
  objects: readonly DataObject[]
  queryId: string | undefined
  classify: Classify
  /** An object or slot item was dropped (or picked) into a slot, at an insertion index. */
  onPutField: (slot: SlotId, payload: DragPayload, index?: number) => void
  onRemoveField: (field: string) => void
  /** A block was dropped at an insertion index of the stack order (back to front). */
  onReorderBlock: (blockId: string, toIndex: number) => void
  onRemoveBlock: (blockId: string) => void
}

/** Turn into, data assignment, document structure and format, for the selected block. */
export function Inspector({
  block,
  tree,
  selectedId,
  selectedSectionId,
  instantApply,
  readOnly,
  onInstantApply,
  onTurnInto,
  onSelectBlock,
  onSelectSection,
  onSelectReport,
  objectLabel,
  objects,
  queryId,
  classify,
  onPutField,
  onRemoveField,
  onReorderBlock,
  onRemoveBlock,
}: InspectorProps) {
  const { t } = useTranslation()
  const applyId = useId()
  return (
    <div className="flex min-h-0 flex-col overflow-y-auto">
      <Section title={t('documents.panel.turnInto')}>
        <NativeSelect
          id={TURN_INTO_ID}
          aria-label={t('documents.panel.turnInto')}
          disabled={!block || readOnly}
          value={block ? specValue(block) : ''}
          onChange={(e) => {
            const spec = parseSpec(e.target.value)
            if (spec) onTurnInto(spec)
          }}
        >
          {!block && <option value="">{t('documents.panel.turnIntoNone')}</option>}
          {(
            [
              ['table', TABLE_KINDS],
              ['chart', CHART_KINDS],
              ['cell', CELL_KINDS],
            ] as const
          ).map(([type, kinds]) => (
            <optgroup key={type} label={tl(`documents.type.${type}`)}>
              {kinds.map((kind) => (
                <option key={kind} value={specValue({ type, kind })}>
                  {kindLabel(kind)}
                </option>
              ))}
            </optgroup>
          ))}
        </NativeSelect>
      </Section>
      <Section title={t('documents.panel.assignment')}>
        <div role="group" aria-label={t('documents.panel.assignment')} className="grid gap-2">
          {!block ? (
            <p className="rounded-md border border-dashed p-3 text-sm text-muted-foreground">
              {t('documents.panel.assignmentNone')}
            </p>
          ) : slotsFor(block).length === 0 ? (
            <p className="rounded-md border border-dashed p-3 text-sm text-muted-foreground">
              {t('documents.panel.assignmentCell')}
            </p>
          ) : (
            slotsFor(block).map((def) => (
              <SlotZone
                key={def.id}
                def={def}
                block={block}
                items={readSlots(block, classify)[def.id] ?? []}
                readOnly={readOnly}
                objects={objects}
                queryId={queryId}
                classify={classify}
                objectLabel={objectLabel}
                onPut={onPutField}
                onRemove={onRemoveField}
              />
            ))
          )}
        </div>
        <label htmlFor={applyId} className="flex min-h-11 items-center gap-3 text-sm">
          <input
            id={applyId}
            type="checkbox"
            className="size-5 accent-primary"
            checked={instantApply}
            onChange={(e) => {
              onInstantApply(e.target.checked)
            }}
          />
          {t('documents.panel.instantApply')}
        </label>
      </Section>
      <Section title={t('documents.panel.structure')}>
        {tree && (
          <ul className="grid gap-0.5 text-sm" aria-label={t('documents.panel.structure')}>
            <li>
              <TreeButton
                depth={0}
                selected={!selectedId && !selectedSectionId}
                onClick={onSelectReport}
              >
                {t('documents.panel.structureReport', { name: tree.label })}
              </TreeButton>
              <TreeRows
                nodes={tree.children}
                selectedId={selectedId}
                selectedSectionId={selectedSectionId}
                readOnly={readOnly}
                onSelectBlock={onSelectBlock}
                onSelectSection={onSelectSection}
                onReorder={onReorderBlock}
                onRemove={onRemoveBlock}
              />
            </li>
          </ul>
        )}
      </Section>
      <Section title={t('documents.panel.format')} className="border-b-0">
        {/* Filled by the shared FormatPanel (web/src/components/format) in a later change. */}
        <p
          data-testid="format-slot"
          className="rounded-md border border-dashed p-3 text-sm text-muted-foreground"
        >
          {t('documents.panel.formatSlot')}
        </p>
      </Section>
    </div>
  )
}

const slotLabel = (block: Pick<DocumentBlock, 'kind'>, id: SlotId) =>
  id === 'fields' ? tl(`documents.slot.fields.${block.kind}`) : tl(`documents.slot.${id}`)

/** The kind of what a drag carries, for slots that take only dimensions or only measures. */
function kindOfPayload(p: DragPayload, block: DocumentBlock, classify: Classify) {
  if (p.type === 'object') return classify(p.queryId, p.field)
  if ((p.type === 'slot' || p.type === 'column') && block.queryId) {
    return classify(block.queryId, p.field)
  }
  return undefined
}

/** A named drop zone of the data assignment: its objects in order, each draggable and removable. */
function SlotZone({
  def,
  block,
  items,
  readOnly,
  objects,
  queryId,
  classify,
  objectLabel,
  onPut,
  onRemove,
}: {
  def: SlotDef
  block: DocumentBlock
  items: string[]
  readOnly: boolean
  objects: readonly DataObject[]
  queryId: string | undefined
  classify: Classify
  objectLabel: (field: string) => string
  onPut: (slot: SlotId, payload: DragPayload, index?: number) => void
  onRemove: (field: string) => void
}) {
  const { t } = useTranslation()
  const name = slotLabel(block, def.id)
  const accepts = (p: DragPayload) =>
    (p.type === 'object' ||
      ((p.type === 'slot' || p.type === 'column') && p.blockId === block.id)) &&
    slotTakes(def, kindOfPayload(p, block, classify))
  const [dropRef, drop] = useDropTarget<HTMLDivElement>({
    disabled: readOnly,
    accepts,
    onDrop: (p) => {
      onPut(def.id, p, items.length)
    },
  })
  const addable = objects.filter(
    (o) => !items.includes(o.name) && (def.accepts === 'any' || def.accepts === o.kind),
  )
  return (
    <div
      ref={dropRef}
      role="group"
      aria-label={name}
      data-testid={`slot-${def.id}`}
      className={cn('grid gap-1 rounded-md border bg-muted/20 p-2', dropRing(drop))}
    >
      <div className="flex items-center justify-between text-xs font-semibold">
        <span>{name}</span>
        <span className="rounded-full bg-muted px-2 py-0.5 text-muted-foreground">
          {Number.isFinite(def.max)
            ? t('documents.panel.slotCountMax', { n: items.length, max: def.max })
            : t('documents.panel.slotCount', { n: items.length })}
        </span>
      </div>
      {items.length === 0 ? (
        <p className="rounded-md border border-dashed p-2 text-xs text-muted-foreground">
          {t(
            def.accepts === 'measure'
              ? 'documents.panel.slotEmptyMeasure'
              : def.accepts === 'dimension'
                ? 'documents.panel.slotEmptyDimension'
                : 'documents.panel.slotEmpty',
          )}
        </p>
      ) : (
        <ul aria-label={name} className="grid gap-1">
          {items.map((f, i) => (
            <SlotItem
              key={f}
              def={def}
              block={block}
              field={f}
              index={i}
              label={objectLabel(f)}
              readOnly={readOnly}
              accepts={accepts}
              onPut={onPut}
              onRemove={onRemove}
            />
          ))}
        </ul>
      )}
      {!readOnly && queryId && (
        <NativeSelect
          className="h-11"
          aria-label={t('documents.panel.slotAdd', { slot: name })}
          value=""
          disabled={addable.length === 0}
          onChange={(e) => {
            const field = e.target.value
            if (field) onPut(def.id, { type: 'object', queryId, field }, items.length)
          }}
        >
          <option value="">{t('documents.panel.slotAddPlaceholder')}</option>
          {addable.map((o) => (
            <option key={o.name} value={o.name}>
              {o.label}
            </option>
          ))}
        </NativeSelect>
      )}
    </div>
  )
}

function SlotItem({
  def,
  block,
  field,
  index,
  label,
  readOnly,
  accepts,
  onPut,
  onRemove,
}: {
  def: SlotDef
  block: DocumentBlock
  field: string
  index: number
  label: string
  readOnly: boolean
  accepts: (p: DragPayload) => boolean
  onPut: (slot: SlotId, payload: DragPayload, index?: number) => void
  onRemove: (field: string) => void
}) {
  const { t } = useTranslation()
  const drag = useDraggable(
    { type: 'slot', blockId: block.id, slot: def.id, field },
    label,
    readOnly,
  )
  const [dropRef, drop] = useDropTarget<HTMLLIElement>({
    disabled: readOnly,
    priority: 1,
    accepts: (p) => accepts(p) && !(p.type === 'slot' && p.field === field),
    onDrop: (p, at, el) => {
      const r = el.getBoundingClientRect()
      const after = at.y > (r.top + r.bottom) / 2
      onPut(def.id, p, after ? index + 1 : index)
    },
  })
  return (
    <li
      ref={dropRef}
      {...drag}
      className={cn(
        'flex min-h-11 touch-manipulation items-center gap-1 rounded-md bg-card pl-1 select-none [-webkit-touch-callout:none]',
        !readOnly && 'cursor-grab',
        dropRing(drop),
      )}
    >
      <GripVertical aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
      <span className="min-w-0 flex-1 truncate text-sm">{label}</span>
      <Button
        variant="ghost"
        size="icon"
        className="size-11 shrink-0"
        disabled={readOnly}
        aria-label={t('documents.panel.assignmentRemove', { name: label })}
        onClick={() => {
          onRemove(field)
        }}
      >
        <X aria-hidden="true" />
      </Button>
    </li>
  )
}

/** Blocks and sections of the report: select, drag to reorder the stack, delete. */
function TreeRows({
  nodes,
  selectedId,
  selectedSectionId,
  readOnly,
  onSelectBlock,
  onSelectSection,
  onReorder,
  onRemove,
}: {
  nodes: TreeNode[]
  selectedId: string | undefined
  selectedSectionId: string | undefined
  readOnly: boolean
  onSelectBlock: (id: string) => void
  onSelectSection: (id: string) => void
  onReorder: (blockId: string, toIndex: number) => void
  onRemove: (blockId: string) => void
}) {
  const { t } = useTranslation()
  const blocks = nodes.filter((n) => n.kind === 'block')
  return (
    <ul className="grid gap-0.5">
      {nodes.map((n) =>
        n.kind === 'block' ? (
          <TreeBlockRow
            key={`block:${n.id}`}
            id={n.id}
            index={blocks.findIndex((b) => b.id === n.id)}
            label={`${kindLabel(n.block.kind)} (${n.id})`}
            selected={n.id === selectedId}
            readOnly={readOnly}
            onSelect={onSelectBlock}
            onReorder={onReorder}
            onRemove={onRemove}
          />
        ) : (
          <li key={`section:${n.id}`}>
            <TreeButton
              depth={1}
              selected={n.id === selectedSectionId}
              onClick={() => {
                onSelectSection(n.id)
              }}
            >
              {t('documents.panel.structureSection', { dimension: n.label })}
            </TreeButton>
          </li>
        ),
      )}
    </ul>
  )
}

function TreeBlockRow({
  id,
  index,
  label,
  selected,
  readOnly,
  onSelect,
  onReorder,
  onRemove,
}: {
  id: string
  index: number
  label: string
  selected: boolean
  readOnly: boolean
  onSelect: (id: string) => void
  onReorder: (blockId: string, toIndex: number) => void
  onRemove: (blockId: string) => void
}) {
  const { t } = useTranslation()
  const drag = useDraggable({ type: 'tree', blockId: id }, label, readOnly)
  const [dropRef, drop] = useDropTarget<HTMLLIElement>({
    disabled: readOnly,
    accepts: (p) => p.type === 'tree' && p.blockId !== id,
    onDrop: (p, at, el) => {
      if (p.type !== 'tree') return
      const r = el.getBoundingClientRect()
      const after = insertIndex([r], at, 'y') === 1
      onReorder(p.blockId, after ? index + 1 : index)
    },
  })
  return (
    <li
      ref={dropRef}
      {...drag}
      className={cn(
        'flex items-center rounded-md select-none [-webkit-touch-callout:none]',
        !readOnly && 'cursor-grab',
        dropRing(drop),
      )}
    >
      <GripVertical aria-hidden="true" className="ml-1 size-4 shrink-0 text-muted-foreground" />
      <TreeButton
        depth={0}
        selected={selected}
        onClick={() => {
          onSelect(id)
        }}
      >
        {label}
      </TreeButton>
      <Button
        variant="ghost"
        size="icon"
        className="size-11 shrink-0"
        disabled={readOnly}
        aria-label={t('documents.panel.structureDelete', { name: label })}
        onClick={() => {
          onRemove(id)
        }}
      >
        <Trash2 aria-hidden="true" />
      </Button>
    </li>
  )
}

function TreeButton({
  depth,
  selected,
  onClick,
  children,
}: {
  depth: 0 | 1
  selected: boolean
  onClick: () => void
  children: React.ReactNode
}) {
  return (
    <button
      type="button"
      aria-current={selected ? 'true' : undefined}
      onClick={onClick}
      className={cn(
        'flex min-h-11 w-full min-w-0 flex-1 touch-manipulation items-center rounded-md px-2 text-left outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50',
        depth === 1 && 'pl-6',
        selected ? 'bg-primary/10 font-medium text-primary' : 'hover:bg-accent',
      )}
    >
      <span className="truncate">{children}</span>
    </button>
  )
}

interface ObjectsPanelProps {
  queries: readonly { id: string; name: string }[]
  queryId: string | undefined
  objects: readonly DataObject[]
  /** The selected query is running or has no result yet. */
  status: 'idle' | 'loading' | 'error' | 'ready'
  readOnly: boolean
  onSelectQuery: (id: string) => void
  onAdd: (object: DataObject) => void
  /** Absent when the caller may not edit queries (no query builder). */
  onEditQueries?: () => void
}

/** Dimensions and measures of the selected query: search, tap to add, drag onto the page, a block or a slot. */
export function ObjectsPanel({
  queries,
  queryId,
  objects,
  status,
  readOnly,
  onSelectQuery,
  onAdd,
  onEditQueries,
}: ObjectsPanelProps) {
  const { t } = useTranslation()
  const [search, setSearch] = useState('')
  const needle = search.trim().toLowerCase()
  const shown = objects.filter(
    (o) =>
      needle === '' ||
      o.label.toLowerCase().includes(needle) ||
      o.name.toLowerCase().includes(needle),
  )
  return (
    <div className="flex min-h-0 flex-col">
      <div className="grid gap-2 border-b p-3">
        {onEditQueries && (
          <Button variant="outline" className="min-h-11 justify-start" onClick={onEditQueries}>
            <Pencil aria-hidden="true" />
            {t('documents.objects.editQueries')}
          </Button>
        )}
        {queries.length > 1 && (
          <NativeSelect
            aria-label={t('documents.queries.title')}
            value={queryId ?? ''}
            onChange={(e) => {
              onSelectQuery(e.target.value)
            }}
          >
            {queries.map((q) => (
              <option key={q.id} value={q.id}>
                {q.name}
              </option>
            ))}
          </NativeSelect>
        )}
      </div>
      <Tabs defaultValue="dimensions" className="min-h-0 gap-0">
        <TabsList variant="line" className="w-full justify-start gap-0 border-b px-1">
          <TabsTrigger value="dimensions" className="min-h-11 flex-1 px-1 text-xs">
            {t('documents.objects.dimensions')}
          </TabsTrigger>
          <TabsTrigger value="measures" className="min-h-11 flex-1 px-1 text-xs">
            {t('documents.objects.measures')}
          </TabsTrigger>
        </TabsList>
        <div className="border-b p-3">
          <Input
            type="search"
            aria-label={t('documents.objects.find')}
            placeholder={t('documents.objects.find')}
            className="h-11"
            value={search}
            disabled={objects.length === 0}
            onChange={(e) => {
              setSearch(e.target.value)
            }}
          />
        </div>
        <p className="border-b px-3 py-2 text-xs text-muted-foreground">
          {t('documents.objects.dragHint')}
        </p>
        {(['dimensions', 'measures'] as const).map((tab) => {
          const kind = tab === 'dimensions' ? 'dimension' : 'measure'
          const list = shown.filter((o) => o.kind === kind)
          return (
            <TabsContent key={tab} value={tab} className="p-2">
              {objects.length === 0 ? (
                <div className="p-2">
                  <p className="text-sm font-medium">
                    {status === 'loading'
                      ? t('documents.objects.loading')
                      : status === 'error'
                        ? t('documents.objects.error')
                        : t('documents.objects.none')}
                  </p>
                  {status === 'idle' && (
                    <p className="mt-1 text-sm text-muted-foreground">
                      {t('documents.objects.noneBody')}
                    </p>
                  )}
                </div>
              ) : list.length === 0 ? (
                <p className="p-2 text-sm text-muted-foreground">{t('documents.objects.none')}</p>
              ) : (
                <ul className="grid gap-0.5" aria-label={t(`documents.objects.${tab}`)}>
                  {list.map((o) => (
                    <li key={o.name}>
                      <ObjectItem object={o} queryId={queryId} readOnly={readOnly} onAdd={onAdd} />
                    </li>
                  ))}
                </ul>
              )}
            </TabsContent>
          )
        })}
      </Tabs>
    </div>
  )
}

/** One dimension or measure: drag it onto the page, a block or a slot, or tap to add it to the selected block. */
function ObjectItem({
  object: o,
  queryId,
  readOnly,
  onAdd,
}: {
  object: DataObject
  queryId: string | undefined
  readOnly: boolean
  onAdd: (object: DataObject) => void
}) {
  const { t } = useTranslation()
  const drag = useDraggable(
    { type: 'object', queryId: queryId ?? '', field: o.name },
    o.label,
    readOnly || queryId === undefined,
  )
  return (
    <button
      type="button"
      disabled={readOnly}
      aria-label={t('documents.objects.add', { name: o.label })}
      {...drag}
      onClick={() => {
        onAdd(o)
      }}
      className="flex min-h-11 w-full touch-manipulation items-center gap-2 rounded-md px-2 text-left text-sm outline-none select-none [-webkit-touch-callout:none] hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:opacity-50"
    >
      <GripVertical aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
      <span className="min-w-0 flex-1 truncate">{o.label}</span>
      <Plus aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
    </button>
  )
}
