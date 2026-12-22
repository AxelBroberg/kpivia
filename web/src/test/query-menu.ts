// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { screen, within } from '@testing-library/react'
import type { UserEvent } from '@testing-library/user-event'

/** Picks an entry of the query panel's "New query" menu. */
export async function newQuery(user: UserEvent, panel: HTMLElement, item: string) {
  await user.click(within(panel).getByRole('button', { name: 'New query' }))
  await user.click(await screen.findByRole('menuitem', { name: item }))
}
