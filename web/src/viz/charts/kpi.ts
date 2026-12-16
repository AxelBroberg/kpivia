// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { KpiCard } from '../components/KpiCard'
import type { ComponentVisualization } from '../visualization'

const kpi: ComponentVisualization = {
  type: 'kpi',
  kind: 'component',
  validate: (ctx) => (ctx.settings.measures?.[0] ? [] : ['Choose a value column.']),
  Component: KpiCard,
}

export default kpi
