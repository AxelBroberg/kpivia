// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Menu, Search } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import { HelpButton } from '@/help/help-button'
import { isApplePlatform } from '@/lib/platform'

import { LanguageSwitcher } from './language-switcher'
import { ThemeToggle } from './theme-toggle'
import { UserMenu } from './user-menu'

interface TopBarProps {
  onOpenNavigation: () => void
  onOpenCommand: () => void
  /** Warm the lazily loaded command palette before it is opened. */
  onPrefetchCommand: () => void
}

export function TopBar({ onOpenNavigation, onOpenCommand, onPrefetchCommand }: TopBarProps) {
  const { t } = useTranslation()
  const apple = isApplePlatform()

  return (
    <header className="sticky top-0 z-30 flex h-topbar shrink-0 items-center gap-2 border-b bg-background/80 px-3 backdrop-blur-md supports-[backdrop-filter]:bg-background/70 md:px-4">
      <Button
        variant="ghost"
        size="icon-sm"
        className="md:hidden"
        aria-label={t('shell.openNavigation')}
        onClick={onOpenNavigation}
      >
        <Menu aria-hidden="true" />
      </Button>

      <Button
        variant="outline"
        onClick={onOpenCommand}
        onPointerEnter={onPrefetchCommand}
        onFocus={onPrefetchCommand}
        aria-keyshortcuts={apple ? 'Meta+K' : 'Control+K'}
        aria-haspopup="dialog"
        className="h-8 w-full max-w-sm min-w-0 shrink justify-start gap-2 px-2.5 font-normal text-muted-foreground shadow-none sm:w-64 md:w-80"
      >
        <Search aria-hidden="true" />
        <span className="flex-1 truncate text-left">{t('shell.searchPlaceholder')}</span>
        <kbd
          aria-hidden="true"
          className="pointer-events-none hidden h-5 items-center gap-0.5 rounded border bg-muted px-1.5 font-sans text-2xs font-medium text-muted-foreground sm:inline-flex"
        >
          {apple ? '⌘' : 'Ctrl'} K
        </kbd>
      </Button>

      <div className="ml-auto flex items-center gap-1">
        <HelpButton />
        <LanguageSwitcher />
        <ThemeToggle />
        <UserMenu />
      </div>
    </header>
  )
}
