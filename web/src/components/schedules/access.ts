// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'

import { sessionQueryOptions, usersQueryOptions } from '@/api/auth'
import {
  refreshJobsQueryOptions,
  scheduleSettingsQueryOptions,
  type SubscriptionRecipient,
} from '@/api/schedules'

/** What the caller may do. Permissions are not exposed, so they are probed. */
export function useScheduleAccess() {
  const settings = useQuery(scheduleSettingsQueryOptions)
  const jobs = useQuery(refreshJobsQueryOptions)
  const users = useQuery({ ...usersQueryOptions, retry: false })
  return {
    settings,
    /** Listing refresh jobs needs schedules.admin. */
    isAdmin: jobs.isSuccess,
    /** Listing users needs users.read. */
    canListUsers: users.isSuccess,
    users: users.data ?? [],
    jobs,
  }
}

/**
 * The signed-in person as a recipient, the usual first choice for a new
 * schedule. Empty while loading, or when there is no way to reach them.
 */
export function useMyself(): SubscriptionRecipient[] {
  const { settings, canListUsers } = useScheduleAccess()
  const user = useQuery(sessionQueryOptions).data?.user
  if (!user) return []
  if (canListUsers) return [{ kind: 'user', userId: user.id, label: user.displayName }]
  if (settings.data?.emailEnabled) return [{ kind: 'email', email: user.email }]
  return []
}
