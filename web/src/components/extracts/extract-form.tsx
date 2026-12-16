// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { DataSource } from '@/api/datasources'
import type { Extract, ExtractInput } from '@/api/extracts'
import type { SemanticModel } from '@/api/semantic'
import { Field, FormError } from '@/components/auth/fields'
import { SelectField } from '@/components/datasources/source-form'
import { Label } from '@/components/ui/label'

import { browserTimeZone, MB, readExtractForm, type FormErrorKey } from './extract-input'

interface ExtractFormProps {
  id: string
  extract?: Extract
  dataSources: DataSource[]
  models: SemanticModel[]
  error: unknown
  onSubmit: (input: ExtractInput) => void
}

export function ExtractForm({
  id,
  extract,
  dataSources,
  models,
  error,
  onSubmit,
}: ExtractFormProps) {
  const { t } = useTranslation()
  const [sourceKind, setSourceKind] = useState<'table' | 'model'>(extract?.sourceKind ?? 'table')
  const [strategy, setStrategy] = useState<'full' | 'append' | 'upsert'>(
    extract?.strategy ?? 'full',
  )
  const [problem, setProblem] = useState<FormErrorKey>()
  const cfg = extract?.strategyConfig

  return (
    <form
      id={id}
      className="grid gap-4"
      noValidate
      onSubmit={(e) => {
        e.preventDefault()
        const result = readExtractForm(new FormData(e.currentTarget), extract?.version)
        if ('error' in result) {
          setProblem(result.error)
          return
        }
        setProblem(undefined)
        onSubmit(result.input)
      }}
    >
      {problem && (
        <p role="alert" className="rounded-md bg-destructive/10 px-3 py-2 text-sm text-destructive">
          {t(`extracts.validation.${problem}`)}
        </p>
      )}
      <FormError error={error} />
      <Field label={t('extracts.form.name')} name="name" defaultValue={extract?.name} />
      <SelectField
        label={t('extracts.form.sourceKind')}
        name="sourceKind"
        value={sourceKind}
        onChange={(e) => {
          setSourceKind(e.target.value === 'model' ? 'model' : 'table')
        }}
      >
        <option value="table">{t('extracts.sourceKind.table')}</option>
        <option value="model">{t('extracts.sourceKind.model')}</option>
      </SelectField>
      {sourceKind === 'table' ? (
        <>
          <SelectField
            label={t('extracts.form.dataSource')}
            name="dataSourceId"
            defaultValue={extract?.dataSourceId ?? ''}
          >
            <option value="">{t('extracts.form.choose')}</option>
            {dataSources.map((d) => (
              <option key={d.id} value={d.id}>
                {d.name}
              </option>
            ))}
          </SelectField>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              label={t('extracts.form.schema')}
              name="sourceSchema"
              defaultValue={extract?.sourceSchema}
            />
            <Field
              label={t('extracts.form.table')}
              name="sourceTable"
              defaultValue={extract?.sourceTable}
            />
          </div>
          <Field
            label={t('extracts.form.columns')}
            hint={t('extracts.form.columnsHint')}
            name="columns"
            defaultValue={extract?.columns?.join(', ')}
          />
          <div className="grid gap-2">
            <Label htmlFor={`${id}-filter`}>{t('extracts.form.filter')}</Label>
            <textarea
              id={`${id}-filter`}
              name="filter"
              rows={2}
              aria-describedby={`${id}-filter-hint`}
              defaultValue={extract?.filter}
              className="rounded-md border border-input bg-transparent px-3 py-2 font-mono text-sm shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 dark:bg-input/30"
            />
            <p id={`${id}-filter-hint`} className="text-xs text-muted-foreground">
              {t('extracts.form.filterHint')}
            </p>
          </div>
        </>
      ) : (
        <SelectField
          label={t('extracts.form.model')}
          name="modelId"
          defaultValue={extract?.modelId ?? ''}
        >
          <option value="">{t('extracts.form.choose')}</option>
          {models.map((m) => (
            <option key={m.id} value={m.id}>
              {m.model.label ?? m.model.name}
            </option>
          ))}
        </SelectField>
      )}
      <SelectField
        label={t('extracts.form.strategy')}
        hint={t(`extracts.strategyHint.${strategy}`)}
        name="strategy"
        value={strategy}
        onChange={(e) => {
          const v = e.target.value
          setStrategy(v === 'append' || v === 'upsert' ? v : 'full')
        }}
      >
        <option value="full">{t('extracts.strategy.full')}</option>
        <option value="append">{t('extracts.strategy.append')}</option>
        <option value="upsert">{t('extracts.strategy.upsert')}</option>
      </SelectField>
      {strategy !== 'full' && (
        <Field
          label={t('extracts.form.watermark')}
          name="watermarkColumn"
          defaultValue={cfg?.watermarkColumn}
        />
      )}
      {strategy === 'upsert' && (
        <>
          <Field
            label={t('extracts.form.keys')}
            hint={t('extracts.form.columnsHint')}
            name="keyColumns"
            defaultValue={cfg?.keyColumns?.join(', ')}
          />
          <Field
            label={t('extracts.form.lookback')}
            name="lookbackSeconds"
            type="number"
            min={0}
            defaultValue={cfg?.lookbackSeconds}
          />
        </>
      )}
      <Field
        label={t('extracts.form.fullEvery')}
        hint={t('extracts.form.fullEveryHint')}
        name="fullRefreshEverySeconds"
        type="number"
        min={0}
        defaultValue={cfg?.fullRefreshEverySeconds}
      />
      <div className="grid gap-4 sm:grid-cols-2">
        <Field
          label={t('extracts.form.cron')}
          hint={t('extracts.form.cronHint')}
          name="cron"
          className="font-mono"
          defaultValue={extract?.cron ?? '0 * * * *'}
        />
        <Field
          label={t('extracts.form.timezone')}
          name="timezone"
          defaultValue={extract?.timezone ?? browserTimeZone()}
        />
      </div>
      <div className="grid gap-4 sm:grid-cols-2">
        <Field
          label={t('extracts.form.windowStart')}
          hint={t('extracts.form.windowHint')}
          name="windowStart"
          placeholder="22:00"
          defaultValue={extract?.windowStart}
        />
        <Field
          label={t('extracts.form.windowEnd')}
          name="windowEnd"
          placeholder="06:00"
          defaultValue={extract?.windowEnd}
        />
      </div>
      <Field
        label={t('extracts.form.staleness')}
        hint={t('extracts.form.stalenessHint')}
        name="maxStalenessMinutes"
        type="number"
        min={0}
        defaultValue={extract ? Math.round(extract.maxStalenessSeconds / 60) : 60}
      />
      <div className="grid gap-4 sm:grid-cols-3">
        <Field
          label={t('extracts.form.maxRows')}
          hint={t('extracts.form.zeroHint')}
          name="maxRows"
          type="number"
          min={0}
          defaultValue={extract?.maxRows ?? 0}
        />
        <Field
          label={t('extracts.form.maxMegabytes')}
          hint={t('extracts.form.zeroHint')}
          name="maxMegabytes"
          type="number"
          min={0}
          defaultValue={extract?.maxBytes ? Math.round(extract.maxBytes / MB) : 0}
        />
        <Field
          label={t('extracts.form.idleDays')}
          hint={t('extracts.form.zeroKeepsHint')}
          name="idleRetentionDays"
          type="number"
          min={0}
          defaultValue={extract?.idleRetentionDays ?? 0}
        />
      </div>
      <div className="flex items-center gap-2">
        <input
          id={`${id}-enabled`}
          name="enabled"
          type="checkbox"
          defaultChecked={extract?.enabled ?? true}
          className="size-4 accent-brand"
        />
        <Label htmlFor={`${id}-enabled`}>{t('extracts.form.enabled')}</Label>
      </div>
    </form>
  )
}
