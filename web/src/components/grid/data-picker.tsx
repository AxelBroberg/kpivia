// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { Table2 } from 'lucide-react'
import { useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { modelsQueryOptions } from '@/api/semantic'
import type { GridQuery } from '@/grid/contract'
import { QueryError } from '@/components/admin/common'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { buildFields } from '@/lib/query-builder'

interface Props {
  onOpen: (base: GridQuery['base']) => void
}

/** Pick the metrics and dimensions the grid starts from; steps then work on those columns. */
export function DataPicker({ onOpen }: Props) {
  const { t } = useTranslation()
  const models = useQuery(modelsQueryOptions)
  const fields = useMemo(() => buildFields(models.data ?? []), [models.data])
  const [measures, setMeasures] = useState<string[]>([])
  const [dimensions, setDimensions] = useState<string[]>([])

  if (models.isPending) return <Skeleton className="h-40 w-full" />
  if (models.isError)
    return (
      <QueryError
        error={models.error}
        icon={Table2}
        title={t('grid.title')}
        permission="query.builder"
      />
    )
  if (!fields.length) return <p className="text-sm text-muted-foreground">{t('grid.data.none')}</p>

  const toggle = (set: (f: (x: string[]) => string[]) => void, ref: string, on: boolean) => {
    set((x) => (on ? [...x, ref] : x.filter((r) => r !== ref)))
  }

  const list = (kind: 'measure' | 'dimension', value: string[], set: typeof setMeasures) => (
    <fieldset className="space-y-1">
      <legend className="text-sm font-medium">
        {t(kind === 'measure' ? 'grid.data.measures' : 'grid.data.dimensions')}
      </legend>
      <div className="max-h-48 space-y-1 overflow-auto rounded-md border p-2">
        {fields
          .filter((f) => f.kind === kind)
          .map((f) => (
            <label key={f.ref} className="flex items-center gap-2 text-sm">
              <input
                type="checkbox"
                checked={value.includes(f.ref)}
                onChange={(e) => {
                  toggle(set, f.ref, e.target.checked)
                }}
              />
              {f.label}
              <span className="text-xs text-muted-foreground">{f.modelLabel}</span>
            </label>
          ))}
      </div>
    </fieldset>
  )

  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault()
        onOpen({ measures, dimensions: dimensions.map((field) => ({ field })) })
      }}
    >
      <p className="text-sm text-muted-foreground">{t('grid.data.hint')}</p>
      <div className="grid gap-4 md:grid-cols-2">
        {list('dimension', dimensions, setDimensions)}
        {list('measure', measures, setMeasures)}
      </div>
      <Button type="submit" disabled={!measures.length && !dimensions.length}>
        {t('grid.data.open')}
      </Button>
    </form>
  )
}
