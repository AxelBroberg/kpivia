import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { lazy, Suspense, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { checkGridFormula, createServerEngine, gridFunctionsQueryOptions } from '@/api/grid'
import { DataPicker } from '@/components/grid/data-picker'
import { PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import type { GridQuery } from '@/grid/contract'
import { createLocalEngine } from '@/grid/engine'
import { sampleOrders } from '@/grid/sample'
import { toFnDocs } from '@/grid/server-functions'

// The grid pulls in the formula engine and virtualiser: keep it out of the initial bundle.
const Workbook = lazy(() =>
  import('@/components/grid/workbook').then((m) => ({ default: m.Workbook })),
)

export const Route = createFileRoute('/analysis')({
  component: AnalysisPage,
})

type Source = { kind: 'choose' } | { kind: 'sample' } | { kind: 'model'; base: GridQuery['base'] }

function AnalysisPage() {
  const { t } = useTranslation()
  const [source, setSource] = useState<Source>({ kind: 'choose' })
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
            <Button
              variant="outline"
              onClick={() => {
                setSource({ kind: 'choose' })
              }}
            >
              {t('grid.data.change')}
            </Button>
          )
        }
      />
      {source.kind === 'choose' && (
        <div className="space-y-6">
          <DataPicker
            onOpen={(base) => {
              setSource({ kind: 'model', base })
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
            engine={server}
            base={source.base}
            docs={docs}
            checkFormula={checkGridFormula}
          />
        </Suspense>
      )}
    </>
  )
}
