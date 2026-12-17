// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import {
  ArrowDown,
  ArrowLeft,
  ArrowRight,
  ArrowUp,
  Copy,
  GripVertical,
  Minimize2,
  Move,
  MoveHorizontal,
  MoveVertical,
  Pencil,
  Trash2,
  type LucideIcon,
} from 'lucide-react'
import ReactGridLayout, { useContainerWidth, verticalCompactor } from 'react-grid-layout'
import { useTranslation } from 'react-i18next'
import 'react-grid-layout/css/styles.css'
import { useEffect, useState, type ReactNode } from 'react'

import type { PublicLinkRef } from '@/api/public-links'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Markdown } from '@/lib/markdown'

import { textStyleCss } from './text-style-css'

import type { CrossFilterSource, DashboardFilter, FilterValues } from './filters'
import {
  type ArrangeAction,
  type DashboardCard,
  type Placement,
  arrangeCard,
  GRID_COLUMNS,
  moveInReadingOrder,
  readingOrder,
} from './model'
import { InputFormCardBody, InputTableCardBody } from './input-cards'
import type { DashboardParameter, ParameterValues } from './parameters'
import { QuestionCardBody } from './question-card'

/** Below this container width cards stack in one column. */
const STACK_BELOW = 640
const ROW_HEIGHT = 56
const MARGIN = 16

interface CanvasProps {
  cards: DashboardCard[]
  filters: readonly DashboardFilter[]
  values: FilterValues
  parameters?: readonly DashboardParameter[]
  parameterValues?: ParameterValues
  editable: boolean
  /**
   * The saved dashboard these cards belong to: question cards then run on the
   * server from the saved definition (no query rights needed). Leave unset
   * while editing, where cards show unsaved changes through the ad hoc endpoints.
   */
  dashboardId?: string
  /** Set on a publicly linked dashboard: cards run through the link. */
  publicLink?: PublicLinkRef
  /** Renders card types the dashboard does not know (data apps); null falls through. */
  custom?: (card: DashboardCard) => ReactNode
  onLayout: (layout: readonly Placement[]) => void
  onDuplicate: (id: string) => void
  onRemove: (id: string) => void
  onEditText: (id: string) => void
  /** A mark was clicked on a card (read-only dashboards): filter the other cards by it. */
  onCrossFilter?: (source: CrossFilterSource, mark: string) => void
}

/** The 12 column grid of one tab. Dragging and resizing only when editable. */
export function DashboardCanvas({
  cards,
  filters,
  values,
  parameters = [],
  parameterValues = {},
  editable,
  dashboardId,
  publicLink,
  custom,
  onLayout,
  onDuplicate,
  onRemove,
  onEditText,
  onCrossFilter,
}: CanvasProps) {
  const { t } = useTranslation()
  const { width, containerRef, mounted } = useContainerWidth()
  const layout = cards.map((c) => ({ i: c.id, x: c.x, y: c.y, w: c.w, h: c.h, minW: 2, minH: 2 }))

  const stacked = mounted && width < STACK_BELOW

  // The grid first lays out at its default width and then snaps to the measured
  // one; its item transition would play that as a slide wider than the screen
  // (a flash of horizontal scrolling on tablets). Clip and skip the transition
  // until the first measurement has been painted.
  const [settled, setSettled] = useState(false)
  useEffect(() => {
    if (!mounted) return
    let second = 0
    const first = requestAnimationFrame(() => {
      second = requestAnimationFrame(() => {
        setSettled(true)
      })
    })
    return () => {
      cancelAnimationFrame(first)
      cancelAnimationFrame(second)
    }
  }, [mounted])

  const renderCard = (card: DashboardCard) => (
    <Card className="h-full gap-0 overflow-hidden py-0">
      <div className="flex min-h-10 items-center gap-1 border-b px-3 py-1">
        {editable && !stacked && (
          <span
            className="dashboard-drag-handle -ml-2 flex size-8 shrink-0 cursor-grab touch-none items-center justify-center text-muted-foreground pointer-coarse:size-11"
            title={t('dashboards.dragCard')}
          >
            <GripVertical aria-hidden="true" className="size-4" />
            <span className="sr-only">{t('dashboards.dragCard')}</span>
          </span>
        )}
        <h2 className="min-w-0 flex-1 truncate text-sm font-medium">
          {card.title}
          {!card.title && <span className="sr-only">{t('dashboards.untitledCard')}</span>}
        </h2>
        {editable && (
          <div role="group" aria-label={t('dashboards.cardActions')} className="flex">
            <ArrangeMenu
              stacked={stacked}
              label={t('dashboards.arrangeCard')}
              onArrange={(action) => {
                onLayout(
                  stacked && (action === 'up' || action === 'down')
                    ? moveInReadingOrder(layout, card.id, action)
                    : arrangeCard(layout, card.id, action),
                )
              }}
            />
            {card.type === 'text' && (
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t('dashboards.editText')}
                onClick={() => {
                  onEditText(card.id)
                }}
              >
                <Pencil aria-hidden="true" />
              </Button>
            )}
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t('dashboards.duplicate')}
              onClick={() => {
                onDuplicate(card.id)
              }}
            >
              <Copy aria-hidden="true" />
            </Button>
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t('dashboards.remove')}
              onClick={() => {
                onRemove(card.id)
              }}
            >
              <Trash2 aria-hidden="true" />
            </Button>
          </div>
        )}
      </div>
      <div className="min-h-0 flex-1 overflow-auto p-3">
        {custom?.(card) ??
          (card.type === 'text' ? (
            <div className="-m-3 min-h-full p-3" style={textStyleCss(card.textStyle)}>
              <Markdown source={card.markdown ?? ''} />
            </div>
          ) : card.type === 'input_form' ? (
            <InputFormCardBody tableId={card.inputTableId ?? ''} readOnly={card.readOnly} />
          ) : card.type === 'input_table' ? (
            <InputTableCardBody
              tableId={card.inputTableId ?? ''}
              readOnly={card.readOnly}
              label={card.title}
            />
          ) : (
            <QuestionCardBody
              questionId={card.questionId ?? ''}
              label={card.title}
              filters={filters}
              values={values}
              parameters={parameters}
              parameterValues={parameterValues}
              card={dashboardId ? { dashboardId, cardId: card.id } : undefined}
              publicLink={publicLink}
              onCrossFilter={editable ? undefined : onCrossFilter}
              height={Math.max(120, card.h * (ROW_HEIGHT + MARGIN) - 136)}
            />
          ))}
      </div>
    </Card>
  )

  // Phones and narrow Split View: one column in reading order, no free-form grid.
  if (stacked) {
    return (
      <div ref={containerRef} data-testid="dashboard-canvas" data-layout="stacked">
        <ul className="grid gap-3">
          {readingOrder(cards).map((card) => (
            <li
              key={card.id}
              style={{ minHeight: Math.max(160, card.h * (ROW_HEIGHT + MARGIN) - MARGIN) }}
              className="flex *:flex-1"
            >
              {renderCard(card)}
            </li>
          ))}
        </ul>
      </div>
    )
  }

  return (
    <div
      ref={containerRef}
      data-testid="dashboard-canvas"
      data-layout="grid"
      className={settled ? undefined : 'overflow-x-clip [&_.react-grid-item]:transition-none!'}
    >
      {mounted && (
        <ReactGridLayout
          width={width}
          layout={layout}
          gridConfig={{ cols: GRID_COLUMNS, rowHeight: ROW_HEIGHT, margin: [MARGIN, MARGIN] }}
          dragConfig={{ enabled: editable, handle: '.dashboard-drag-handle' }}
          resizeConfig={{ enabled: editable }}
          compactor={verticalCompactor}
          onLayoutChange={onLayout}
        >
          {cards.map((card) => (
            <div key={card.id}>{renderCard(card)}</div>
          ))}
        </ReactGridLayout>
      )}
    </div>
  )
}

const ARRANGE_ACTIONS: readonly { action: ArrangeAction; key: string; icon: LucideIcon }[] = [
  { action: 'up', key: 'dashboards.moveUp', icon: ArrowUp },
  { action: 'down', key: 'dashboards.moveDown', icon: ArrowDown },
  { action: 'left', key: 'dashboards.moveLeft', icon: ArrowLeft },
  { action: 'right', key: 'dashboards.moveRight', icon: ArrowRight },
  { action: 'wider', key: 'dashboards.wider', icon: MoveHorizontal },
  { action: 'narrower', key: 'dashboards.narrower', icon: Minimize2 },
  { action: 'taller', key: 'dashboards.taller', icon: MoveVertical },
  { action: 'shorter', key: 'dashboards.shorter', icon: Minimize2 },
]

/**
 * Move and resize a card with taps or the keyboard, the alternative to
 * dragging its handle and resizing its corner (WCAG 2.5.7).
 */
function ArrangeMenu({
  label,
  stacked,
  onArrange,
}: {
  label: string
  /** One column: only moving up and down means anything. */
  stacked: boolean
  onArrange: (action: ArrangeAction) => void
}) {
  const { t } = useTranslation()
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <Button variant="ghost" size="icon-sm" aria-label={label}>
          <Move aria-hidden="true" />
        </Button>
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end">
        {ARRANGE_ACTIONS.filter(
          ({ action }) => !stacked || action === 'up' || action === 'down',
        ).map(({ action, key, icon: Icon }) => (
          <DropdownMenuItem
            key={action}
            onSelect={() => {
              onArrange(action)
            }}
          >
            <Icon aria-hidden="true" />
            {t(key as 'dashboards.moveUp')}
          </DropdownMenuItem>
        ))}
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
