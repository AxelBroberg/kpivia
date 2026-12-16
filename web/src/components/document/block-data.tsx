// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useTranslation } from 'react-i18next'

import { Visualization } from '@/viz/Visualization'
import { isDimension, isMeasure } from '@/viz/result'
import type { VizSettings } from '@/viz/settings'

import { vizFor } from './block-viz'
import { assignedFields, findQuery, type DocumentBlock, type DocumentDefinition } from './model'
import { projectColumns, useQueryResult } from './use-results'

/** A table or chart block with real data, as the viewer is allowed to see it. */
export function BlockData({
  definition,
  block,
}: {
  definition: DocumentDefinition
  block: DocumentBlock
}) {
  const { t } = useTranslation()
  const map = vizFor(block)
  const stored = block.queryId ? findQuery(definition, block.queryId) : undefined
  const result = useQueryResult(stored)
  if (!map) return null
  if (result.isError) {
    return (
      <p role="alert" className="p-3 text-xs text-destructive">
        {t('documents.blockData.error')}
      </p>
    )
  }
  if (!result.data) {
    return (
      <p role="status" className="p-3 text-xs text-muted-foreground">
        {t('documents.blockData.loading')}
      </p>
    )
  }
  const data = projectColumns(result.data, assignedFields(block))
  if (data.columns.length === 0) {
    return <p className="p-3 text-xs text-muted-foreground">{t('documents.blockData.error')}</p>
  }
  const settings: VizSettings = { ...map.settings }
  if (map.type !== 'table') {
    const dim = data.columns.find(isDimension)
    const measures = data.columns.filter((c) => isMeasure(c)).map((c) => c.name)
    if (dim) settings.dimension = dim.name
    if (measures.length > 0) settings.measures = measures
  }
  return (
    <Visualization
      result={data}
      type={map.type}
      settings={settings}
      height={Math.max(block.h - 16, 40)}
      tableToggle={false}
      className="h-full overflow-auto p-1"
    />
  )
}
