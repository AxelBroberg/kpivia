// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import { FileQuestion, Folder, Languages } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { myPermissionsQueryOptions } from '@/api/access'
import { type SearchResult, searchQueryOptions } from '@/api/content'
import { Badge } from '@/components/ui/badge'
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import { changeLanguage, LANGUAGES, NATIVE_NAMES } from '@/i18n'
import { useTheme } from '@/lib/theme'

import { visibleNavItems } from './nav-items'
import { themeOptions } from './theme-options'

interface CommandMenuProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** Cmd/Ctrl+K palette: jump to a section or change preferences. Lazily loaded. */
export default function CommandMenu({ open, onOpenChange }: CommandMenuProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const permissions = useQuery(myPermissionsQueryOptions)
  const { setTheme } = useTheme()
  const [input, setInput] = useState('')
  const [term, setTerm] = useState('')
  useEffect(() => {
    const timer = setTimeout(() => {
      setTerm(input.trim())
    }, 200)
    return () => {
      clearTimeout(timer)
    }
  }, [input])
  // Content search runs on the server, which filters by what you may see.
  const found = useQuery({ ...searchQueryOptions(term), enabled: open && term.length >= 2 })
  const results: SearchResult[] = term.length >= 2 ? (found.data ?? []) : []

  const openResult = (r: SearchResult) => {
    run(() =>
      r.type === 'collection'
        ? navigate({ to: '/collections', search: { c: r.id } })
        : navigate({ to: '/questions/$questionId', params: { questionId: r.id } }),
    )
  }

  const run = (action: () => unknown) => {
    onOpenChange(false)
    void action()
  }

  return (
    <CommandDialog
      open={open}
      onOpenChange={onOpenChange}
      title={t('command.title')}
      description={t('command.description')}
    >
      <CommandInput placeholder={t('command.placeholder')} value={input} onValueChange={setInput} />
      <CommandList label={t('command.results')}>
        <CommandEmpty>{t('command.empty')}</CommandEmpty>
        {results.length > 0 && (
          <CommandGroup heading={t('command.content')}>
            {results.map((r) => {
              const Icon = r.type === 'collection' ? Folder : FileQuestion
              return (
                <CommandItem
                  key={r.id}
                  // Server results already match; keep cmdk's own filter from hiding them.
                  value={`content ${input} ${r.name} ${r.id}`}
                  onSelect={() => {
                    openResult(r)
                  }}
                >
                  <Icon aria-hidden="true" />
                  <span className="truncate">{r.name}</span>
                  {r.signals && (
                    <Badge variant="warning" className="shrink-0">
                      {r.signals.deprecatedUpstream > 0
                        ? t('lineage.signals.builtOnDeprecated')
                        : t('lineage.signals.builtOnStale')}
                    </Badge>
                  )}
                  <span className="ml-auto shrink-0 text-xs text-muted-foreground">
                    {r.collectionName
                      ? t('command.collectionIn', { name: r.collectionName })
                      : t(
                          r.type === 'collection'
                            ? 'command.typeCollection'
                            : 'command.typeQuestion',
                        )}
                  </span>
                </CommandItem>
              )
            })}
          </CommandGroup>
        )}
        <CommandGroup heading={t('command.navigation')}>
          {visibleNavItems(permissions.data).map(({ to, labelKey, icon: Icon }) => (
            <CommandItem
              key={to}
              value={`nav ${t(labelKey)}`}
              onSelect={() => {
                run(() => navigate({ to }))
              }}
            >
              <Icon aria-hidden="true" />
              {t(labelKey)}
            </CommandItem>
          ))}
        </CommandGroup>
        <CommandGroup heading={t('command.preferences')}>
          {themeOptions.map(({ value, icon: Icon }) => (
            <CommandItem
              key={value}
              value={`theme ${t(`theme.${value}`)}`}
              onSelect={() => {
                run(() => {
                  setTheme(value)
                })
              }}
            >
              <Icon aria-hidden="true" />
              {t('command.themeTo', { theme: t(`theme.${value}`) })}
            </CommandItem>
          ))}
          {LANGUAGES.map((language) => (
            <CommandItem
              key={language}
              value={`language ${NATIVE_NAMES[language]}`}
              onSelect={() => {
                run(() => changeLanguage(language))
              }}
            >
              <Languages aria-hidden="true" />
              {t('command.languageTo', { language: NATIVE_NAMES[language] })}
            </CommandItem>
          ))}
        </CommandGroup>
      </CommandList>
    </CommandDialog>
  )
}
