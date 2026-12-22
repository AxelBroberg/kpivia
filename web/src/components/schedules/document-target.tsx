// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { contentListOptions } from '@/api/dashboards'
import { SelectField } from '@/components/datasources/source-form'

export function DocumentPicker({
  value,
  onChange,
  fixed,
}: {
  value: string
  onChange: (id: string, name: string) => void
  fixed: boolean
}) {
  const { t } = useTranslation()
  const documents = useQuery(contentListOptions('document'))
  const items = documents.data ?? []
  if (fixed) {
    return <p className="text-sm">{items.find((d) => d.id === value)?.name ?? value}</p>
  }
  return (
    <SelectField
      label={t('schedules.form.document')}
      value={value}
      required
      onChange={(e) => {
        const id = e.target.value
        onChange(id, items.find((d) => d.id === id)?.name ?? '')
      }}
    >
      <option value="">{t('schedules.form.documentPlaceholder')}</option>
      {items.map((d) => (
        <option key={d.id} value={d.id}>
          {d.name}
        </option>
      ))}
    </SelectField>
  )
}
