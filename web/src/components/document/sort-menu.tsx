// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { ArrowDown, ArrowDownAZ, ArrowUp, ArrowUpDown, X } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { cn } from '@/lib/utils'

import type { SortDir } from './shape'

interface Props {
  /** The column label, for the accessible name. */
  label: string
  /** The column's current sort: direction and place in the order. */
  current: { dir: SortDir; position: number } | undefined
  /** Several columns are sorted: show the place of this one. */
  multiple: boolean
  onSort: (dir: SortDir | undefined) => void
}

const item = 'min-h-11 min-w-44 touch-manipulation gap-2 text-sm'

/** A column header's sort menu: ascending, descending, clear. All targets are 44 px. */
export function SortMenu({ label, current, multiple, onSort }: Props) {
  const { t } = useTranslation()
  const Icon = current ? (current.dir === 'asc' ? ArrowUp : ArrowDown) : ArrowUpDown
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>
        <button
          type="button"
          aria-label={t('documents.sort.menu', { name: label })}
          className={cn(
            'inline-flex min-h-11 min-w-11 touch-manipulation items-center justify-center gap-0.5 rounded-md outline-none hover:bg-accent focus-visible:ring-[3px] focus-visible:ring-ring/50',
            current ? 'text-primary' : 'text-muted-foreground',
          )}
        >
          <Icon aria-hidden="true" className="size-3.5" />
          {current && multiple && (
            <span aria-hidden="true" className="text-[10px] font-semibold tabular-nums">
              {current.position}
            </span>
          )}
        </button>
      </DropdownMenuTrigger>
      {/* The menu is portaled but its events bubble through React: keep them from the header's drag. */}
      <DropdownMenuContent
        align="start"
        onPointerDown={(e) => {
          e.stopPropagation()
        }}
      >
        <DropdownMenuItem
          className={item}
          onSelect={() => {
            onSort('asc')
          }}
        >
          <ArrowDownAZ aria-hidden="true" />
          {t('documents.sort.asc')}
        </DropdownMenuItem>
        <DropdownMenuItem
          className={item}
          onSelect={() => {
            onSort('desc')
          }}
        >
          <ArrowDown aria-hidden="true" />
          {t('documents.sort.desc')}
        </DropdownMenuItem>
        <DropdownMenuItem
          className={item}
          disabled={!current}
          onSelect={() => {
            onSort(undefined)
          }}
        >
          <X aria-hidden="true" />
          {t('documents.sort.clear')}
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
