import type { Meta, StoryObj } from '@storybook/react-vite'
import { toast } from 'sonner'

import { Button } from './button'
import { Toaster } from './sonner'

const meta = {
  title: 'Components/Sonner',
  component: Toaster,
} satisfies Meta<typeof Toaster>

export default meta

export const Default: StoryObj<typeof meta> = {
  render: (args) => (
    <div className="flex flex-wrap gap-2">
      <Toaster {...args} />
      <Button variant="outline" onClick={() => toast('Dashboard saved')}>
        Default
      </Button>
      <Button
        variant="outline"
        onClick={() => toast.success('Data source connected', { description: 'PostgreSQL 18' })}
      >
        Success
      </Button>
      <Button variant="outline" onClick={() => toast.warning('Query is slow')}>
        Warning
      </Button>
      <Button variant="outline" onClick={() => toast.error('Could not reach the database')}>
        Error
      </Button>
    </div>
  ),
}
