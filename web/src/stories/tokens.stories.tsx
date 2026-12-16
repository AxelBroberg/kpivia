// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { Meta, StoryObj } from '@storybook/react-vite'

import { chartTokens } from '@/lib/chart-palette'

const meta = {
  title: 'Foundations/Tokens',
  parameters: { layout: 'padded' },
} satisfies Meta

export default meta
type Story = StoryObj<typeof meta>

const surfaces = [
  ['background', 'foreground'],
  ['card', 'card-foreground'],
  ['muted', 'muted-foreground'],
  ['secondary', 'secondary-foreground'],
  ['accent', 'accent-foreground'],
  ['sidebar', 'sidebar-foreground'],
] as const

const intents = [
  ['primary', 'primary-foreground'],
  ['brand-subtle', 'brand'],
  ['success', 'success-foreground'],
  ['warning', 'warning-foreground'],
  ['info', 'info-foreground'],
  ['destructive', 'destructive-foreground'],
] as const

function Swatches({ pairs }: { pairs: readonly (readonly [string, string])[] }) {
  return (
    <ul className="grid grid-cols-2 gap-3 sm:grid-cols-3">
      {pairs.map(([bg, fg]) => (
        <li
          key={bg}
          className="flex h-20 flex-col justify-end rounded-lg border p-3 text-xs"
          style={{ background: `var(--${bg})`, color: `var(--${fg})` }}
        >
          <span className="font-medium">{bg}</span>
          <span>on {fg}</span>
        </li>
      ))}
    </ul>
  )
}

export const Colours: Story = {
  render: () => (
    <div className="space-y-8">
      <section className="space-y-3">
        <h2 className="text-sm font-semibold">Surfaces</h2>
        <Swatches pairs={surfaces} />
      </section>
      <section className="space-y-3">
        <h2 className="text-sm font-semibold">Brand and semantic</h2>
        <Swatches pairs={intents} />
      </section>
    </div>
  ),
}

export const ChartPalette: Story = {
  render: () => (
    <section className="space-y-3">
      <h2 className="text-sm font-semibold">Categorical chart palette</h2>
      <p className="max-w-prose text-sm text-muted-foreground">
        Assign series to slots in this order and never cycle. Scatter, bubble and map charts use at
        most the first three slots. Toggle the theme to see the dark steps.
      </p>
      <ol className="flex flex-wrap gap-3">
        {chartTokens.map((token, index) => (
          <li key={token} className="flex flex-col items-center gap-1.5 text-xs">
            <span className="size-12 rounded-md" style={{ background: `var(${token})` }} />
            <span className="tabular-nums">{index + 1}</span>
          </li>
        ))}
      </ol>
    </section>
  ),
}

export const Typography: Story = {
  render: () => (
    <div className="space-y-3">
      <p className="text-3xl font-semibold tracking-tight">Revenue grew 12.4 % this quarter</p>
      <p className="text-xl font-semibold">Sales overview</p>
      <p className="text-base">Body text in Inter Variable, self-hosted.</p>
      <p className="text-sm text-muted-foreground">Secondary text for hints and metadata.</p>
      <p className="text-2xs font-medium tracking-wide text-muted-foreground uppercase">Overline</p>
      <p className="text-2xl tabular-nums">1 234 567,89 kr</p>
      <p className="font-mono text-sm">SELECT region, sum(revenue) FROM orders GROUP BY 1</p>
    </div>
  ),
}
