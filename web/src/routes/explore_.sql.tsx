// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createFileRoute } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { OpenAsDocument } from '@/components/document/open-as-document'
import { SqlWorkbench } from '@/components/explore/sql-workbench'
import { PageHeader } from '@/components/shell/page'
import { ensureSections } from '@/i18n/sections'

export const Route = createFileRoute('/explore_/sql')({
  loader: () => ensureSections('documents'),
  component: SqlPage,
})

function SqlPage() {
  const { t } = useTranslation()
  const [value, setValue] = useState<{ dataSourceId: string; sql: string } | undefined>()
  return (
    <>
      <PageHeader
        title={t('sql.title')}
        description={t('sql.description')}
        actions={
          <OpenAsDocument query={value && { kind: 'sql', ...value }} name={t('sql.title')} />
        }
      />
      <SqlWorkbench onChange={setValue} />
    </>
  )
}
