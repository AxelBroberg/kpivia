import type { Meta, StoryObj } from '@storybook/react-vite'

import { Label } from './label'

const meta = {
  title: 'Components/Label',
  component: Label,
  args: { children: 'Workspace name' },
  render: (args) => (
    <div className="flex items-center gap-2">
      <input id="accept" type="checkbox" className="size-4 accent-primary" />
      <Label htmlFor="accept" {...args} />
    </div>
  ),
} satisfies Meta<typeof Label>

export default meta
export const Default: StoryObj<typeof meta> = {}
