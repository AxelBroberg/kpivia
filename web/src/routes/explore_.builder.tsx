// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createFileRoute } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { OpenAsDocument } from '@/components/document/open-as-document'
import { QueryBuilder } from '@/components/explore/query-builder'
import { PageHeader } from '@/components/shell/page'
import { ensureSections } from '@/i18n/sections'
import type { SemanticQuery } from '@/lib/query-builder'

export const Route = createFileRoute('/explore_/builder')({
  loader: () => ensureSections('documents', 'format'),
  component: BuilderPage,
})

function BuilderPage() {
  const { t } = useTranslation()
  const [query, setQuery] = useState<SemanticQuery | undefined>()
  return (
    <>
      <PageHeader
        title={t('builder.title')}
        description={t('builder.description')}
        actions={
          <OpenAsDocument
            query={query && { kind: 'semantic', ...query }}
            name={t('builder.title')}
          />
        }
      />
      <QueryBuilder onQueryChange={setQuery} />
    </>
  )
}
