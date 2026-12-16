// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { GripVertical, Pencil, Plus, X } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'
import { FIELD_MIME } from './drag'

import { type DataObject } from './objects'
import { kindLabel, parseSpec, specValue, tl } from './labels'
import {
  CELL_KINDS,
  CHART_KINDS,
  TABLE_KINDS,
  assignedFields,
  type BlockSpec,
  type DocumentBlock,
  type TreeNode,
} from './model'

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
  onRemoveField: (field: string) => void
  /** The + button: bring the data objects into view. */
  onAddData: () => void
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
  onRemoveField,
  onAddData,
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
        <div className="flex items-start gap-2">
          {block && assignedFields(block).length > 0 ? (
            <ul className="grid min-w-0 flex-1 gap-1" aria-label={t('documents.panel.assignment')}>
              {assignedFields(block).map((f) => (
                <li
                  key={f}
                  className="flex min-h-11 items-center gap-1 rounded-md bg-muted/50 pl-2"
                >
                  <span className="min-w-0 flex-1 truncate text-sm">{objectLabel(f)}</span>
                  <Button
                    variant="ghost"
                    size="icon"
                    className="size-11 shrink-0"
                    disabled={readOnly}
                    aria-label={t('documents.panel.assignmentRemove', { name: objectLabel(f) })}
                    onClick={() => {
                      onRemoveField(f)
                    }}
                  >
                    <X aria-hidden="true" />
                  </Button>
                </li>
              ))}
            </ul>
          ) : (
            <p className="flex-1 rounded-md border border-dashed p-3 text-sm text-muted-foreground">
              {t('documents.panel.assignmentEmpty')}
            </p>
          )}
          <Button
            variant="outline"
            size="icon"
            className="size-11"
            aria-label={t('documents.panel.assignmentAdd')}
            disabled={!block || readOnly || block.type === 'cell'}
            onClick={onAddData}
          >
            <Plus aria-hidden="true" />
          </Button>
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
              <ul className="grid gap-0.5">
                {tree.children.map((n) => (
                  <li key={`${n.kind}:${n.id}`}>
                    <TreeButton
                      depth={1}
                      selected={
                        n.kind === 'block' ? n.id === selectedId : n.id === selectedSectionId
                      }
                      onClick={() => {
                        if (n.kind === 'block') onSelectBlock(n.id)
                        else onSelectSection(n.id)
                      }}
                    >
                      {n.kind === 'block'
                        ? `${kindLabel(n.block.kind)} (${n.id})`
                        : t('documents.panel.structureSection', { dimension: n.label })}
                    </TreeButton>
                  </li>
                ))}
              </ul>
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
        'flex min-h-11 w-full touch-manipulation items-center rounded-md px-2 text-left outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50',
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
  onEditQueries: () => void
}

/** Dimensions and measures of the selected query: search, tap to add, drag onto a block. */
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
        <Button variant="outline" className="min-h-11 justify-start" onClick={onEditQueries}>
          <Pencil aria-hidden="true" />
          {t('documents.objects.editQueries')}
        </Button>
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
                      <button
                        type="button"
                        draggable={!readOnly && queryId !== undefined}
                        disabled={readOnly}
                        aria-label={t('documents.objects.add', { name: o.label })}
                        onDragStart={(e) => {
                          if (!queryId) return
                          e.dataTransfer.setData(
                            FIELD_MIME,
                            JSON.stringify({ queryId, field: o.name }),
                          )
                          e.dataTransfer.effectAllowed = 'copy'
                        }}
                        onClick={() => {
                          onAdd(o)
                        }}
                        className="flex min-h-11 w-full touch-manipulation items-center gap-2 rounded-md px-2 text-left text-sm outline-none hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:opacity-50"
                      >
                        <GripVertical
                          aria-hidden="true"
                          className="size-4 shrink-0 text-muted-foreground"
                        />
                        <span className="min-w-0 flex-1 truncate">{o.label}</span>
                        <Plus
                          aria-hidden="true"
                          className="size-4 shrink-0 text-muted-foreground"
                        />
                      </button>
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
