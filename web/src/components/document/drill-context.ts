// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createContext, useCallback, useContext } from 'react'

import type { Drill } from './hierarchies'

/**
 * The drill path of every block of the open document. It is state of this
 * session only: nothing is saved in the document and a reload starts every
 * block at the top again. The provider is in drill-state.tsx.
 */
export interface DrillApi {
  drills: Readonly<Record<string, Drill>>
  set: (blockId: string, drill: Drill | undefined) => void
}

export const NO_DRILL: DrillApi = { drills: {}, set: () => undefined }
export const DrillContext = createContext<DrillApi>(NO_DRILL)

/** The drill of one block and how to change it; outside a provider a block cannot be drilled. */
export function useBlockDrill(
  blockId: string,
): [Drill | undefined, (d: Drill | undefined) => void] {
  const { drills, set } = useContext(DrillContext)
  const setBlock = useCallback(
    (d: Drill | undefined) => {
      set(blockId, d)
    },
    [set, blockId],
  )
  return [drills[blockId], setBlock]
}

/** Whether drill state is kept here (false outside a provider, as in exports). */
export const useCanDrill = () => useContext(DrillContext) !== NO_DRILL
