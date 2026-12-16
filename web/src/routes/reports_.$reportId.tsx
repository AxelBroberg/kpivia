// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Download, Save } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import {
  renderReportPdf,
  reportQueryOptions,
  saveReport,
  type Report,
  type ReportDefinition,
} from '@/api/reports'
import { Field, FormError } from '@/components/auth/fields'
import { ReportDesigner } from '@/components/reports/designer'
import { PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'

export const Route = createFileRoute('/reports_/$reportId')({
  component: ReportPage,
})

function ReportPage() {
  const { t } = useTranslation()
  const { reportId } = Route.useParams()
  const report = useQuery(reportQueryOptions(reportId))
  if (report.isPending) return <Skeleton className="h-96 w-full" />
  if (report.isError) {
    return (
      <p role="alert" className="text-sm text-destructive">
        {t('reports.loadError')}
      </p>
    )
  }
  return <Editor key={`${report.data.id}:${String(report.data.version)}`} report={report.data} />
}

function Editor({ report }: { report: Report }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [name, setName] = useState(report.name)
  const [definition, setDefinition] = useState<ReportDefinition>(report.definition)
  const [values, setValues] = useState<Record<string, string>>({})
  const dirty =
    name !== report.name || JSON.stringify(definition) !== JSON.stringify(report.definition)

  const save = useMutation({
    mutationFn: () => saveReport({ id: report.id, version: report.version, name, definition }),
    onSuccess: async () => {
      toast.success(t('reports.saved'))
      await queryClient.invalidateQueries({ queryKey: ['report', report.id] })
      await queryClient.invalidateQueries({ queryKey: ['content', 'report'] })
    },
  })
  const pdf = useMutation({
    mutationFn: async () => {
      const filled = Object.fromEntries(Object.entries(values).filter(([, v]) => v !== ''))
      const blob = await renderReportPdf(report.id, filled)
      const url = URL.createObjectURL(blob)
      const a = document.createElement('a')
      a.href = url
      a.download = `${name.replace(/[^\w.-]+/g, '-') || 'report'}.pdf`
      a.click()
      setTimeout(() => {
        URL.revokeObjectURL(url)
      }, 10_000)
    },
  })

  return (
    <>
      <PageHeader
        title={name || t('reports.defaultName')}
        description={t('reports.designer.description')}
        actions={
          <>
            <Button
              variant="outline"
              className="min-h-11"
              disabled={pdf.isPending || dirty}
              title={dirty ? t('reports.saveFirst') : undefined}
              onClick={() => {
                pdf.mutate()
              }}
            >
              <Download aria-hidden="true" />
              {t('reports.downloadPdf')}
            </Button>
            <Button
              className="min-h-11"
              disabled={!dirty || save.isPending}
              onClick={() => {
                save.mutate()
              }}
            >
              <Save aria-hidden="true" />
              {t('reports.save')}
            </Button>
          </>
        }
      />
      <div className="mb-4 grid gap-3 sm:grid-cols-[minmax(0,24rem)_1fr]">
        <Field
          label={t('reports.nameLabel')}
          value={name}
          maxLength={200}
          className="h-11"
          onChange={(e) => {
            setName(e.target.value)
          }}
        />
        <div className="flex flex-wrap items-end gap-3">
          {(definition.parameters ?? []).map((p) => (
            <Field
              key={p.name}
              label={`@${p.name}`}
              className="h-11"
              type={p.type === 'number' ? 'number' : p.type === 'date' ? 'date' : 'text'}
              value={values[p.name] ?? ''}
              onChange={(e) => {
                setValues({ ...values, [p.name]: e.target.value })
              }}
            />
          ))}
        </div>
      </div>
      <FormError error={save.error ?? pdf.error} />
      <ReportDesigner definition={definition} onChange={setDefinition} />
    </>
  )
}
