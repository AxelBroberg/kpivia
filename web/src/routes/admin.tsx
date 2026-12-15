import { createFileRoute } from '@tanstack/react-router'
import { ShieldCheck } from 'lucide-react'

import { SectionPage } from '@/components/shell/section-page'

export const Route = createFileRoute('/admin')({
  component: AdminPage,
})

function AdminPage() {
  return <SectionPage section="admin" icon={ShieldCheck} actionTo="/admin/users" />
}
