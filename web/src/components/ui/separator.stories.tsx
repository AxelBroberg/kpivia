import type { Meta, StoryObj } from '@storybook/react-vite'

import { Separator } from './separator'

const meta = {
  title: 'Components/Separator',
  component: Separator,
} satisfies Meta<typeof Separator>

export default meta

export const Default: StoryObj<typeof meta> = {
  render: () => (
    <div className="w-72 text-sm">
      <p className="font-medium">Sales overview</p>
      <p className="text-muted-foreground">Updated 5 minutes ago</p>
      <Separator className="my-4" />
      <div className="flex h-5 items-center gap-4">
        <span>Edit</span>
        <Separator orientation="vertical" />
        <span>Share</span>
        <Separator orientation="vertical" />
        <span>Export</span>
      </div>
    </div>
  ),
}
