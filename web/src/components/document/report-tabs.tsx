// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Pencil, Plus, Trash2 } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

import type { DocumentReport } from './model'

interface ReportTabsProps {
  reports: DocumentReport[]
  activeId: string
  readOnly: boolean
  onSelect: (id: string) => void
  onAdd: () => void
  onRename: (id: string, name: string) => void
  onRemove: (id: string) => void
}

const iconButton =
  'flex size-11 shrink-0 touch-manipulation items-center justify-center rounded-md outline-none hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:pointer-events-none disabled:opacity-40'

/** The reports of a document as tabs along the bottom, with add, rename and delete. */
export function ReportTabs({
  reports,
  activeId,
  readOnly,
  onSelect,
  onAdd,
  onRename,
  onRemove,
}: ReportTabsProps) {
  const { t } = useTranslation()
  const [renaming, setRenaming] = useState<string | null>(null)
  return (
    <div className="flex items-center gap-1 overflow-x-auto border-t bg-muted/50 px-2">
      <div
        role="tablist"
        aria-label={t('documents.tabs.label')}
        className="flex items-center gap-1"
      >
        {reports.map((r) => {
          const active = r.id === activeId
          return renaming === r.id ? (
            <Input
              key={r.id}
              ref={(el) => {
                el?.focus()
              }}
              aria-label={t('documents.tabs.renameLabel')}
              defaultValue={r.name}
              maxLength={200}
              className="h-11 w-40"
              onBlur={(e) => {
                onRename(r.id, e.target.value)
                setRenaming(null)
              }}
              onKeyDown={(e) => {
                if (e.key === 'Enter') e.currentTarget.blur()
                if (e.key === 'Escape') setRenaming(null)
              }}
            />
          ) : (
            <button
              key={r.id}
              type="button"
              role="tab"
              aria-selected={active}
              onClick={() => {
                onSelect(r.id)
              }}
              className={cn(
                'min-h-11 min-w-11 shrink-0 touch-manipulation rounded-t-md px-4 text-sm outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50',
                active ? 'bg-background font-medium shadow-xs' : 'hover:bg-accent',
              )}
            >
              {r.name}
            </button>
          )
        })}
      </div>
      {!readOnly && (
        <>
          <button
            type="button"
            className={iconButton}
            aria-label={t('documents.tabs.add')}
            onClick={onAdd}
          >
            <Plus aria-hidden="true" className="size-4" />
          </button>
          <button
            type="button"
            className={iconButton}
            aria-label={t('documents.tabs.rename')}
            onClick={() => {
              setRenaming(activeId)
            }}
          >
            <Pencil aria-hidden="true" className="size-4" />
          </button>
          <button
            type="button"
            className={iconButton}
            aria-label={t('documents.tabs.remove')}
            title={reports.length <= 1 ? t('documents.tabs.removeLast') : undefined}
            disabled={reports.length <= 1}
            onClick={() => {
              onRemove(activeId)
            }}
          >
            <Trash2 aria-hidden="true" className="size-4" />
          </button>
        </>
      )}
      <span className="ml-auto shrink-0 px-3 text-xs text-muted-foreground">
        {t('documents.tabs.layout')}
      </span>
    </div>
  )
}
