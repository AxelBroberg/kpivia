// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { Sheet, SheetContent, SheetHeader, SheetTitle } from '@/components/ui/sheet'

import { useBranding } from '@/lib/branding-provider'

import { Logo } from './logo'
import { SidebarNav } from './sidebar-nav'

interface MobileNavProps {
  open: boolean
  onOpenChange: (open: boolean) => void
}

/** The sidebar navigation in a left sheet, for screens narrower than md. */
export function MobileNav({ open, onOpenChange }: MobileNavProps) {
  const { productName } = useBranding()

  return (
    <Sheet open={open} onOpenChange={onOpenChange}>
      <SheetContent
        side="left"
        aria-describedby={undefined}
        className="w-72 gap-2 bg-sidebar p-0 text-sidebar-foreground"
      >
        <SheetHeader className="h-topbar flex-row items-center gap-2 px-3 py-0">
          <Logo />
          <SheetTitle className="text-base tracking-tight">{productName}</SheetTitle>
        </SheetHeader>
        <SidebarNav
          onNavigate={() => {
            onOpenChange(false)
          }}
        />
      </SheetContent>
    </Sheet>
  )
}
