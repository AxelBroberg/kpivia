// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useId } from 'react'
import { useTranslation } from 'react-i18next'

import type { Collection } from '@/api/content'
import { flattenCollections } from '@/lib/collection-tree'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'

interface CollectionPickerProps {
  collections: Collection[]
  value: string
  onChange: (id: string) => void
  /** Collection that cannot be chosen (for example the one being edited). */
  disabledId?: string
}

/** Labelled select of collections, with a "none" choice meaning private. */
export function CollectionPicker({
  collections,
  value,
  onChange,
  disabledId,
}: CollectionPickerProps) {
  const { t } = useTranslation()
  const id = useId()
  return (
    <div className="grid gap-2">
      <Label htmlFor={id}>{t('content.collection')}</Label>
      <NativeSelect
        id={id}
        value={value}
        onChange={(e) => {
          onChange(e.target.value)
        }}
      >
        <option value="">{t('content.noCollection')}</option>
        {flattenCollections(collections).map(({ collection, depth }) => (
          <option key={collection.id} value={collection.id} disabled={collection.id === disabledId}>
            {'  '.repeat(depth)}
            {collection.name}
          </option>
        ))}
      </NativeSelect>
    </div>
  )
}
