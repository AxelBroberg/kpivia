import { createFileRoute } from '@tanstack/react-router'
import { LayoutDashboard } from 'lucide-react'

import { SectionPage } from '@/components/shell/section-page'

export const Route = createFileRoute('/dashboards')({
  component: DashboardsPage,
})

function DashboardsPage() {
  return <SectionPage section="dashboards" icon={LayoutDashboard} actionTo="/explore" />
}
