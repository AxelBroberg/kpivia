// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { PivotTableView } from '../components/PivotTableView'
import type { ComponentVisualization } from '../visualization'

const pivotViz: ComponentVisualization = {
  type: 'pivot',
  kind: 'component',
  validate: (ctx) =>
    ctx.settings.measures?.[0] && (ctx.settings.pivotRows?.length || ctx.settings.dimension)
      ? []
      : ['Choose row columns and a value column.'],
  Component: PivotTableView,
}

export default pivotViz
