// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Users, X } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, ApiError, unwrap } from '@/api/client'
import type { components } from '@/api/schema.gen'
import { useErrorMessage } from '@/components/auth/hooks'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'

import { PublicLinksSection } from './public-links'

type Entry = components['schemas']['DirectoryEntry']
type Grant = components['schemas']['ResourceGrant']
type Level = 'view' | 'edit' | 'manage'

const MIN_QUERY = 2
const LEVELS: Level[] = ['view', 'edit', 'manage']

/** Waits for typing to pause before the value is used for a request. */
function useDebounced(value: string, ms = 250): string {
  const [v, setV] = useState(value)
  useEffect(() => {
    const t = setTimeout(() => {
      setV(value)
    }, ms)
    return () => {
      clearTimeout(t)
    }
  }, [value, ms])
  return v
}

/**
 * Share dialog for a dashboard: lists direct grants, and adds people or groups
 * found through the limited directory search. Only managers of the dashboard
 * can change grants; the server enforces that, and a refusal is explained.
 */
export function ShareDashboardDialog({
  dashboardId,
  onClose,
}: {
  dashboardId: string
  onClose: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const [text, setText] = useState('')
  // Names of people added in this session; grants themselves carry only ids.
  const [names, setNames] = useState<Record<string, string>>({})
  const q = useDebounced(text.trim())
  const grantsKey = ['dashboard-access', dashboardId]

  const grants = useQuery({
    queryKey: grantsKey,
    queryFn: async ({ signal }) =>
      unwrap(
        await api.GET('/api/v1/dashboards/{dashboardId}/access', {
          params: { path: { dashboardId } },
          signal,
        }),
      ).grants,
  })

  const search = useQuery({
    queryKey: ['directory', q],
    enabled: q.length >= MIN_QUERY,
    queryFn: async ({ signal }) =>
      unwrap(await api.GET('/api/v1/directory', { params: { query: { q } }, signal })).items,
    staleTime: 30_000,
  })

  const setGrant = useMutation({
    mutationFn: async (grant: Grant) => {
      const result = await api.PUT('/api/v1/dashboards/{dashboardId}/access', {
        params: { path: { dashboardId } },
        body: grant,
      })
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: grantsKey })
    },
    onError: (error) =>
      toast.error(
        error instanceof ApiError && error.status === 403
          ? t('dashboards.shareDenied')
          : errorMessage(error),
      ),
  })

  const granted = new Set((grants.data ?? []).map((g) => `${g.principal.type}:${g.principal.id}`))
  const results = (search.data ?? []).filter((e) => !granted.has(`${e.type}:${e.id}`))
  const nameOf = (type: string, id: string) =>
    names[`${type}:${id}`] ?? t('dashboards.shareUnknown', { kind: kindLabel(type) })
  const kindLabel = (type: string) =>
    type === 'group' ? t('dashboards.shareGroup') : t('dashboards.shareUser')

  const add = (e: Entry) => {
    setNames((n) => ({ ...n, [`${e.type}:${e.id}`]: e.displayName }))
    setGrant.mutate({ principal: { type: e.type, id: e.id }, level: 'view' })
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent className="max-h-[90dvh] overflow-y-auto">
        <DialogHeader>
          <DialogTitle>{t('dashboards.shareTitle')}</DialogTitle>
          <DialogDescription>{t('dashboards.shareDescription')}</DialogDescription>
        </DialogHeader>

        <div className="grid gap-2">
          <Label htmlFor="share-search">{t('dashboards.shareSearch')}</Label>
          <Input
            id="share-search"
            value={text}
            maxLength={100}
            autoComplete="off"
            aria-describedby="share-search-hint"
            onChange={(e) => {
              setText(e.currentTarget.value)
            }}
          />
          <p id="share-search-hint" className="text-xs text-muted-foreground">
            {t('dashboards.shareSearchHint')}
          </p>
          {q.length >= MIN_QUERY && search.isSuccess && (
            <ul aria-live="polite" className="max-h-40 overflow-auto rounded-md border">
              {results.length === 0 ? (
                <li className="p-2 text-sm text-muted-foreground">
                  {t('dashboards.shareNoMatches')}
                </li>
              ) : (
                results.map((e) => (
                  <li key={`${e.type}:${e.id}`}>
                    <Button
                      variant="ghost"
                      className="w-full justify-between"
                      aria-label={t('dashboards.shareAdd', { name: e.displayName })}
                      onClick={() => {
                        add(e)
                      }}
                    >
                      <span className="truncate">{e.displayName}</span>
                      <span className="text-xs text-muted-foreground">{kindLabel(e.type)}</span>
                    </Button>
                  </li>
                ))
              )}
            </ul>
          )}
          {search.isError && (
            <p role="alert" className="text-sm text-destructive">
              {search.error instanceof ApiError && search.error.status === 403
                ? t('dashboards.shareDenied')
                : errorMessage(search.error)}
            </p>
          )}
        </div>

        <div className="grid gap-2">
          <h3 className="flex items-center gap-2 text-sm font-medium">
            <Users aria-hidden="true" className="size-4" />
            {t('dashboards.shareCurrent')}
          </h3>
          {grants.isSuccess && grants.data.length === 0 && (
            <p className="text-sm text-muted-foreground">{t('dashboards.shareNone')}</p>
          )}
          {grants.isError && (
            <p role="alert" className="text-sm text-destructive">
              {grants.error instanceof ApiError && grants.error.status === 403
                ? t('dashboards.shareDenied')
                : errorMessage(grants.error)}
            </p>
          )}
          <ul className="grid gap-2">
            {(grants.data ?? []).map((g) => {
              const name = nameOf(g.principal.type, g.principal.id)
              return (
                <li
                  key={`${g.principal.type}:${g.principal.id}`}
                  className="flex items-center gap-2"
                >
                  <span className="min-w-0 flex-1 truncate text-sm">{name}</span>
                  <NativeSelect
                    className="w-36"
                    aria-label={t('dashboards.shareLevel', { name })}
                    value={g.level}
                    onChange={(e) => {
                      setGrant.mutate({
                        principal: g.principal,
                        level: e.currentTarget.value as Level,
                      })
                    }}
                  >
                    {LEVELS.map((l) => (
                      <option key={l} value={l}>
                        {t(
                          `dashboards.shareLevel${l === 'view' ? 'View' : l === 'edit' ? 'Edit' : 'Manage'}`,
                        )}
                      </option>
                    ))}
                  </NativeSelect>
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t('dashboards.shareRemove', { name })}
                    onClick={() => {
                      setGrant.mutate({ principal: g.principal, level: 'none' })
                    }}
                  >
                    <X aria-hidden="true" />
                  </Button>
                </li>
              )
            })}
          </ul>
        </div>
        <PublicLinksSection dashboardId={dashboardId} />
        <DialogFooter>
          <Button onClick={onClose}>{t('dashboards.shareDone')}</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
