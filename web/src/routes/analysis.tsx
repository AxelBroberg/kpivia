// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { lazy, Suspense, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { checkGridFormula, createServerEngine, gridFunctionsQueryOptions } from '@/api/grid'
import { DataPicker } from '@/components/grid/data-picker'
import { PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { ensureSections } from '@/i18n/sections'
import { AnalysisMenu } from '@/components/grid/analysis-menu'
import type { Analysis } from '@/api/analyses'
import type { GridQuery } from '@/grid/contract'
import { createLocalEngine } from '@/grid/engine'
import { sampleOrders } from '@/grid/sample'
import { toFnDocs } from '@/grid/server-functions'

// The grid pulls in the formula engine and virtualiser: keep it out of the initial bundle.
const Workbook = lazy(() =>
  import('@/components/grid/workbook').then((m) => ({ default: m.Workbook })),
)

export const Route = createFileRoute('/analysis')({
  loader: () => ensureSections('grid', 'format'),
  component: AnalysisPage,
})

interface Saved {
  id: string
  name: string
  version: number
}

type Source =
  | { kind: 'choose' }
  | { kind: 'sample' }
  | { kind: 'model'; base: GridQuery['base']; saved?: Saved; initial?: GridQuery; key: number }

function AnalysisPage() {
  const { t } = useTranslation()
  const [source, setSource] = useState<Source>({ kind: 'choose' })
  const [latest, setLatest] = useState<GridQuery | undefined>()
  const opened = (a: Analysis): Source => ({
    kind: 'model',
    base: a.definition.query.base,
    initial: a.definition.query,
    saved: { id: a.id, name: a.name, version: a.version },
    key: Date.now(),
  })
  const sample = useMemo(() => createLocalEngine(sampleOrders()), [])
  const server = useMemo(() => createServerEngine(), [])
  const functions = useQuery({ ...gridFunctionsQueryOptions, enabled: source.kind === 'model' })
  const docs = useMemo(
    () => (functions.data ? toFnDocs(functions.data.functions) : undefined),
    [functions.data],
  )

  return (
    <>
      <PageHeader
        title={t('grid.title')}
        description={t('grid.description')}
        actions={
          source.kind !== 'choose' && (
            <>
              {source.kind === 'model' && (
                <AnalysisMenu
                  current={source.saved}
                  query={latest}
                  onSaved={(a) => {
                    setSource({ ...source, saved: { id: a.id, name: a.name, version: a.version } })
                  }}
                  onOpen={(a) => {
                    setSource(opened(a))
                  }}
                />
              )}
              <Button
                variant="outline"
                onClick={() => {
                  setSource({ kind: 'choose' })
                }}
              >
                {t('grid.data.change')}
              </Button>
            </>
          )
        }
      />
      {source.kind === 'choose' && (
        <div className="space-y-6">
          <DataPicker
            onOpen={(base) => {
              setSource({ kind: 'model', base, key: Date.now() })
            }}
          />
          <AnalysisMenu
            onSaved={() => undefined}
            onOpen={(a) => {
              setSource(opened(a))
            }}
          />
          <div className="border-t pt-4">
            <p className="mb-2 text-sm text-muted-foreground">{t('grid.sampleNote')}</p>
            <Button
              variant="outline"
              onClick={() => {
                setSource({ kind: 'sample' })
              }}
            >
              {t('grid.data.sample')}
            </Button>
          </div>
        </div>
      )}
      {source.kind === 'sample' && (
        <Suspense fallback={<Skeleton className="h-96 w-full" />}>
          <Workbook engine={sample} base={{ measures: [], dimensions: [] }} />
        </Suspense>
      )}
      {source.kind === 'model' && (
        <Suspense fallback={<Skeleton className="h-96 w-full" />}>
          <Workbook
            key={source.key}
            engine={server}
            base={source.base}
            initial={source.initial}
            onQueryChange={setLatest}
            docs={docs}
            checkFormula={checkGridFormula}
            serverPivot
            explainable
          />
        </Suspense>
      )}
    </>
  )
}
