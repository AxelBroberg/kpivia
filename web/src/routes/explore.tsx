import { createFileRoute } from '@tanstack/react-router'
import { Compass } from 'lucide-react'

import { SectionPage } from '@/components/shell/section-page'

export const Route = createFileRoute('/explore')({
  component: ExplorePage,
})

function ExplorePage() {
  return <SectionPage section="explore" icon={Compass} actionTo="/data-sources" />
}
