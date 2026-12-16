import { Copy, GripVertical, Pencil, Trash2 } from 'lucide-react'
import ReactGridLayout, { useContainerWidth, verticalCompactor } from 'react-grid-layout'
import { useTranslation } from 'react-i18next'
import 'react-grid-layout/css/styles.css'
import type { ReactNode } from 'react'

import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Markdown } from '@/lib/markdown'

import type { DashboardFilter, FilterValues } from './filters'
import { type DashboardCard, type Placement, GRID_COLUMNS } from './model'
import { InputFormCardBody, InputTableCardBody } from './input-cards'
import type { DashboardParameter, ParameterValues } from './parameters'
import { QuestionCardBody } from './question-card'

const ROW_HEIGHT = 56
const MARGIN = 16

interface CanvasProps {
  cards: DashboardCard[]
  filters: readonly DashboardFilter[]
  values: FilterValues
  parameters?: readonly DashboardParameter[]
  parameterValues?: ParameterValues
  editable: boolean
  /** Renders card types the dashboard does not know (data apps); null falls through. */
  custom?: (card: DashboardCard) => ReactNode
  onLayout: (layout: readonly Placement[]) => void
  onDuplicate: (id: string) => void
  onRemove: (id: string) => void
  onEditText: (id: string) => void
}

/** The 12 column grid of one tab. Dragging and resizing only when editable. */
export function DashboardCanvas({
  cards,
  filters,
  values,
  parameters = [],
  parameterValues = {},
  editable,
  custom,
  onLayout,
  onDuplicate,
  onRemove,
  onEditText,
}: CanvasProps) {
  const { t } = useTranslation()
  const { width, containerRef, mounted } = useContainerWidth()
  const layout = cards.map((c) => ({ i: c.id, x: c.x, y: c.y, w: c.w, h: c.h, minW: 2, minH: 2 }))

  return (
    <div ref={containerRef} data-testid="dashboard-canvas">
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
            <div key={card.id}>
              <Card className="h-full gap-0 overflow-hidden py-0">
                <div className="flex min-h-10 items-center gap-1 border-b px-3 py-1">
                  {editable && (
                    <span
                      className="dashboard-drag-handle cursor-grab text-muted-foreground"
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
                      <Markdown source={card.markdown ?? ''} />
                    ) : card.type === 'input_form' ? (
                      <InputFormCardBody
                        tableId={card.inputTableId ?? ''}
                        readOnly={card.readOnly}
                      />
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
                        height={Math.max(120, card.h * (ROW_HEIGHT + MARGIN) - 90)}
                      />
                    ))}
                </div>
              </Card>
            </div>
          ))}
        </ReactGridLayout>
      )}
    </div>
  )
}
