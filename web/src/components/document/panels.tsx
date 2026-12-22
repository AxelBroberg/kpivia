// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import {
  ChevronDown,
  ChevronRight,
  GripVertical,
  Sigma,
  Layers,
  Link2,
  Pencil,
  Plus,
  Trash2,
  X,
} from 'lucide-react'
import { lazy, Suspense, useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

import { SectionPanel, SortRankPanel } from './analyse-panel'
import type { BlockFormat } from './block-format'
import type { FormatTarget } from './format-section'
import { insertIndex, isObjectDrag, type DragPayload } from './dnd'
import { dropRing, useDraggable, useDropTarget } from './dnd-context'
import { kindLabel, parseSpec, specValue, tl } from './labels'
import {
  CELL_KINDS,
  CHART_KINDS,
  TABLE_KINDS,
  type BlockSpec,
  type DocumentBlock,
  type DocumentSection,
  type TreeNode,
} from './model'
import { isMergedItem, type MergeKey } from './merge'
import type { Ranking, SortDir, SortSpec } from './shape'
import { type DataObject } from './objects'
import { readSlots, slotsFor, slotTakes, type Classify, type SlotDef, type SlotId } from './slots'
import { isVariableItem, variableIdOf, variableItem, type Variable } from './variables'

export const TURN_INTO_ID = 'document-turn-into'

// The shared format panels are only needed once a block is formatted: not in the entry chunk.
const BlockFormatSection = lazy(() => import('./format-section'))

const NO_VARIABLES: readonly Variable[] = []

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
  /** The merged dimensions of the document, and the name of a query by id. */
  mergeKeys: readonly MergeKey[]
  queryName: (queryId: string) => string
  classify: Classify
  /** An object or slot item was dropped (or picked) into a slot, at an insertion index. */
  onPutField: (slot: SlotId, payload: DragPayload, index?: number) => void
  onRemoveField: (field: string) => void
  /** A block was dropped at an insertion index of the stack order (back to front). */
  onReorderBlock: (blockId: string, toIndex: number) => void
  onRemoveBlock: (blockId: string) => void
  /** A block was dropped on a section (or on the report, `undefined`) in the structure, or picked in its select. */
  onMoveToSection: (blockId: string, sectionId: string | undefined) => void
  sections: readonly DocumentSection[]
  selectedSection: DocumentSection | undefined
  onSorts: (sorts: SortSpec[]) => void
  onRanking: (ranking: Ranking | undefined) => void
  onSectionDimension: (sectionId: string, field: string) => void
  onSectionSort: (sectionId: string, sort: SortDir | undefined) => void
  onSectionBreak: (sectionId: string) => void
  onSectionRemove: (sectionId: string) => void
  /** The document's variables, for the slot menus; and edit one's formula in the formula bar. */
  variables?: readonly Variable[]
  onEditVariable?: (id: string) => void
  /** The columns, preview values and locale the selected block's Format section works on. */
  formatTarget?: FormatTarget
  /** The block's format was edited (`undefined` clears it). */
  onFormat?: (next: BlockFormat | undefined) => void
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
  mergeKeys,
  queryName,
  classify,
  onPutField,
  onRemoveField,
  onReorderBlock,
  onRemoveBlock,
  onMoveToSection,
  sections,
  selectedSection,
  onSorts,
  onRanking,
  onSectionDimension,
  onSectionSort,
  onSectionBreak,
  onSectionRemove,
  variables = NO_VARIABLES,
  onEditVariable,
  formatTarget,
  onFormat,
}: InspectorProps) {
  const { t } = useTranslation()
  const applyId = useId()
  return (
    <div className="flex min-h-0 flex-col overflow-y-auto">
      {selectedSection && (
        <Section title={t('documents.panel.section')}>
          <SectionPanel
            section={selectedSection}
            dimensions={[
              ...objects.filter((o) => o.kind === 'dimension'),
              ...mergeKeys.map((k) => ({
                name: `m:${k.name}`,
                label: k.name,
                kind: 'dimension' as const,
              })),
            ]}
            objectLabel={objectLabel}
            readOnly={readOnly}
            onDimension={(f) => {
              onSectionDimension(selectedSection.id, f)
            }}
            onSort={(s) => {
              onSectionSort(selectedSection.id, s)
            }}
            onBreak={() => {
              onSectionBreak(selectedSection.id)
            }}
            onRemove={() => {
              onSectionRemove(selectedSection.id)
            }}
          />
        </Section>
      )}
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
                mergeKeys={mergeKeys}
                queryName={queryName}
                classify={classify}
                objectLabel={objectLabel}
                variables={variables}
                onEditVariable={onEditVariable}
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
      <Section title={t('documents.sort.title')}>
        <SortRankPanel
          block={block}
          readOnly={readOnly}
          objectLabel={objectLabel}
          classify={classify}
          onSorts={onSorts}
          onRanking={onRanking}
        />
      </Section>
      <Section title={t('documents.panel.structure')}>
        {block && sections.length > 0 && (
          <NativeSelect
            aria-label={t('documents.panel.sectionMove')}
            disabled={readOnly}
            value={block.sectionId ?? ''}
            onChange={(e) => {
              onMoveToSection(block.id, e.target.value || undefined)
            }}
          >
            <option value="">{t('documents.panel.sectionNone')}</option>
            {sections.map((s) => (
              <option key={s.id} value={s.id}>
                {t('documents.panel.structureSection', { dimension: objectLabel(s.dimension) })}
              </option>
            ))}
          </NativeSelect>
        )}
        {tree && (
          <ul className="grid gap-0.5 text-sm" aria-label={t('documents.panel.structure')}>
            <li>
              <ReportRow
                selected={!selectedId && !selectedSectionId}
                readOnly={readOnly}
                onClick={onSelectReport}
                onMove={onMoveToSection}
              >
                {t('documents.panel.structureReport', { name: tree.label })}
              </ReportRow>
              <TreeRows
                nodes={tree.children}
                depth={1}
                selectedId={selectedId}
                selectedSectionId={selectedSectionId}
                readOnly={readOnly}
                onSelectBlock={onSelectBlock}
                onSelectSection={onSelectSection}
                onReorder={onReorderBlock}
                onRemove={onRemoveBlock}
                onMove={onMoveToSection}
              />
            </li>
          </ul>
        )}
      </Section>
      <Section title={t('documents.panel.format')} className="border-b-0">
        {block && onFormat ? (
          <Suspense
            fallback={
              <p role="status" className="text-sm text-muted-foreground">
                {t('documents.format.loading')}
              </p>
            }
          >
            <BlockFormatSection
              key={block.id}
              block={block}
              target={formatTarget}
              readOnly={readOnly}
              onFormat={onFormat}
              onTurnInto={onTurnInto}
            />
          </Suspense>
        ) : (
          <p
            data-testid="format-slot"
            className="rounded-md border border-dashed p-3 text-sm text-muted-foreground"
          >
            {t('documents.format.none')}
          </p>
        )}
      </Section>
    </div>
  )
}

const slotLabel = (block: Pick<DocumentBlock, 'kind'>, id: SlotId) =>
  id === 'fields' ? tl(`documents.slot.fields.${block.kind}`) : tl(`documents.slot.${id}`)

/** The kind of what a drag carries, for slots that take only dimensions or only measures. */
function kindOfPayload(p: DragPayload, block: DocumentBlock, classify: Classify) {
  if (p.type === 'merged') return 'dimension'
  if (p.type === 'variable') return 'measure'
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
  mergeKeys,
  queryName,
  classify,
  objectLabel,
  variables,
  onEditVariable,
  onPut,
  onRemove,
}: {
  def: SlotDef
  block: DocumentBlock
  items: string[]
  readOnly: boolean
  objects: readonly DataObject[]
  queryId: string | undefined
  mergeKeys: readonly MergeKey[]
  queryName: (queryId: string) => string
  classify: Classify
  objectLabel: (field: string) => string
  variables: readonly Variable[]
  onEditVariable?: ((id: string) => void) | undefined
  onPut: (slot: SlotId, payload: DragPayload, index?: number) => void
  onRemove: (field: string) => void
}) {
  const { t } = useTranslation()
  const name = slotLabel(block, def.id)
  const accepts = (p: DragPayload) =>
    (isObjectDrag(p) || ((p.type === 'slot' || p.type === 'column') && p.blockId === block.id)) &&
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
  const addableMerged =
    def.accepts === 'measure' ? [] : mergeKeys.filter((k) => !items.includes(`m:${k.name}`))
  // A variable is a number: it goes in slots that take measures, or any.
  const addableVariables =
    def.accepts === 'dimension' || (block.queryId === undefined && queryId === undefined)
      ? []
      : variables.filter((v) => !items.includes(variableItem(v.id)))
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
              merged={isMergedItem(f) ? mergeKeys.find((k) => k.name === f.slice(2)) : undefined}
              onEditVariable={
                isVariableItem(f) && onEditVariable
                  ? () => {
                      onEditVariable(variableIdOf(f))
                    }
                  : undefined
              }
              queryName={queryName}
              readOnly={readOnly}
              accepts={accepts}
              onPut={onPut}
              onRemove={onRemove}
            />
          ))}
        </ul>
      )}
      {!readOnly &&
        (queryId !== undefined || addableMerged.length > 0 || addableVariables.length > 0) && (
          <NativeSelect
            className="h-11"
            aria-label={t('documents.panel.slotAdd', { slot: name })}
            value=""
            disabled={
              addable.length === 0 && addableMerged.length === 0 && addableVariables.length === 0
            }
            onChange={(e) => {
              const field = e.target.value
              if (!field) return
              if (isVariableItem(field))
                onPut(def.id, { type: 'variable', id: variableIdOf(field) }, items.length)
              else if (field.startsWith('m:'))
                onPut(def.id, { type: 'merged', name: field.slice(2) }, items.length)
              else if (queryId) onPut(def.id, { type: 'object', queryId, field }, items.length)
            }}
          >
            <option value="">{t('documents.panel.slotAddPlaceholder')}</option>
            {addableMerged.length > 0 && (
              <optgroup label={t('documents.merge.slotGroup')}>
                {addableMerged.map((k) => (
                  <option key={k.name} value={`m:${k.name}`}>
                    {k.name}
                  </option>
                ))}
              </optgroup>
            )}
            {addableVariables.length > 0 && (
              <optgroup label={t('documents.variables.slotGroup')}>
                {addableVariables.map((v) => (
                  <option key={v.id} value={variableItem(v.id)}>
                    {v.name}
                  </option>
                ))}
              </optgroup>
            )}
            {queryId &&
              addable.map((o) => (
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
  merged,
  onEditVariable,
  queryName,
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
  /** Set on a calculated column: opens its formula in the formula bar. */
  onEditVariable: (() => void) | undefined
  /** The merged dimension this item is, shown with a link icon and its source queries. */
  merged: MergeKey | undefined
  queryName: (queryId: string) => string
  readOnly: boolean
  accepts: (p: DragPayload) => boolean
  onPut: (slot: SlotId, payload: DragPayload, index?: number) => void
  onRemove: (field: string) => void
}) {
  const { t } = useTranslation()
  const [info, setInfo] = useState(false)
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
        'flex min-h-11 touch-manipulation flex-wrap items-center gap-1 rounded-md bg-card pl-1 select-none [-webkit-touch-callout:none]',
        !readOnly && 'cursor-grab',
        dropRing(drop),
      )}
    >
      <GripVertical aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
      {merged && <Link2 aria-hidden="true" className="size-4 shrink-0 text-primary" />}
      {onEditVariable && <Sigma aria-hidden="true" className="size-4 shrink-0 text-primary" />}
      <span className="min-w-0 flex-1 truncate text-sm">{label}</span>
      {onEditVariable && (
        <Button
          variant="ghost"
          size="icon"
          className="size-11 shrink-0"
          aria-label={t('documents.variables.editFormula', { name: label })}
          onClick={onEditVariable}
        >
          <Pencil aria-hidden="true" />
        </Button>
      )}
      {merged && (
        <Button
          variant="ghost"
          size="icon"
          className="size-11 shrink-0"
          aria-expanded={info}
          aria-label={t('documents.merge.showSources', { name: merged.name })}
          onClick={() => {
            setInfo(!info)
          }}
        >
          {info ? <ChevronDown aria-hidden="true" /> : <ChevronRight aria-hidden="true" />}
        </Button>
      )}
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
      {merged && info && (
        <ul
          aria-label={t('documents.merge.sources', { name: merged.name })}
          className="basis-full px-8 pb-2 text-xs text-muted-foreground"
        >
          {merged.fields.map((f) => (
            <li key={f.queryId}>
              {t('documents.merge.sourceLine', { query: queryName(f.queryId), field: f.field })}
            </li>
          ))}
        </ul>
      )}
    </li>
  )
}

/** The report row of the structure: dropping a block on it takes the block out of its section. */
function ReportRow({
  selected,
  readOnly,
  onClick,
  onMove,
  children,
}: {
  selected: boolean
  readOnly: boolean
  onClick: () => void
  onMove: (blockId: string, sectionId: string | undefined) => void
  children: React.ReactNode
}) {
  const [dropRef, drop] = useDropTarget<HTMLDivElement>({
    disabled: readOnly,
    accepts: (p) => p.type === 'tree',
    onDrop: (p) => {
      if (p.type === 'tree') onMove(p.blockId, undefined)
    },
  })
  return (
    <div ref={dropRef} className={cn('rounded-md', dropRing(drop))}>
      <TreeButton depth={0} selected={selected} onClick={onClick}>
        {children}
      </TreeButton>
    </div>
  )
}

/** Blocks and sections of the report: select, drag to reorder the stack or into a section, delete. */
function TreeRows({
  nodes,
  depth,
  selectedId,
  selectedSectionId,
  readOnly,
  onSelectBlock,
  onSelectSection,
  onReorder,
  onRemove,
  onMove,
}: {
  nodes: TreeNode[]
  depth: 1 | 2
  selectedId: string | undefined
  selectedSectionId: string | undefined
  readOnly: boolean
  onSelectBlock: (id: string) => void
  onSelectSection: (id: string) => void
  onReorder: (blockId: string, toIndex: number) => void
  onRemove: (blockId: string) => void
  onMove: (blockId: string, sectionId: string | undefined) => void
}) {
  return (
    <ul className="grid gap-0.5">
      {nodes.map((n) =>
        n.kind === 'block' ? (
          <TreeBlockRow
            key={`block:${n.id}`}
            id={n.id}
            index={n.stackIndex}
            depth={depth}
            label={`${kindLabel(n.block.kind)} (${n.id})`}
            selected={n.id === selectedId}
            readOnly={readOnly}
            onSelect={onSelectBlock}
            onReorder={onReorder}
            onRemove={onRemove}
          />
        ) : (
          <TreeSectionRow
            key={`section:${n.id}`}
            node={n}
            selected={n.id === selectedSectionId}
            readOnly={readOnly}
            onSelectSection={onSelectSection}
            onMove={onMove}
          >
            {n.children.length > 0 && (
              <TreeRows
                nodes={n.children}
                depth={2}
                selectedId={selectedId}
                selectedSectionId={selectedSectionId}
                readOnly={readOnly}
                onSelectBlock={onSelectBlock}
                onSelectSection={onSelectSection}
                onReorder={onReorder}
                onRemove={onRemove}
                onMove={onMove}
              />
            )}
          </TreeSectionRow>
        ),
      )}
    </ul>
  )
}

function TreeSectionRow({
  node,
  selected,
  readOnly,
  onSelectSection,
  onMove,
  children,
}: {
  node: TreeNode
  selected: boolean
  readOnly: boolean
  onSelectSection: (id: string) => void
  onMove: (blockId: string, sectionId: string | undefined) => void
  children: React.ReactNode
}) {
  const { t } = useTranslation()
  const [dropRef, drop] = useDropTarget<HTMLDivElement>({
    disabled: readOnly,
    accepts: (p) => p.type === 'tree',
    onDrop: (p) => {
      if (p.type === 'tree') onMove(p.blockId, node.id)
    },
  })
  return (
    <li>
      <div ref={dropRef} className={cn('rounded-md', dropRing(drop))}>
        <TreeButton
          depth={1}
          selected={selected}
          onClick={() => {
            onSelectSection(node.id)
          }}
        >
          {t('documents.panel.structureSection', { dimension: node.label })}
        </TreeButton>
      </div>
      {children}
    </li>
  )
}

function TreeBlockRow({
  id,
  index,
  depth,
  label,
  selected,
  readOnly,
  onSelect,
  onReorder,
  onRemove,
}: {
  id: string
  index: number
  depth: 1 | 2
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
        depth={depth}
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
  depth: 0 | 1 | 2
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
        depth === 1 && 'pl-3',
        depth === 2 && 'pl-7',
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
  /** Objects that can be either a dimension or a value; `onSwitch` changes which. */
  switchable?: ReadonlySet<string>
  onSwitch?: (object: DataObject) => void
  /** The merged dimensions of the document; tapping one adds it to the selected block. */
  mergeKeys: readonly MergeKey[]
  onAddMerged: (name: string) => void
  /** Absent when the document has fewer than two queries or the caller may not edit. */
  onMerge?: () => void
  /** Absent when the caller may not edit queries (no query builder). */
  onEditQueries?: () => void
  /** The document's variables; tapping one adds it to the selected block as a calculated column. */
  variables?: readonly Variable[]
  onAddVariable?: (id: string) => void
  /** Opens the dialog that creates, renames, edits and deletes variables; absent when read only. */
  onManageVariables?: () => void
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
  switchable,
  onSwitch,
  mergeKeys,
  onAddMerged,
  onMerge,
  onEditQueries,
  variables = NO_VARIABLES,
  onAddVariable,
  onManageVariables,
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
      {(mergeKeys.length > 0 || onMerge) && (
        <section
          aria-label={t('documents.merge.title')}
          className="grid gap-1 border-b p-3"
          data-testid="merged-dimensions"
        >
          <h2 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
            {t('documents.merge.title')}
          </h2>
          {mergeKeys.length > 0 && (
            <ul className="grid gap-0.5">
              {mergeKeys.map((k) => (
                <li key={k.name}>
                  <MergedItem name={k.name} readOnly={readOnly} onAdd={onAddMerged} />
                </li>
              ))}
            </ul>
          )}
          {onMerge && (
            <Button variant="outline" className="min-h-11 justify-start" onClick={onMerge}>
              <Link2 aria-hidden="true" />
              {t('documents.merge.open')}
            </Button>
          )}
        </section>
      )}
      {(variables.length > 0 || onManageVariables) && (
        <section
          aria-label={t('documents.variables.title')}
          className="grid gap-1 border-b p-3"
          data-testid="document-variables"
        >
          <h2 className="text-xs font-semibold tracking-wide text-muted-foreground uppercase">
            {t('documents.variables.title')}
          </h2>
          {variables.length > 0 && (
            <ul className="grid min-w-0 gap-0.5" aria-label={t('documents.variables.title')}>
              {variables.map((v) => (
                <li key={v.id} className="min-w-0">
                  <VariableRow
                    variable={v}
                    readOnly={readOnly}
                    onAdd={(id) => {
                      onAddVariable?.(id)
                    }}
                  />
                </li>
              ))}
            </ul>
          )}
          {variables.length === 0 && (
            <p className="text-xs text-muted-foreground">{t('documents.variables.none')}</p>
          )}
          {onManageVariables && (
            <Button
              variant="outline"
              className="min-h-11 justify-start"
              onClick={onManageVariables}
            >
              <Sigma aria-hidden="true" />
              {t('documents.variables.manage')}
            </Button>
          )}
        </section>
      )}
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
                    <li key={o.name} className="flex items-center">
                      <ObjectItem object={o} queryId={queryId} readOnly={readOnly} onAdd={onAdd} />
                      {!readOnly && onSwitch && switchable?.has(o.name) && (
                        <Button
                          variant="ghost"
                          size="icon"
                          className="size-11 shrink-0"
                          aria-label={t(
                            o.kind === 'measure'
                              ? 'documents.objects.asDimension'
                              : 'documents.objects.asValue',
                            { name: o.label },
                          )}
                          title={t(
                            o.kind === 'measure'
                              ? 'documents.objects.asDimension'
                              : 'documents.objects.asValue',
                            { name: o.label },
                          )}
                          onClick={() => {
                            onSwitch(o)
                          }}
                        >
                          {o.kind === 'measure' ? (
                            <Layers aria-hidden="true" />
                          ) : (
                            <Sigma aria-hidden="true" />
                          )}
                        </Button>
                      )}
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

/** A merged dimension: drag it like a dimension, or tap to add it to the selected block. */
function MergedItem({
  name,
  readOnly,
  onAdd,
}: {
  name: string
  readOnly: boolean
  onAdd: (name: string) => void
}) {
  const { t } = useTranslation()
  const drag = useDraggable({ type: 'merged', name }, name, readOnly)
  return (
    <button
      type="button"
      disabled={readOnly}
      aria-label={t('documents.merge.add_to_block', { name })}
      {...drag}
      onClick={() => {
        onAdd(name)
      }}
      className="flex min-h-11 w-full touch-manipulation items-center gap-2 rounded-md px-2 text-left text-sm outline-none select-none [-webkit-touch-callout:none] hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:opacity-50"
    >
      <GripVertical aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
      <Link2 aria-hidden="true" className="size-4 shrink-0 text-primary" />
      <span className="min-w-0 flex-1 truncate">{name}</span>
      <Plus aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
    </button>
  )
}

/** A document variable: drag it like a measure, or tap to add it to the selected block. */
function VariableRow({
  variable,
  readOnly,
  onAdd,
}: {
  variable: Variable
  readOnly: boolean
  onAdd: (id: string) => void
}) {
  const { t } = useTranslation()
  const drag = useDraggable({ type: 'variable', id: variable.id }, variable.name, readOnly)
  return (
    <button
      type="button"
      disabled={readOnly}
      aria-label={t('documents.variables.add', { name: variable.name })}
      {...drag}
      onClick={() => {
        onAdd(variable.id)
      }}
      className="flex min-h-11 w-full touch-manipulation items-center gap-2 rounded-md px-2 text-left text-sm outline-none select-none [-webkit-touch-callout:none] hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:opacity-50"
    >
      <GripVertical aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
      <Sigma aria-hidden="true" className="size-4 shrink-0 text-primary" />
      <span className="min-w-0 flex-1">
        <span className="block truncate">{variable.name}</span>
        <span className="block truncate font-mono text-[11px] text-muted-foreground">
          {variable.formula}
        </span>
      </span>
      <Plus aria-hidden="true" className="size-4 shrink-0 text-muted-foreground" />
    </button>
  )
}
