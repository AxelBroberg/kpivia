import { createFileRoute } from '@tanstack/react-router'
import { Library } from 'lucide-react'

import { SectionPage } from '@/components/shell/section-page'

export const Route = createFileRoute('/collections')({
  component: CollectionsPage,
})

function CollectionsPage() {
  return <SectionPage section="collections" icon={Library} actionTo="/dashboards" />
}
