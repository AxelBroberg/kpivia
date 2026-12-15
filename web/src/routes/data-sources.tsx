import { createFileRoute } from '@tanstack/react-router'
import { Database } from 'lucide-react'

import { SectionPage } from '@/components/shell/section-page'

export const Route = createFileRoute('/data-sources')({
  component: DataSourcesPage,
})

function DataSourcesPage() {
  return <SectionPage section="dataSources" icon={Database} actionTo="/" />
}
