// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, unwrap } from '@/api/client'
import { dashboardOfflineOptions } from '@/api/dashboards'
import { useErrorMessage } from '@/components/auth/hooks'
import { CheckboxField } from '@/components/schedules/shared'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'

/**
 * Administrators decide whether devices may keep encrypted offline copies of
 * a dashboard (ADR-0036). Off by default.
 */
export function OfflineSettingsDialog({
  dashboardId,
  onClose,
}: {
  dashboardId: string
  onClose: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const current = useQuery(dashboardOfflineOptions(dashboardId))
  const [enabled, setEnabled] = useState<boolean>()
  const [restricted, setRestricted] = useState<boolean>()
  const on = enabled ?? current.data?.enabled ?? false
  const allowRestricted = on && (restricted ?? current.data?.allowRestricted ?? false)

  const save = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.PUT('/api/v1/dashboards/{dashboardId}/offline', {
          params: { path: { dashboardId } },
          body: { enabled: on, allowRestricted },
        }),
      ),
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ['dashboard-offline', dashboardId] })
      toast.success(t('dashboards.offline.saved'))
      onClose()
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('dashboards.offline.title')}</DialogTitle>
          <DialogDescription>{t('dashboards.offline.description')}</DialogDescription>
        </DialogHeader>
        {current.isPending ? (
          <Skeleton className="h-20 w-full" />
        ) : (
          <div className="grid gap-4">
            <CheckboxField
              label={t('dashboards.offline.enable')}
              hint={t('dashboards.offline.enableHint')}
              checked={on}
              onChange={(e) => {
                setEnabled(e.currentTarget.checked)
              }}
            />
            <CheckboxField
              label={t('dashboards.offline.restricted')}
              hint={t('dashboards.offline.restrictedHint')}
              checked={allowRestricted}
              disabled={!on}
              onChange={(e) => {
                setRestricted(e.currentTarget.checked)
              }}
            />
          </div>
        )}
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t('dashboards.cancel')}
          </Button>
          <Button
            disabled={current.isPending || save.isPending}
            onClick={() => {
              save.mutate()
            }}
          >
            {t('dashboards.offline.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
