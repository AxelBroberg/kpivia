// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useTranslation } from 'react-i18next'

import type { QuickCalc } from '@/grid/contract'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { isNumericType } from '@/viz/result'
import type { ResultColumn } from '@/viz/types'

import type { DialogKind } from './step-dialogs'

const QUICK: QuickCalc[] = [
  'running_sum',
  'pct_total',
  'diff_prev',
  'pct_change',
  'rank',
  'moving_avg',
  'ytd',
  'yoy',
]

interface Props {
  column: ResultColumn
  trigger: React.ReactNode
  onSort: (dir: 'asc' | 'desc') => void
  onDialog: (kind: DialogKind) => void
  onQuick: (calc: QuickCalc) => void
  onHide: () => void
  onFormat: () => void
}

/** Header menu: every common group, threshold and calculation is two clicks away. */
export function ColumnMenu({
  column,
  trigger,
  onSort,
  onDialog,
  onQuick,
  onHide,
  onFormat,
}: Props) {
  const { t } = useTranslation()
  const numeric = isNumericType(column.type)
  return (
    <DropdownMenu>
      <DropdownMenuTrigger asChild>{trigger}</DropdownMenuTrigger>
      <DropdownMenuContent align="start" className="w-60">
        <DropdownMenuItem
          onSelect={() => {
            onSort('asc')
          }}
        >
          {t('grid.menu.sortAsc')}
        </DropdownMenuItem>
        <DropdownMenuItem
          onSelect={() => {
            onSort('desc')
          }}
        >
          {t('grid.menu.sortDesc')}
        </DropdownMenuItem>
        <DropdownMenuSeparator />
        <DropdownMenuItem
          onSelect={() => {
            onDialog('filter')
          }}
        >
          {t('grid.menu.filter')}
        </DropdownMenuItem>
        <DropdownMenuItem
          onSelect={() => {
            onDialog('summarize')
          }}
        >
          {numeric ? t('grid.menu.groupSum') : t('grid.menu.sumBy')}
        </DropdownMenuItem>
        {numeric ? (
          <DropdownMenuItem
            onSelect={() => {
              onDialog('bucket')
            }}
          >
            {t('grid.menu.bucket')}
          </DropdownMenuItem>
        ) : (
          <DropdownMenuItem
            onSelect={() => {
              onDialog('group')
            }}
          >
            {t('grid.menu.groups')}
          </DropdownMenuItem>
        )}
        {numeric && (
          <DropdownMenuItem
            onSelect={() => {
              onDialog('topn')
            }}
          >
            {t('grid.menu.topn')}
          </DropdownMenuItem>
        )}
        {numeric && (
          <DropdownMenuSub>
            <DropdownMenuSubTrigger>{t('grid.menu.quick')}</DropdownMenuSubTrigger>
            <DropdownMenuSubContent>
              {QUICK.map((q) => (
                <DropdownMenuItem
                  key={q}
                  onSelect={() => {
                    onQuick(q)
                  }}
                >
                  {t(`grid.quick.${q}`)}
                </DropdownMenuItem>
              ))}
            </DropdownMenuSubContent>
          </DropdownMenuSub>
        )}
        <DropdownMenuSeparator />
        {numeric && (
          <DropdownMenuItem onSelect={onFormat}>{t('grid.menu.format')}</DropdownMenuItem>
        )}
        <DropdownMenuItem onSelect={onHide}>{t('grid.menu.hide')}</DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}
