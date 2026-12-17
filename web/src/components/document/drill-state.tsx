// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useCallback, useMemo, useState } from 'react'

import { DrillContext } from './drill-context'
import type { Drill } from './hierarchies'

/** Keeps the drill path of every block for the life of the open document. */
export function DrillProvider({ children }: { children: React.ReactNode }) {
  const [drills, setDrills] = useState<Readonly<Record<string, Drill>>>({})
  const set = useCallback((blockId: string, drill: Drill | undefined) => {
    setDrills((prev) => {
      if (drill) return { ...prev, [blockId]: drill }
      if (!(blockId in prev)) return prev
      return Object.fromEntries(Object.entries(prev).filter(([id]) => id !== blockId))
    })
  }, [])
  const value = useMemo(() => ({ drills, set }), [drills, set])
  return <DrillContext.Provider value={value}>{children}</DrillContext.Provider>
}
