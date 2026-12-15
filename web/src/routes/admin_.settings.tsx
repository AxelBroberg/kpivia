import { useQuery } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { SlidersHorizontal } from 'lucide-react'
import { useTranslation } from 'react-i18next'

import { type Setting, settingsQueryOptions } from '@/api/access'
import { QueryError } from '@/components/admin/common'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

export const Route = createFileRoute('/admin_/settings')({
  component: SettingsPage,
})

const sections = ['instance', 'security', 'audit', 'data', 'delivery'] as const

function SettingsPage() {
  const { t } = useTranslation()
  const settings = useQuery(settingsQueryOptions)

  return (
    <>
      <PageHeader title={t('settings.title')} description={t('settings.description')} />
      {settings.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : settings.isError ? (
        <QueryError
          error={settings.error}
          icon={SlidersHorizontal}
          title={t('settings.title')}
          permission="settings.manage"
        />
      ) : settings.data.length === 0 ? (
        <EmptyState icon={SlidersHorizontal} title={t('settings.empty')} />
      ) : (
        <div className="grid gap-8">
          {sections.map((section) => {
            const rows = settings.data.filter((s) => s.section === section)
            return rows.length === 0 ? null : (
              <SectionTable key={section} section={section} rows={rows} />
            )
          })}
        </div>
      )}
    </>
  )
}

function SectionTable({ section, rows }: { section: (typeof sections)[number]; rows: Setting[] }) {
  const { t } = useTranslation()
  return (
    <section>
      <h2 className="mb-3 text-sm font-medium text-muted-foreground">
        {t(`settings.section.${section}`)}
      </h2>
      <div className="rounded-xl border bg-card">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('settings.key')}</TableHead>
              <TableHead>{t('settings.value')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((row) => (
              <TableRow key={row.key}>
                <TableCell className="font-mono text-xs">{row.key}</TableCell>
                <TableCell className="break-all whitespace-normal">
                  {row.value === '' ? (
                    <span className="text-muted-foreground">{t('settings.unset')}</span>
                  ) : row.value === 'set' ? (
                    <span className="text-muted-foreground">{t('settings.set')}</span>
                  ) : (
                    row.value
                  )}
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    </section>
  )
}
