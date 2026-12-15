import { useNavigate } from '@tanstack/react-router'
import { Languages } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command'
import { changeLanguage, LANGUAGES } from '@/i18n'
import { useTheme } from '@/lib/theme'

import { navItems } from './nav-items'
import { themeOptions } from './theme-options'

interface CommandMenuProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** Cmd/Ctrl+K palette: jump to a section or change preferences. Lazily loaded. */
export default function CommandMenu({ open, onOpenChange }: CommandMenuProps) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const { setTheme } = useTheme()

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
      <CommandInput placeholder={t('command.placeholder')} />
      <CommandList label={t('command.results')}>
        <CommandEmpty>{t('command.empty')}</CommandEmpty>
        <CommandGroup heading={t('command.navigation')}>
          {navItems.map(({ to, labelKey, icon: Icon }) => (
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
              value={`language ${t(`language.${language}`)}`}
              onSelect={() => {
                run(() => changeLanguage(language))
              }}
            >
              <Languages aria-hidden="true" />
              {t('command.languageTo', { language: t(`language.${language}`) })}
            </CommandItem>
          ))}
        </CommandGroup>
      </CommandList>
    </CommandDialog>
  )
}
