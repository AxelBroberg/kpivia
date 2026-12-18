// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createFileRoute, Link } from '@tanstack/react-router'
import {
  Activity,
  ClipboardCheck,
  ArrowRight,
  BadgeCheck,
  Building2,
  KeyRound,
  LogIn,
  Palette,
  type LucideIcon,
  RefreshCw,
  ScrollText,
  ShieldCheck,
  UserCog,
  UserRoundX,
  Users,
} from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { SetupChecklist } from '@/components/admin/setup-checklist'
import { PageHeader } from '@/components/shell/page'
import { ensureSections } from '@/i18n/sections'

export const Route = createFileRoute('/admin')({
  loader: () =>
    ensureSections(
      'saml',
      'scim',
      'branding',
      'governance',
      'privacy',
      'workspaces',
      'licenseAdmin',
    ),
  component: AdminPage,
})

interface Area {
  to:
    | '/admin/users'
    | '/admin/roles'
    | '/admin/groups'
    | '/admin/audit'
    | '/admin/privacy'
    | '/admin/governance'
    | '/admin/branding'
    | '/admin/security'
    | '/admin/sso'
    | '/admin/saml'
    | '/admin/scim'
    | '/admin/status'
    | '/admin/workspaces'
    | '/admin/license'
  icon: LucideIcon
  title:
    | 'users.title'
    | 'roles.title'
    | 'groups.title'
    | 'audit.title'
    | 'privacy.title'
    | 'governance.title'
    | 'branding.title'
    | 'mfa.admin.title'
    | 'sso.admin.title'
    | 'saml.admin.title'
    | 'scim.title'
    | 'status.title'
    | 'workspaces.title'
    | 'licenseAdmin.title'
  body:
    | 'adminHome.users'
    | 'adminHome.roles'
    | 'adminHome.groups'
    | 'adminHome.audit'
    | 'privacy.tileBody'
    | 'governance.tileBody'
    | 'branding.tileBody'
    | 'adminHome.security'
    | 'adminHome.sso'
    | 'adminHome.saml'
    | 'adminHome.scim'
    | 'adminHome.status'
    | 'workspaces.tileBody'
    | 'licenseAdmin.tileBody'
}

const areas: Area[] = [
  { to: '/admin/users', icon: Users, title: 'users.title', body: 'adminHome.users' },
  { to: '/admin/roles', icon: KeyRound, title: 'roles.title', body: 'adminHome.roles' },
  { to: '/admin/groups', icon: UserCog, title: 'groups.title', body: 'adminHome.groups' },
  { to: '/admin/audit', icon: ScrollText, title: 'audit.title', body: 'adminHome.audit' },
  { to: '/admin/privacy', icon: UserRoundX, title: 'privacy.title', body: 'privacy.tileBody' },
  { to: '/admin/branding', icon: Palette, title: 'branding.title', body: 'branding.tileBody' },
  {
    to: '/admin/governance',
    icon: ClipboardCheck,
    title: 'governance.title',
    body: 'governance.tileBody',
  },
  {
    to: '/admin/security',
    icon: ShieldCheck,
    title: 'mfa.admin.title',
    body: 'adminHome.security',
  },
  { to: '/admin/sso', icon: LogIn, title: 'sso.admin.title', body: 'adminHome.sso' },
  { to: '/admin/saml', icon: LogIn, title: 'saml.admin.title', body: 'adminHome.saml' },
  { to: '/admin/scim', icon: RefreshCw, title: 'scim.title', body: 'adminHome.scim' },
  { to: '/admin/status', icon: Activity, title: 'status.title', body: 'adminHome.status' },
  {
    to: '/admin/workspaces',
    icon: Building2,
    title: 'workspaces.title',
    body: 'workspaces.tileBody',
  },
  {
    to: '/admin/license',
    icon: BadgeCheck,
    title: 'licenseAdmin.title',
    body: 'licenseAdmin.tileBody',
  },
]

function AdminPage() {
  const { t } = useTranslation()
  return (
    <>
      <PageHeader title={t('pages.admin.title')} description={t('pages.admin.description')} />
      <SetupChecklist />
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
