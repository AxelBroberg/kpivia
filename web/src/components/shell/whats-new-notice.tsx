// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { Sparkles, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { versionQueryOptions } from '@/api/queries'
import { Button } from '@/components/ui/button'

const SEEN_KEY = 'kpivia-seen-version'

function readSeen(): string | null {
  try {
    return localStorage.getItem(SEEN_KEY)
  } catch {
    return null
  }
}

function writeSeen(version: string) {
  try {
    localStorage.setItem(SEEN_KEY, version)
  } catch {
    // Not persisted; the note shows again next time.
  }
}

/**
 * Tells people that Kpivia was upgraded since they last looked, with a link
 * to the release notes. A first visit only records the version, so new
 * installations and new browsers do not show it. Development builds never do.
 */
export function WhatsNewNotice() {
  const { t } = useTranslation()
  const version = useQuery(versionQueryOptions).data?.version
  const [seen, setSeen] = useState(readSeen)
  const firstVisit = version !== undefined && version !== 'dev' && seen === null
  useEffect(() => {
    if (firstVisit) writeSeen(version)
  }, [firstVisit, version])
  if (!version || version === 'dev' || firstVisit || seen === version) return null
  return (
    <section
      aria-label={t('whatsNew.region')}
      className="mb-3 flex items-center gap-3 rounded-lg border bg-card px-3 py-2"
    >
      <Sparkles aria-hidden="true" className="size-5 shrink-0" />
      <p className="flex-1 text-sm">{t('whatsNew.body', { version })}</p>
      <Button asChild variant="outline" size="sm">
        <a
          href={`https://github.com/AxelBroberg/kpivia/releases/tag/v${version}`}
          target="_blank"
          rel="noreferrer noopener"
        >
          {t('whatsNew.link')}
        </a>
      </Button>
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label={t('whatsNew.dismiss')}
        onClick={() => {
          writeSeen(version)
          setSeen(version)
        }}
      >
        <X aria-hidden="true" />
      </Button>
    </section>
  )
}
