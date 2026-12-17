import type { Meta, StoryObj } from '@storybook/react-vite'
import { Compass, Database, LayoutDashboard, Settings } from 'lucide-react'

import {
  Command,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
  CommandShortcut,
} from './command'

const meta = {
  title: 'Components/Command',
  component: Command,
} satisfies Meta<typeof Command>

export default meta

export const Default: StoryObj<typeof meta> = {
  render: () => (
    <Command className="w-96 rounded-lg border shadow-md" label="Commands">
      <CommandInput placeholder="Type a command or search…" />
      <CommandList label="Results">
        <CommandEmpty>No results found.</CommandEmpty>
        <CommandGroup heading="Go to">
          <CommandItem>
            <Compass aria-hidden="true" />
            Analysis
          </CommandItem>
          <CommandItem>
            <LayoutDashboard aria-hidden="true" />
            Dashboards
          </CommandItem>
          <CommandItem>
            <Database aria-hidden="true" />
            Data sources
          </CommandItem>
        </CommandGroup>
        <CommandGroup heading="Preferences">
          <CommandItem>
            <Settings aria-hidden="true" />
            Settings
            <CommandShortcut>⌘,</CommandShortcut>
          </CommandItem>
        </CommandGroup>
      </CommandList>
    </Command>
  ),
}
