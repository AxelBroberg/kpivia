// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Table2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { type InputTable, inputTablesOptions } from '@/api/inputs'
import { PublicationDialog } from '@/components/inputs/publication-dialog'
import { EmptyState, PageHeader } from '@/components/shell/page'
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

export const Route = createFileRoute('/input-tables')({
  component: InputTablesPage,
})

function InputTablesPage() {
  const { t } = useTranslation()
  const list = useQuery(inputTablesOptions())
  const [publishing, setPublishing] = useState<InputTable>()

  return (
    <>
      <PageHeader title={t('inputTables.title')} description={t('inputTables.description')} />
      {list.isPending ? (
        <Skeleton className="h-40 w-full" />
      ) : list.isError ? (
        <p role="alert" className="text-sm text-destructive">
          {t('inputTables.loadError')}
        </p>
      ) : list.data.length === 0 ? (
        <EmptyState icon={Table2} title={t('inputTables.empty')}>
          {t('inputTables.emptyBody')}
        </EmptyState>
      ) : (
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('inputTables.name')}</TableHead>
              <TableHead>{t('inputTables.access')}</TableHead>
              <TableHead>
                <span className="sr-only">{t('inputTables.actions')}</span>
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {list.data.map((tab) => (
              <TableRow key={tab.id}>
                <TableCell className="font-medium">{tab.name}</TableCell>
                <TableCell>{t(`inputTables.level.${tab.level}`)}</TableCell>
                <TableCell className="text-right">
                  {tab.level === 'manage' && (
                    <Button
                      variant="outline"
                      size="sm"
                      aria-label={t('inputTables.publishAria', { name: tab.name })}
                      onClick={() => {
                        setPublishing(tab)
                      }}
                    >
                      {t('inputTables.publishing')}
                    </Button>
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      )}
      {publishing && (
        <PublicationDialog
          table={publishing}
          onClose={() => {
            setPublishing(undefined)
          }}
        />
      )}
    </>
  )
}
