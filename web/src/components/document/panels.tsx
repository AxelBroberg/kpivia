// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Plus } from 'lucide-react'
import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { NativeSelect } from '@/components/ui/native-select'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

import { kindLabel, parseSpec, specValue, tl } from './labels'
import {
  CELL_KINDS,
  CHART_KINDS,
  TABLE_KINDS,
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
          <p className="flex-1 rounded-md border border-dashed p-3 text-sm text-muted-foreground">
            {t('documents.panel.assignmentEmpty')}
          </p>
          <Button
            variant="outline"
            size="icon"
            className="size-11"
            aria-label={t('documents.panel.assignmentAdd')}
            disabled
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

/** Dimensions and measures of the document's queries; wired to the query panel in a later change. */
export function ObjectsPanel() {
  const { t } = useTranslation()
  return (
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
          aria-label={t('documents.objects.find')}
          placeholder={t('documents.objects.find')}
          className="h-11"
          disabled
        />
      </div>
      {(['dimensions', 'measures'] as const).map((tab) => (
        <TabsContent key={tab} value={tab} className="p-4">
          <p className="text-sm font-medium">{t('documents.objects.none')}</p>
          <p className="mt-1 text-sm text-muted-foreground">{t('documents.objects.noneBody')}</p>
        </TabsContent>
      ))}
    </Tabs>
  )
}
