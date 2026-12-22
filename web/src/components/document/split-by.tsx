// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { ChevronDown, Rows3 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuCheckboxItem,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuRadioGroup,
  DropdownMenuRadioItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { cn } from '@/lib/utils'

import type { DragPayload } from './dnd'
import { isObjectDrag } from './dnd'
import { dropRing, useDropTarget } from './dnd-context'
import { MAX_SECTIONS, type DocumentSection } from './model'
import type { SortDir } from './shape'

interface Dimension {
  name: string
  label: string
}

export interface SplitByProps {
  sections: readonly DocumentSection[]
  /** What the report can be split by. */
  dimensions: readonly Dimension[]
  label: (dimension: string) => string
  /** Splits by a dimension, adding a split under the ones there are. */
  onSplit: (dimension: string) => void
  onDimension: (sectionId: string, dimension: string) => void
  onSort: (sectionId: string, sort: SortDir | undefined) => void
  onBreak: (sectionId: string) => void
  onRemove: (sectionId: string) => void
  /** A dimension dragged onto the button splits by it. */
  onDrop: (payload: DragPayload) => void
  isDimension: (payload: DragPayload) => boolean
}

const ITEM = 'min-h-11'

/**
 * "Split by": repeats the report for each value of a dimension (a section in
 * the definition). The order of the values, page breaks and further splits are
 * in its menu.
 */
export function SplitBy(props: SplitByProps) {
  const { sections, label, onDrop, isDimension } = props
  const { t } = useTranslation()
  const [ref, drop] = useDropTarget<HTMLButtonElement>({
    priority: 1,
    accepts: (p) => isObjectDrag(p) && isDimension(p),
    onDrop: (p) => {
      onDrop(p)
    },
  })
  const [only] = sections
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button
          ref={ref}
          data-testid="split-by"
          variant="outline"
          className={cn('min-h-11 max-w-64', only && 'border-brand bg-brand/10', dropRing(drop))}
        >
          <Rows3 aria-hidden="true" />
          <span className="truncate">
            {only
              ? t('documents.sections.splitByNamed', {
                  names: sections.map((s) => label(s.dimension)).join(', '),
                })
              : t('documents.sections.splitBy')}
          </span>
          <ChevronDown aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-64">
        {sections.length > 1 ? (
          sections.map((s) => (
            <DropdownMenuSub key={s.id}>
              <DropdownMenuSubTrigger className={ITEM}>{label(s.dimension)}</DropdownMenuSubTrigger>
              <DropdownMenuSubContent className="max-h-80 w-64 overflow-y-auto">
                <SplitItems {...props} section={s} />
              </DropdownMenuSubContent>
            </DropdownMenuSub>
          ))
        ) : (
          <SplitItems {...props} section={only} />
        )}
        {only && sections.length < MAX_SECTIONS && props.dimensions.length > 0 && (
          <>
            <DropdownMenuSeparator />
            <DropdownMenuSub>
              <DropdownMenuSubTrigger className={ITEM}>
                {t('documents.sections.addAnother')}
              </DropdownMenuSubTrigger>
              <DropdownMenuSubContent className="max-h-80 overflow-y-auto">
                {props.dimensions.map((d) => (
                  <DropdownMenuItem
                    key={d.name}
                    className={ITEM}
                    onSelect={() => {
                      props.onSplit(d.name)
                    }}
                  >
                    {d.label}
                  </DropdownMenuItem>
                ))}
              </DropdownMenuSubContent>
            </DropdownMenuSub>
          </>
        )}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

/** The dimension of one split and, once there is a split, its order, page breaks and removal. */
function SplitItems({
  section,
  dimensions,
  label,
  onSplit,
  onDimension,
  onSort,
  onBreak,
  onRemove,
}: SplitByProps & { section: DocumentSection | undefined }) {
  const { t } = useTranslation()
  // A split over a dimension the selected query does not have still shows as chosen.
  const names =
    section && !dimensions.some((d) => d.name === section.dimension)
      ? [{ name: section.dimension, label: label(section.dimension) }, ...dimensions]
      : dimensions
  return (
    <>
      <DropdownMenuLabel>{t('documents.sections.splitBy')}</DropdownMenuLabel>
      {names.length === 0 && (
        <DropdownMenuItem disabled className={ITEM}>
          {t('documents.sections.noDimensions')}
        </DropdownMenuItem>
      )}
      <DropdownMenuRadioGroup
        value={section?.dimension ?? ''}
        onValueChange={(v) => {
          if (section) onDimension(section.id, v)
          else onSplit(v)
        }}
      >
        {names.map((d) => (
          <DropdownMenuRadioItem key={d.name} value={d.name} className={ITEM}>
            {d.label}
          </DropdownMenuRadioItem>
        ))}
      </DropdownMenuRadioGroup>
      {section && (
        <>
          <DropdownMenuSeparator />
          <DropdownMenuLabel>{t('documents.panel.sectionSort')}</DropdownMenuLabel>
          <DropdownMenuRadioGroup
            value={section.sort ?? 'query'}
            onValueChange={(v) => {
              onSort(section.id, v === 'asc' || v === 'desc' ? v : undefined)
            }}
          >
            <DropdownMenuRadioItem value="query" className={ITEM}>
              {t('documents.sections.unsorted')}
            </DropdownMenuRadioItem>
            <DropdownMenuRadioItem value="asc" className={ITEM}>
              {t('documents.sort.asc')}
            </DropdownMenuRadioItem>
            <DropdownMenuRadioItem value="desc" className={ITEM}>
              {t('documents.sort.desc')}
            </DropdownMenuRadioItem>
          </DropdownMenuRadioGroup>
          <DropdownMenuSeparator />
          <DropdownMenuCheckboxItem
            className={ITEM}
            checked={Boolean(section.break)}
            onCheckedChange={() => {
              onBreak(section.id)
            }}
          >
            {t('documents.panel.sectionBreak')}
          </DropdownMenuCheckboxItem>
          <DropdownMenuItem
            className={ITEM}
            variant="destructive"
            onSelect={() => {
              onRemove(section.id)
            }}
          >
            {t('documents.panel.sectionRemove')}
          </DropdownMenuItem>
        </>
      )}
    </>
  )
}
