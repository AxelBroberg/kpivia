import { useQuery } from '@tanstack/react-query'

import { usersQueryOptions } from '@/api/auth'
import { refreshJobsQueryOptions, scheduleSettingsQueryOptions } from '@/api/schedules'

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
