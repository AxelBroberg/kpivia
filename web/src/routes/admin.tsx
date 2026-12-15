import { createFileRoute, Link } from '@tanstack/react-router'
import {
  ArrowRight,
  KeyRound,
  type LucideIcon,
  ScrollText,
  SlidersHorizontal,
  UserCog,
  Users,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { PageHeader } from '@/components/shell/page'

export const Route = createFileRoute('/admin')({
  component: AdminPage,
})

interface Area {
  to: '/admin/users' | '/admin/roles' | '/admin/groups' | '/admin/audit' | '/admin/settings'
  icon: LucideIcon
  title: 'users.title' | 'roles.title' | 'groups.title' | 'audit.title' | 'settings.title'
  body:
    | 'adminHome.users'
    | 'adminHome.roles'
    | 'adminHome.groups'
    | 'adminHome.audit'
    | 'adminHome.settings'
}

const areas: Area[] = [
  { to: '/admin/users', icon: Users, title: 'users.title', body: 'adminHome.users' },
  { to: '/admin/roles', icon: KeyRound, title: 'roles.title', body: 'adminHome.roles' },
  { to: '/admin/groups', icon: UserCog, title: 'groups.title', body: 'adminHome.groups' },
  { to: '/admin/audit', icon: ScrollText, title: 'audit.title', body: 'adminHome.audit' },
  {
    to: '/admin/settings',
    icon: SlidersHorizontal,
    title: 'settings.title',
    body: 'adminHome.settings',
  },
]

function AdminPage() {
  const { t } = useTranslation()
  return (
    <>
      <PageHeader title={t('pages.admin.title')} description={t('pages.admin.description')} />
      <ul className="grid gap-4 sm:grid-cols-2">
        {areas.map(({ to, icon: Icon, title, body }) => (
          <li key={to}>
            <Link
              to={to}
              className="group flex h-full items-start gap-4 rounded-xl border bg-card p-5 transition-colors hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 focus-visible:outline-none"
            >
              <span className="flex size-10 shrink-0 items-center justify-center rounded-lg bg-brand-subtle text-brand ring-1 ring-brand/15">
                <Icon aria-hidden="true" className="size-5" />
              </span>
              <span className="grid gap-1">
                <span className="flex items-center gap-1.5 font-medium">
                  {t(title)}
                  <ArrowRight
                    aria-hidden="true"
                    className="size-4 opacity-0 transition-opacity group-hover:opacity-100"
                  />
                </span>
                <span className="text-sm text-muted-foreground">{t(body)}</span>
              </span>
            </Link>
          </li>
        ))}
      </ul>
    </>
  )
}
