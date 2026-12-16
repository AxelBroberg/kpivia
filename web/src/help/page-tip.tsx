// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Lightbulb, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'

import { TIP_KEYS } from './topics'
import { useHelp } from './use-help'

const TIPS_STORAGE_KEY = 'kpivia-dismissed-tips'

function readDismissed(): string[] {
  try {
    const value: unknown = JSON.parse(localStorage.getItem(TIPS_STORAGE_KEY) ?? '[]')
    return Array.isArray(value) ? value.filter((v): v is string => typeof v === 'string') : []
  } catch {
    return []
  }
}

/**
 * A short first-use tip for the current screen with a link to the guide. Once
 * dismissed it stays away on this browser (nothing is sent to the server).
 */
export function PageTip() {
  const { t } = useTranslation()
  const help = useHelp()
  const [dismissed, setDismissed] = useState(readDismissed)
  const tip = help?.topic.tip
  if (!help || !tip || dismissed.includes(tip)) return null

  const dismiss = () => {
    const next = [...dismissed, tip]
    setDismissed(next)
    try {
      localStorage.setItem(TIPS_STORAGE_KEY, JSON.stringify(next))
    } catch {
      // Not persisted; the tip stays hidden until the page is reloaded.
    }
  }

  return (
    <aside
      aria-label={t('help.tipLabel')}
      className="mb-6 flex items-start gap-3 rounded-lg border bg-muted/40 px-4 py-3 text-sm"
    >
      <Lightbulb aria-hidden="true" className="mt-0.5 size-4 shrink-0 text-primary" />
      <p className="flex-1">
        {t(TIP_KEYS[tip])}{' '}
        <a
          href={help.url}
          target="_blank"
          rel="noopener noreferrer"
          className="font-medium text-primary underline underline-offset-4"
        >
          {t('help.learnMore')}
        </a>
      </p>
      <Button variant="ghost" size="icon-sm" aria-label={t('help.dismissTip')} onClick={dismiss}>
        <X aria-hidden="true" />
      </Button>
    </aside>
  )
}
