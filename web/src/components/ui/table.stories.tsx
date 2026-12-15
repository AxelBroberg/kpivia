import type { Meta, StoryObj } from '@storybook/react-vite'

import { Badge } from './badge'
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableFooter,
  TableHead,
  TableHeader,
  TableRow,
} from './table'

const meta = {
  title: 'Components/Table',
  component: Table,
} satisfies Meta<typeof Table>

export default meta

const rows = [
  { region: 'Stockholm', orders: 1204, revenue: 812_400, status: 'On target' },
  { region: 'Göteborg', orders: 860, revenue: 541_900, status: 'On target' },
  { region: 'Malmö', orders: 512, revenue: 301_250, status: 'Behind' },
]
const sek = new Intl.NumberFormat('sv-SE', { style: 'currency', currency: 'SEK' })

export const Default: StoryObj<typeof meta> = {
  render: () => (
    <Table className="max-w-2xl">
      <TableCaption>Orders by region, December</TableCaption>
      <TableHeader>
        <TableRow>
          <TableHead>Region</TableHead>
          <TableHead className="text-right">Orders</TableHead>
          <TableHead className="text-right">Revenue</TableHead>
          <TableHead>Status</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((row) => (
          <TableRow key={row.region}>
            <TableCell className="font-medium">{row.region}</TableCell>
            <TableCell className="text-right tabular-nums">{row.orders}</TableCell>
            <TableCell className="text-right tabular-nums">{sek.format(row.revenue)}</TableCell>
            <TableCell>
              <Badge variant={row.status === 'Behind' ? 'warning' : 'success'}>{row.status}</Badge>
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
      <TableFooter>
        <TableRow>
          <TableCell>Total</TableCell>
          <TableCell className="text-right tabular-nums">2576</TableCell>
          <TableCell className="text-right tabular-nums">{sek.format(1_655_550)}</TableCell>
          <TableCell />
        </TableRow>
      </TableFooter>
    </Table>
  ),
}
