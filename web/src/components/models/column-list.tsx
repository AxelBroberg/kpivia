// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { CatalogTable } from '@/api/datasources'
import type { ModelDefinition } from '@/api/semantic'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  addColumns,
  columnOf,
  removeColumns,
  usableColumns,
  type RemovedFields,
} from '@/lib/model-from-table'

/** Every column of the model's table with a tick: unticking takes it out of the model. */
export function ColumnList({
  model,
  table,
  onChange,
}: {
  model: ModelDefinition
  table: CatalogTable
  onChange: (next: ModelDefinition) => void
}) {
  const { t } = useTranslation()
  const titleId = useId()
  const [search, setSearch] = useState('')
  // What was unticked, so that ticking it again brings back the same fields.
  const [removed, setRemoved] = useState<RemovedFields>({ dimensions: [], measures: [] })

  const dimensions = new Set((model.dimensions ?? []).map(columnOf))
  const measures = new Set((model.measures ?? []).map(columnOf))
  const has = (name: string) => dimensions.has(name) || measures.has(name)
  const columns = usableColumns(table)
  const needle = search.trim().toLowerCase()
  const shown = columns.filter((c) => c.name.toLowerCase().includes(needle))

  const include = (names: string[]) => {
    const wanted = new Set(names.filter((n) => !has(n)))
    const back = <T extends RemovedFields[keyof RemovedFields][number]>(fields: T[]) =>
      fields.filter((f) => wanted.has(columnOf(f) ?? ''))
    const restored = {
      ...model,
      dimensions: [...(model.dimensions ?? []), ...back(removed.dimensions)],
      measures: [...(model.measures ?? []), ...back(removed.measures)],
    }
    const keep = <T extends RemovedFields[keyof RemovedFields][number]>(fields: T[]) =>
      fields.filter((f) => !wanted.has(columnOf(f) ?? ''))
    setRemoved({ dimensions: keep(removed.dimensions), measures: keep(removed.measures) })
    onChange(addColumns(restored, table, undefined, wanted))
  }
  const exclude = (names: string[]) => {
    const out = removeColumns(model, new Set(names))
    setRemoved({
      dimensions: [...removed.dimensions, ...out.removed.dimensions],
      measures: [...removed.measures, ...out.removed.measures],
    })
    onChange(out.model)
  }

  return (
    <section aria-labelledby={titleId} className="mt-4 grid gap-3 rounded-xl border bg-card p-4">
      <div>
        <h2 id={titleId} className="text-base font-semibold">
          {t('models.columnsTitle')}
        </h2>
        <p role="status" className="text-sm text-muted-foreground">
          {t('models.columnsIncluded', {
            count: columns.filter((c) => has(c.name)).length,
            total: columns.length,
          })}
        </p>
      </div>
      <div className="flex flex-wrap gap-2">
        <Input
          type="search"
          aria-label={t('models.searchColumns')}
          placeholder={t('models.searchColumns')}
          className="min-w-40 flex-1"
          value={search}
          onChange={(e) => {
            setSearch(e.target.value)
          }}
        />
        <Button
          variant="outline"
          onClick={() => {
            include(shown.map((c) => c.name))
          }}
        >
          {t('models.includeAll')}
        </Button>
        <Button
          variant="outline"
          onClick={() => {
            exclude(shown.map((c) => c.name))
          }}
        >
          {t('models.removeAll')}
        </Button>
      </div>
      <ul className="grid max-h-[28rem] gap-x-4 overflow-y-auto sm:grid-cols-2">
        {shown.map((c) => (
          <li key={c.name} className="min-w-0">
            <label className="flex min-h-8 items-center gap-2 text-sm pointer-coarse:min-h-11">
              <input
                type="checkbox"
                className="size-4 shrink-0 accent-primary pointer-coarse:size-6"
                checked={has(c.name)}
                onChange={(e) => {
                  if (e.target.checked) include([c.name])
                  else exclude([c.name])
                }}
              />
              <span className="min-w-0 flex-1 truncate" title={c.name}>
                {c.name}
              </span>
              {has(c.name) && (
                <span aria-hidden="true" className="text-xs text-muted-foreground">
                  {t(measures.has(c.name) ? 'models.asMeasure' : 'models.asDimension')}
                </span>
              )}
            </label>
          </li>
        ))}
      </ul>
    </section>
  )
}
