import { createFileRoute } from '@tanstack/react-router'
import { lazy, Suspense, useMemo } from 'react'
import { useTranslation } from 'react-i18next'

import { PageHeader } from '@/components/shell/page'
import { Skeleton } from '@/components/ui/skeleton'
import { createLocalEngine } from '@/grid/engine'
import { sampleOrders } from '@/grid/sample'

// The grid pulls in the formula engine and virtualiser: keep it out of the initial bundle.
const Workbook = lazy(() =>
  import('@/components/grid/workbook').then((m) => ({ default: m.Workbook })),
)

export const Route = createFileRoute('/analysis')({
  component: AnalysisPage,
})

function AnalysisPage() {
  const { t } = useTranslation()
  const engine = useMemo(() => createLocalEngine(sampleOrders()), [])
  return (
    <>
      <PageHeader title={t('grid.title')} description={t('grid.description')} />
      <p className="mb-4 text-xs text-muted-foreground">{t('grid.sampleNote')}</p>
      <Suspense fallback={<Skeleton className="h-96 w-full" />}>
        <Workbook engine={engine} source={{ kind: 'sample', id: 'orders' }} />
      </Suspense>
    </>
  )
}
