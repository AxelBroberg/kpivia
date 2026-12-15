import type { Meta, StoryObj } from '@storybook/react-vite'

import { Badge } from './badge'
import { Button } from './button'
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from './card'

const meta = {
  title: 'Components/Card',
  component: Card,
} satisfies Meta<typeof Card>

export default meta

export const Metric: StoryObj<typeof meta> = {
  render: () => (
    <Card className="w-80">
      <CardHeader>
        <CardDescription>Monthly revenue</CardDescription>
        <CardTitle className="text-3xl tabular-nums">1 284 500 kr</CardTitle>
        <CardAction>
          <Badge variant="success">+12.4 %</Badge>
        </CardAction>
      </CardHeader>
      <CardContent className="text-sm text-muted-foreground">Compared with last month.</CardContent>
      <CardFooter>
        <Button variant="outline" size="sm">
          View dashboard
        </Button>
      </CardFooter>
    </Card>
  ),
}
