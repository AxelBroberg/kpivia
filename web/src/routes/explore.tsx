// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createFileRoute, Link } from '@tanstack/react-router'
import { ArrowRight, BarChart3, Code2, Table2 } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'

export const Route = createFileRoute('/explore')({
  component: ExplorePage,
})

function ExplorePage() {
  const { t } = useTranslation()
  return (
    <>
      <PageHeader title={t('pages.explore.title')} description={t('pages.explore.description')} />
      <div className="grid gap-4 md:grid-cols-2">
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <BarChart3 aria-hidden="true" className="size-4" />
              {t('builder.title')}
            </CardTitle>
            <CardDescription>{t('pages.explore.builderBody')}</CardDescription>
          </CardHeader>
          <CardContent>
            <Button asChild variant="outline">
              <Link to="/explore/builder">
                {t('pages.explore.builderAction')}
                <ArrowRight aria-hidden="true" />
              </Link>
            </Button>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <Code2 aria-hidden="true" className="size-4" />
              {t('sql.title')}
            </CardTitle>
            <CardDescription>{t('pages.explore.sqlBody')}</CardDescription>
          </CardHeader>
          <CardContent>
            <Button asChild variant="outline">
              <Link to="/explore/sql">
                {t('pages.explore.sqlAction')}
                <ArrowRight aria-hidden="true" />
              </Link>
            </Button>
          </CardContent>
        </Card>
        <Card>
          <CardHeader>
            <CardTitle className="flex items-center gap-2">
              <Table2 aria-hidden="true" className="size-4" />
              {t('grid.title')}
            </CardTitle>
            <CardDescription>{t('pages.explore.gridBody')}</CardDescription>
          </CardHeader>
          <CardContent>
            <Button asChild variant="outline">
              <Link to="/analysis">
                {t('pages.explore.gridAction')}
                <ArrowRight aria-hidden="true" />
              </Link>
            </Button>
          </CardContent>
        </Card>
      </div>
    </>
  )
}
