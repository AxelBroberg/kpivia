// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { DataTable } from '../components/DataTable'
import type { ComponentVisualization } from '../visualization'

const table: ComponentVisualization = {
  type: 'table',
  kind: 'component',
  Component: DataTable,
}

export default table
