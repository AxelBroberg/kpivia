// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { LanguageSwitcher } from '@/components/shell/language-switcher'
import { Logo } from '@/components/shell/logo'
import { ThemeToggle } from '@/components/shell/theme-toggle'
import { Card, CardContent, CardDescription, CardHeader } from '@/components/ui/card'
import { useDocumentTitle } from '@/lib/use-document-title'

interface AuthLayoutProps {
  title: string
  description?: React.ReactNode
  children: React.ReactNode
  footer?: React.ReactNode
}

/** Centred card for sign-in, setup, invite and password pages (no app shell). */
export function AuthLayout({ title, description, children, footer }: AuthLayoutProps) {
  useDocumentTitle(title)
  return (
    <div className="flex min-h-svh flex-col bg-muted/40">
      <div className="flex justify-end gap-1 p-3">
        <LanguageSwitcher />
        <ThemeToggle />
      </div>
      <main id="main" className="flex flex-1 items-start justify-center px-4 pt-[8vh] pb-16">
        <div className="w-full max-w-sm">
          <div className="mb-6 flex justify-center">
            <Logo className="size-10" />
          </div>
          <Card>
            <CardHeader className="text-center">
              <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
              {description && <CardDescription>{description}</CardDescription>}
            </CardHeader>
            <CardContent>{children}</CardContent>
          </Card>
          {footer && <div className="mt-4 text-center text-sm">{footer}</div>}
        </div>
      </main>
    </div>
  )
}
