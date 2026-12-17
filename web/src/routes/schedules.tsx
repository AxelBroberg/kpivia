// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { createFileRoute } from '@tanstack/react-router'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { PageHeader } from '@/components/shell/page'
import { AlertsTab } from '@/components/schedules/alerts-tab'
import { ChannelsTab } from '@/components/schedules/channels-tab'
import { FollowsTab } from '@/components/schedules/follows-tab'
import { RefreshTab } from '@/components/schedules/refresh-tab'
import { ReportsTab } from '@/components/schedules/reports-tab'
import { useScheduleAccess } from '@/components/schedules/access'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ensureSections } from '@/i18n/sections'

export const Route = createFileRoute('/schedules')({
  loader: () => ensureSections('schedules', 'reports'),
  component: SchedulesPage,
})

type TabId = 'reports' | 'alerts' | 'follows' | 'channels' | 'refresh'

function SchedulesPage() {
  const { t } = useTranslation()
  const { isAdmin } = useScheduleAccess()
  const [tab, setTab] = useState<TabId>('reports')

  return (
    <>
      <PageHeader title={t('schedules.title')} description={t('schedules.description')} />
      <Tabs
        value={tab}
        onValueChange={(v) => {
          setTab(v as TabId)
        }}
      >
        <TabsList className="max-w-full overflow-x-auto">
          <TabsTrigger value="reports">{t('schedules.tabs.reports')}</TabsTrigger>
          <TabsTrigger value="alerts">{t('schedules.tabs.alerts')}</TabsTrigger>
          <TabsTrigger value="follows">{t('schedules.tabs.follows')}</TabsTrigger>
          {isAdmin && <TabsTrigger value="channels">{t('schedules.tabs.channels')}</TabsTrigger>}
          {isAdmin && <TabsTrigger value="refresh">{t('schedules.tabs.refresh')}</TabsTrigger>}
        </TabsList>
        <TabsContent value="reports" className="mt-4">
          <ReportsTab />
        </TabsContent>
        <TabsContent value="alerts" className="mt-4">
          <AlertsTab />
        </TabsContent>
        <TabsContent value="follows" className="mt-4">
          <FollowsTab />
        </TabsContent>
        {isAdmin && (
          <TabsContent value="channels" className="mt-4">
            <ChannelsTab />
          </TabsContent>
        )}
        {isAdmin && (
          <TabsContent value="refresh" className="mt-4">
            <RefreshTab />
          </TabsContent>
        )}
      </Tabs>
    </>
  )
}
