// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { CircleHelp } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip'

import { useHelp } from './use-help'

/** Top bar link to the user guide page for the current screen. */
export function HelpButton() {
  const { t } = useTranslation()
  const help = useHelp()
  if (!help) return null

  return (
    <Tooltip>
      <TooltipTrigger asChild>
        <Button variant="ghost" size="icon-sm" asChild>
          <a href={help.url} target="_blank" rel="noopener noreferrer" aria-label={t('help.open')}>
            <CircleHelp aria-hidden="true" />
          </a>
        </Button>
      </TooltipTrigger>
      <TooltipContent>{t('help.openShort')}</TooltipContent>
    </Tooltip>
  )
}
