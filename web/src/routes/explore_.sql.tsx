// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createFileRoute } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { SqlWorkbench } from '@/components/explore/sql-workbench'
import { PageHeader } from '@/components/shell/page'

export const Route = createFileRoute('/explore_/sql')({
  component: SqlPage,
})

function SqlPage() {
  const { t } = useTranslation()
  return (
    <>
      <PageHeader title={t('sql.title')} description={t('sql.description')} />
      <SqlWorkbench />
    </>
  )
}
