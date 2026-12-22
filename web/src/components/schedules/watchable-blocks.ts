// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'

import { documentQueryOptions } from '@/api/documents'
import type { DocumentDefinition } from '@/components/document/model'
import { readableName } from '@/components/document/objects'

/** A table or chart of a document, as something an alert can watch. */
export interface WatchableBlock {
  id: string
  label: string
  columns: string[]
}

export function watchableBlocks(definition: DocumentDefinition): WatchableBlock[] {
  const seen = new Map<string, number>()
  return definition.reports.flatMap((report) =>
    report.blocks.flatMap((block) => {
      // Variables (`v:...`) are calculated on screen, so the server cannot watch them.
      const columns = [
        ...new Set(
          Object.values(block.assignment ?? {})
            .flat()
            .filter((c): c is string => typeof c === 'string' && !c.startsWith('v:')),
        ),
      ]
      if (!block.queryId || columns.length === 0) return []
      const name = `${report.name}: ${columns.map(readableName).join(', ')}`
      const n = (seen.get(name) ?? 0) + 1
      seen.set(name, n)
      return [{ id: block.id, label: n > 1 ? `${name} (${String(n)})` : name, columns }]
    }),
  )
}

export function useWatchableBlocks(documentId: string) {
  const doc = useQuery({ ...documentQueryOptions(documentId), enabled: documentId !== '' })
  return {
    loaded: doc.isSuccess,
    blocks: doc.data ? watchableBlocks(doc.data.definition as DocumentDefinition) : [],
  }
}
