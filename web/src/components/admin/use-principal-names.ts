// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useQuery } from '@tanstack/react-query'
import { useTranslation } from 'react-i18next'

import { groupsQueryOptions, type Principal } from '@/api/access'
import { usersQueryOptions } from '@/api/auth'

/** Names of users and groups by ID, for showing principals. */
export function usePrincipalNames() {
  const { t } = useTranslation()
  const users = useQuery(usersQueryOptions)
  const groups = useQuery(groupsQueryOptions)
  const userName = (id: string) => {
    const u = users.data?.find((x) => x.id === id)
    return u ? `${u.displayName} <${u.email}>` : t('access.unknownUser', { id: id.slice(0, 8) })
  }
  const groupName = (id: string) => groups.data?.find((g) => g.id === id)?.name ?? id.slice(0, 8)
  return {
    users: users.data ?? [],
    groups: groups.data ?? [],
    userName,
    name: (p: Principal) => (p.type === 'user' ? userName(p.id) : groupName(p.id)),
  }
}
