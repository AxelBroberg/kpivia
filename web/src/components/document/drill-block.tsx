// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { ArrowDown, ArrowUp, ChevronRight, RotateCcw, X } from 'lucide-react'
import { Fragment, useContext, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { cn } from '@/lib/utils'

import { BlockData } from './block-data'
import { useBlockDrill, useCanDrill } from './drill-context'
import {
  canDrillDown,
  drillDown,
  drillPoint,
  drillUp,
  hierarchiesOf,
  levelLabel,
  levelOf,
  remapBlock,
  type Drill,
  type DrillValue,
} from './hierarchies'
import { assignedFields, findQuery, parseQuery } from './model'
import { needsJoin } from './merge'
import { SavedDocumentContext } from './use-results'

/** Height of the drill bar; the block's chart gives up this much. */
export const DRILL_BAR_HEIGHT = 44

type Props = React.ComponentProps<typeof BlockData>

/**
 * A block with data that can be drilled down a hierarchy of the document:
 * tapping a value of the level shown offers "Drill down", a bar above the data
 * shows the path and goes back up. The block then runs the saved query drilled
 * by the server; with unsaved changes to the query or hierarchies there is
 * nothing to drill, as the server runs only what is saved.
 */
export function DrillBlock(props: Props) {
  const { definition, block, sectionValue } = props
  const { t } = useTranslation()
  const canKeep = useCanDrill()
  const saved = useContext(SavedDocumentContext)
  const [stored, setDrill] = useBlockDrill(block.id)
  const [tapped, setPending] = useState<
    { value: DrillValue; label: string; depth: number } | undefined
  >()
  const hierarchies = hierarchiesOf(definition)
  const query = block.queryId ? findQuery(definition, block.queryId) : undefined
  const assigned = assignedFields(block)

  const point = useMemo(() => {
    if (!canKeep || !query || hierarchies.length === 0 || sectionValue) return undefined
    if (block.type === 'cell' || needsJoin(assigned, block.queryId)) return undefined
    const q = parseQuery(query.query)
    return q?.kind === 'semantic' ? drillPoint(hierarchies, q.dimensions) : undefined
    // `assigned` is derived from the block's assignment.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [canKeep, query, hierarchies, sectionValue, block.type, block.queryId, block.assignment])

  // The server drills the saved document: unsaved changes to the query or hierarchies cannot.
  const unchanged =
    saved !== undefined && query !== undefined
      ? saved.hierarchies === JSON.stringify(hierarchies) &&
        saved.queries.get(query.id) === JSON.stringify(query.query)
      : false
  const runnable = point !== undefined && unchanged
  const drill: Drill | undefined =
    runnable && stored?.hierarchyId === point.hierarchy.id ? stored : undefined

  // A tapped value belongs to the level shown; going up or down drops it.
  const depth = drill?.values.length ?? 0
  const pending = tapped?.depth === depth ? tapped : undefined

  if (!point) return <BlockData {...props} />

  const from = point.hierarchy.levels[point.start] ?? ''
  const shown = levelOf(point, drill) ?? from
  const more = canDrillDown(point, drill)
  const next = more ? point.hierarchy.levels[point.start + depth + 1] : undefined
  const shownBlock = remapBlock(block, from, shown)
  const showBar = pending !== undefined || drill !== undefined

  const goTo = (values: number) => {
    setDrill(
      values <= 0
        ? undefined
        : drill
          ? { ...drill, values: drill.values.slice(0, values) }
          : undefined,
    )
  }
  const pick = (value: DrillValue, label: string) => {
    setPending((p) =>
      p?.depth === depth && p.value === value ? undefined : { value, label, depth },
    )
  }

  return (
    <div className="flex h-full min-h-0 flex-col" data-testid={`drill-${block.id}`}>
      {showBar && (
        <div
          className="flex shrink-0 items-center gap-1 overflow-x-auto border-b bg-muted/40 px-1"
          style={{ height: DRILL_BAR_HEIGHT }}
          onPointerDown={(e) => {
            e.stopPropagation()
          }}
        >
          {drill && (
            <nav aria-label={t('documents.drill.path')} className="flex shrink-0 items-center">
              <ol className="flex items-center">
                <li className="flex items-center">
                  <CrumbButton
                    onClick={() => {
                      goTo(0)
                    }}
                    label={t('documents.drill.crumbTop', { name: point.hierarchy.name })}
                  >
                    {point.hierarchy.name}
                  </CrumbButton>
                </li>
                {drill.values.map((v, i) => (
                  <Fragment key={i}>
                    <li aria-hidden="true" className="flex items-center text-muted-foreground">
                      <ChevronRight className="size-3.5" />
                    </li>
                    <li className="flex items-center">
                      <CrumbButton
                        current={i === drill.values.length - 1}
                        onClick={() => {
                          goTo(i + 1)
                        }}
                        label={t('documents.drill.crumb', {
                          level: levelLabel(point.hierarchy.levels[point.start + i] ?? ''),
                          value: String(v),
                        })}
                      >
                        {String(v)}
                      </CrumbButton>
                    </li>
                  </Fragment>
                ))}
              </ol>
            </nav>
          )}
          {drill && (
            <>
              <BarButton
                label={t('documents.drill.up')}
                onClick={() => {
                  setDrill(drillUp(drill))
                }}
              >
                <ArrowUp aria-hidden="true" />
              </BarButton>
              <BarButton
                label={t('documents.drill.reset')}
                onClick={() => {
                  setDrill(undefined)
                }}
              >
                <RotateCcw aria-hidden="true" />
              </BarButton>
            </>
          )}
          {pending && next && (
            <div
              role="group"
              aria-label={t('documents.drill.action')}
              className="ml-auto flex shrink-0 items-center gap-1"
            >
              <span className="max-w-40 truncate text-xs">
                {t('documents.drill.selected', { level: levelLabel(shown), value: pending.label })}
              </span>
              <Button
                size="sm"
                className="min-h-11 touch-manipulation"
                onClick={() => {
                  setDrill(drillDown(point, drill, pending.value))
                  setPending(undefined)
                }}
              >
                <ArrowDown aria-hidden="true" />
                {t('documents.drill.down', { level: levelLabel(next) })}
              </Button>
              <BarButton
                label={t('documents.drill.cancel')}
                onClick={() => {
                  setPending(undefined)
                }}
              >
                <X aria-hidden="true" />
              </BarButton>
            </div>
          )}
        </div>
      )}
      <div className="min-h-0 flex-1">
        <BlockData
          {...props}
          block={shownBlock}
          drill={drill}
          topInset={showBar ? DRILL_BAR_HEIGHT : 0}
          {...(runnable && more
            ? { drillField: shown, onDrillPick: pick, drillPending: pending?.value }
            : {})}
        />
      </div>
    </div>
  )
}

function BarButton({
  label,
  onClick,
  children,
}: {
  label: string
  onClick: () => void
  children: React.ReactNode
}) {
  return (
    <Button
      variant="ghost"
      size="icon"
      className="size-11 shrink-0 touch-manipulation"
      aria-label={label}
      title={label}
      onClick={onClick}
    >
      {children}
    </Button>
  )
}

function CrumbButton({
  label,
  current,
  onClick,
  children,
}: {
  label: string
  current?: boolean
  onClick: () => void
  children: React.ReactNode
}) {
  return (
    <button
      type="button"
      aria-label={label}
      aria-current={current ? 'location' : undefined}
      className={cn(
        'min-h-11 max-w-32 touch-manipulation truncate rounded-md px-2 text-xs outline-none hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50',
        current ? 'font-semibold' : 'text-muted-foreground',
      )}
      onClick={onClick}
    >
      {children}
    </button>
  )
}
