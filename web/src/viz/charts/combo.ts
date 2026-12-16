// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { EChartsVisualization } from '../visualization'
import { buildCartesian, validateCartesian } from './cartesian'

const combo: EChartsVisualization = {
  type: 'combo',
  kind: 'echarts',
  validate: validateCartesian,
  buildOption: (ctx) => buildCartesian(ctx, 'combo'),
}

export default combo
