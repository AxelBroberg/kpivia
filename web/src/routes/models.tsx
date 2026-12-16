// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { Boxes, Plus } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { ApiError } from '@/api/client'
import { modelsQueryOptions } from '@/api/semantic'
import { FormError } from '@/components/auth/fields'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'
import { formatRelative } from '@/lib/format-time'

export const Route = createFileRoute('/models')({
  component: ModelsPage,
})

function ModelsPage() {
  const { t, i18n } = useTranslation()
  const models = useQuery(modelsQueryOptions)

  const newButton = (
    <Button asChild>
      <Link to="/models/$modelId" params={{ modelId: 'new' }}>
        <Plus aria-hidden="true" />
        {t('models.new')}
      </Link>
    </Button>
  )

  return (
    <>
      <PageHeader
        title={t('models.title')}
        description={t('models.description')}
        actions={newButton}
      />
      {models.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : models.isError ? (
        models.error instanceof ApiError && models.error.status === 403 ? (
          <EmptyState icon={Boxes} title={t('models.title')}>
            {t('models.forbidden')}
          </EmptyState>
        ) : (
          <FormError error={models.error} />
        )
      ) : models.data.length === 0 ? (
        <EmptyState icon={Boxes} title={t('models.emptyTitle')} action={newButton}>
          {t('models.emptyBody')}
        </EmptyState>
      ) : (
        <div className="rounded-xl border bg-card">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t('models.name')}</TableHead>
                <TableHead>{t('models.dataSource')}</TableHead>
                <TableHead className="text-right">{t('models.dimensions')}</TableHead>
                <TableHead className="text-right">{t('models.measures')}</TableHead>
                <TableHead className="text-right">{t('models.metrics')}</TableHead>
                <TableHead>{t('models.updated')}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {models.data.map(({ id, model, updatedAt }) => (
                <TableRow key={id}>
                  <TableCell>
                    <Link
                      to="/models/$modelId"
                      params={{ modelId: id }}
                      className="font-medium underline-offset-4 hover:underline pointer-coarse:inline-flex pointer-coarse:min-h-11 pointer-coarse:items-center"
                    >
                      {model.label ?? model.name}
                    </Link>
                    {model.label && (
                      <span className="ml-2 font-mono text-xs text-muted-foreground">
                        {model.name}
                      </span>
                    )}
                    {model.deprecated && (
                      <Badge variant="destructive" className="ml-2">
                        {t('models.deprecated')}
                      </Badge>
                    )}
                    {model.certified && (
                      <Badge variant="success" className="ml-2">
                        {t('models.certified')}
                      </Badge>
                    )}
                  </TableCell>
                  <TableCell className="font-mono text-xs">{model.data_source}</TableCell>
                  <TableCell className="text-right tabular-nums">
                    {model.dimensions?.length ?? 0}
                  </TableCell>
                  <TableCell className="text-right tabular-nums">
                    {model.measures?.length ?? 0}
                  </TableCell>
                  <TableCell className="text-right tabular-nums">
                    {model.metrics?.length ?? 0}
                  </TableCell>
                  <TableCell className="text-muted-foreground">
                    {formatRelative(updatedAt, i18n.language)}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}
    </>
  )
}
