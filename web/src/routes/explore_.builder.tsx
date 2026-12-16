// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createFileRoute } from '@tanstack/react-router'
import { useTranslation } from 'react-i18next'

import { QueryBuilder } from '@/components/explore/query-builder'
import { PageHeader } from '@/components/shell/page'
import { ensureSections } from '@/i18n/sections'

export const Route = createFileRoute('/explore_/builder')({
  loader: () => ensureSections('format'),
  component: BuilderPage,
})

function BuilderPage() {
  const { t } = useTranslation()
  return (
    <>
      <PageHeader title={t('builder.title')} description={t('builder.description')} />
      <QueryBuilder />
    </>
  )
}
