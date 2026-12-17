// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { Meta, StoryObj } from '@storybook/react-vite'
import { QueryClientProvider } from '@tanstack/react-query'
import { createMemoryHistory, RouterProvider } from '@tanstack/react-router'
import { useState } from 'react'

import { versionQueryOptions } from '@/api/queries'
import { createAppRouter, createQueryClient } from '@/router'

function createShell(path: string) {
  const queryClient = createQueryClient()
  // Seed the server version so the story needs no running server.
  queryClient.setQueryData(versionQueryOptions.queryKey, {
    version: '0.1.0',
    commit: '0123456789abcdef',
    buildTime: '2026-12-15T00:00:00Z',
  })
  const router = createAppRouter(queryClient, createMemoryHistory({ initialEntries: [path] }))
  return { queryClient, router }
}

function ShellAt({ path }: { path: string }) {
  const [{ queryClient, router }] = useState(() => createShell(path))
  return (
    <QueryClientProvider client={queryClient}>
      <RouterProvider router={router} />
    </QueryClientProvider>
  )
}

const meta = {
  title: 'Shell/AppShell',
  component: ShellAt,
  args: { path: '/' },
  argTypes: {
    path: {
      control: 'select',
      options: ['/', '/analysis', '/dashboards', '/collections', '/data-sources', '/admin', '/x'],
    },
  },
  decorators: [
    (Story) => (
      <div className="-m-6">
        <Story />
      </div>
    ),
  ],
  tags: ['!autodocs'],
} satisfies Meta<typeof ShellAt>

export default meta
type Story = StoryObj<typeof meta>

export const Home: Story = {}
export const Analysis: Story = { args: { path: '/analysis' } }
export const NotFound: Story = { args: { path: '/no-such-page' } }
export const Mobile: Story = { globals: { viewport: { value: 'mobile1' } } }
