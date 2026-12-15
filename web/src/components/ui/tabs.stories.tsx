import type { Meta, StoryObj } from '@storybook/react-vite'

import { Tabs, TabsContent, TabsList, TabsTrigger } from './tabs'

const meta = {
  title: 'Components/Tabs',
  component: Tabs,
  args: { defaultValue: 'chart' },
} satisfies Meta<typeof Tabs>

export default meta
type Story = StoryObj<typeof meta>

const panels = (
  <>
    <TabsContent value="chart" className="text-sm text-muted-foreground">
      The visualisation of the question.
    </TabsContent>
    <TabsContent value="table" className="text-sm text-muted-foreground">
      The raw result rows.
    </TabsContent>
    <TabsContent value="sql" className="text-sm text-muted-foreground">
      The generated SQL.
    </TabsContent>
  </>
)

export const Default: Story = {
  render: (args) => (
    <Tabs {...args} className="w-96">
      <TabsList>
        <TabsTrigger value="chart">Chart</TabsTrigger>
        <TabsTrigger value="table">Table</TabsTrigger>
        <TabsTrigger value="sql">SQL</TabsTrigger>
      </TabsList>
      {panels}
    </Tabs>
  ),
}

export const Line: Story = {
  render: (args) => (
    <Tabs {...args} className="w-96">
      <TabsList variant="line">
        <TabsTrigger value="chart">Chart</TabsTrigger>
        <TabsTrigger value="table">Table</TabsTrigger>
        <TabsTrigger value="sql">SQL</TabsTrigger>
      </TabsList>
      {panels}
    </Tabs>
  ),
}
