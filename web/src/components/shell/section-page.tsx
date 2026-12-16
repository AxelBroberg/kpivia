// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Link, type LinkProps } from '@tanstack/react-router'
import { ArrowRight, type LucideIcon } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'

import { EmptyState, PageHeader } from './page'

export type Section = 'explore' | 'dashboards' | 'collections' | 'dataSources' | 'admin'

interface SectionPageProps {
  section: Section
  icon: LucideIcon
  actionTo: LinkProps['to']
}

/** Page for a section that has no content yet: header plus an empty state. */
export function SectionPage({ section, icon, actionTo }: SectionPageProps) {
  const { t } = useTranslation()

  return (
    <>
      <PageHeader
        title={t(`pages.${section}.title`)}
        description={t(`pages.${section}.description`)}
        actions={<Badge variant="secondary">{t('common.comingSoon')}</Badge>}
      />
      <EmptyState
        icon={icon}
        title={t(`pages.${section}.emptyTitle`)}
        action={
          <Button asChild variant="outline">
            <Link to={actionTo}>
              {t(`pages.${section}.action`)}
              <ArrowRight aria-hidden="true" />
            </Link>
          </Button>
        }
      >
        {t(`pages.${section}.emptyBody`)}
      </EmptyState>
    </>
  )
}
