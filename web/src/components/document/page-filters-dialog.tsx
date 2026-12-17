// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Page filters and input controls. In Design mode the author picks a field of
 * the document's queries, an operator, the value (fixed, or the default of an
 * input control) and the control a viewer answers with. In Reading mode a
 * viewer answers the filters that have a control; the answers are session
 * state in the URL, never saved.
 */

import { useQuery } from '@tanstack/react-query'
import { Trash2 } from 'lucide-react'
import { useContext, useId, useMemo, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { modelsQueryOptions } from '@/api/semantic'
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
import { NativeSelect } from '@/components/ui/native-select'
import { buildFields } from '@/lib/query-builder'

import { findQuery, findReport, type DocumentDefinition } from './model'
import {
  PAGE_FILTER_OPS,
  addPageFilter,
  asPrompt,
  controlsFor,
  filterModel,
  filterName,
  filterSection,
  filterSectionNumber,
  omit,
  pageFiltersOf,
  queryModels,
  removePageFilter,
  updatePageFilter,
  MAX_PAGE_FILTERS,
  type PageFilter,
  type PageFilterOp,
} from './page-filters'
import { PromptControl } from './prompt-controls'
import {
  parseValue,
  promptTypeOf,
  valueText,
  type Answers,
  type PromptType,
  type PromptValue,
} from './prompts'
import { useChoices, usePageFilterValues } from './use-choices'
import { SavedDocumentContext, useCanQuery } from './use-results'

/** The most values a values query supplies (the server's cap). */
const MAX_CHOICES = 1000

interface Field {
  ref: string
  label: string
  type: PromptType
}

/** The dimensions a filter can use: those of the models the document's queries use. */
function useFilterFields(definition: DocumentDefinition): Field[] {
  const canQuery = useCanQuery()
  const models = useQuery({ ...modelsQueryOptions, enabled: canQuery })
  return useMemo(() => {
    const used = new Set<string>()
    const seen = new Map<string, Field>()
    for (const q of definition.queries) {
      if (q.query.kind === 'sql') continue
      queryModels(q.query).forEach((m) => used.add(m))
      for (const d of Array.isArray(q.query.dimensions)
        ? (q.query.dimensions as { field?: string }[])
        : []) {
        if (d.field && !seen.has(d.field))
          seen.set(d.field, { ref: d.field, label: d.field, type: 'text' })
      }
    }
    if (!models.data) return [...seen.values()]
    return buildFields(models.data)
      .filter((f) => f.kind === 'dimension' && used.has(f.model))
      .map((f) => ({
        ref: f.ref,
        label: `${f.modelLabel} / ${f.label}`,
        type: promptTypeOf(f.type),
      }))
  }, [definition.queries, models.data])
}

interface Props {
  mode: 'design' | 'reading'
  definition: DocumentDefinition
  reportId: string
  /** The viewer's answers to the filters of the tab. */
  answers: Answers
  onSubmit: (next: { definition: DocumentDefinition; answers: Answers }) => void
  onCancel: () => void
}

export function PageFiltersDialog({
  mode,
  definition,
  reportId,
  answers,
  onSubmit,
  onCancel,
}: Props) {
  const { t } = useTranslation()
  const design = mode === 'design'
  const [draft, setDraft] = useState(definition)
  const [given, setGiven] = useState<Answers>(answers)
  const fields = useFilterFields(definition)
  const filters = pageFiltersOf(findReport(draft, reportId))
  const shown = design ? filters : filters.filter((f) => f.control)
  const hint = useId()
  const sections = findReport(draft, reportId)?.sections ?? []
  const scopeText = (f: PageFilter) =>
    t('documents.pageFilters.scopeChip', { n: filterSectionNumber(f, sections) ?? 0 })
  const edit = (id: string, patch: Partial<Omit<PageFilter, 'id'>>) => {
    setDraft((d) => updatePageFilter(d, reportId, id, patch))
  }

  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onCancel()
      }}
    >
      <DialogContent
        className="max-h-[92dvh] grid-rows-[auto_minmax(0,1fr)_auto] overflow-hidden sm:max-w-2xl"
        aria-describedby={hint}
      >
        <DialogHeader>
          <DialogTitle>{t('documents.pageFilters.title')}</DialogTitle>
          <DialogDescription id={hint}>
            {t(design ? 'documents.pageFilters.designBody' : 'documents.pageFilters.readingBody')}
          </DialogDescription>
        </DialogHeader>
        <form
          id="page-filters-form"
          className="grid min-h-0 content-start gap-4 overflow-y-auto pr-1"
          onSubmit={(e) => {
            e.preventDefault()
            onSubmit({ definition: draft, answers: given })
          }}
        >
          {shown.length === 0 && (
            <p className="text-sm text-muted-foreground">
              {t(design ? 'documents.pageFilters.empty' : 'documents.pageFilters.noControls')}
            </p>
          )}
          {shown.map((f) =>
            design ? (
              <DesignRow
                key={f.id}
                filter={f}
                fields={fields}
                sections={sections}
                definition={definition}
                reportId={reportId}
                onChange={(patch) => {
                  edit(f.id, patch)
                }}
                onRemove={() => {
                  setDraft((d) => removePageFilter(d, reportId, f.id))
                }}
              />
            ) : (
              <fieldset
                key={f.id}
                className="grid gap-2 rounded-lg border p-3"
                data-testid={`page-filter-${f.id}`}
              >
                <legend className="px-1 text-sm font-medium">
                  {filterName(f)}{' '}
                  <span className="font-normal text-muted-foreground">
                    {t(`builder.op.${f.op}`)}
                    {filterSection(f) !== undefined && ` · ${scopeText(f)}`}
                  </span>
                </legend>
                <FilterInput
                  filter={f}
                  definition={definition}
                  reportId={reportId}
                  values={given[f.id] ?? f.value ?? []}
                  onChange={(values) => {
                    setGiven((a) => ({ ...a, [f.id]: values }))
                  }}
                />
                <Button
                  type="button"
                  variant="outline"
                  className="min-h-11 justify-self-start"
                  onClick={() => {
                    setGiven((a) => omit(a, f.id))
                  }}
                >
                  {t('documents.pageFilters.reset')}
                </Button>
              </fieldset>
            ),
          )}
          {design && (
            <NativeSelect
              aria-label={t('documents.pageFilters.addOn')}
              className="w-full"
              value=""
              disabled={fields.length === 0 || filters.length >= MAX_PAGE_FILTERS}
              onChange={(e) => {
                const field = fields.find((x) => x.ref === e.target.value)
                if (field)
                  setDraft((d) => addPageFilter(d, reportId, field.ref, field.type).definition)
              }}
            >
              <option value="">
                {fields.length === 0
                  ? t('documents.pageFilters.noFields')
                  : t('documents.pageFilters.pickField')}
              </option>
              {fields.map((f) => (
                <option key={f.ref} value={f.ref}>
                  {f.label}
                </option>
              ))}
            </NativeSelect>
          )}
        </form>
        <DialogFooter className="items-center gap-2 sm:justify-between">
          <p className="text-sm text-muted-foreground">
            {t('documents.pageFilters.count', { used: filters.length, max: MAX_PAGE_FILTERS })}
          </p>
          <div className="flex gap-2">
            <Button type="button" variant="outline" className="min-h-11" onClick={onCancel}>
              {t('documents.prompts.cancel')}
            </Button>
            <Button type="submit" form="page-filters-form" className="min-h-11">
              {t(design ? 'documents.pageFilters.done' : 'documents.pageFilters.apply')}
            </Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function DesignRow({
  filter,
  fields,
  sections,
  definition,
  reportId,
  onChange,
  onRemove,
}: {
  filter: PageFilter
  fields: Field[]
  sections: readonly { id: string; dimension: string }[]
  definition: DocumentDefinition
  reportId: string
  onChange: (patch: Partial<Omit<PageFilter, 'id'>>) => void
  onRemove: () => void
}) {
  const { t } = useTranslation()
  const name = filterName(filter)
  const controls = controlsFor(filter.type, filter.op)
  const known = fields.some((f) => f.ref === filter.field)
  return (
    <fieldset className="grid gap-3 rounded-lg border p-3" data-testid={`page-filter-${filter.id}`}>
      <legend className="px-1 text-sm font-medium">{name}</legend>
      <div className="grid gap-2 min-[700px]:grid-cols-2">
        <label className="grid gap-1 text-sm">
          {t('documents.pageFilters.label')}
          <Input
            className="h-11"
            maxLength={200}
            value={filter.label ?? ''}
            placeholder={filter.field.slice(filter.field.indexOf('.') + 1)}
            onChange={(e) => {
              onChange({ label: e.target.value })
            }}
          />
        </label>
        <label className="grid gap-1 text-sm">
          {t('documents.pageFilters.field')}
          <NativeSelect
            className="w-full"
            value={filter.field}
            onChange={(e) => {
              const f = fields.find((x) => x.ref === e.target.value)
              if (f) onChange({ field: f.ref, type: f.type })
            }}
          >
            {!known && <option value={filter.field}>{filter.field}</option>}
            {fields.map((f) => (
              <option key={f.ref} value={f.ref}>
                {f.label}
              </option>
            ))}
          </NativeSelect>
        </label>
        <label className="grid gap-1 text-sm">
          {t('documents.pageFilters.operator')}
          <NativeSelect
            className="w-full"
            value={filter.op}
            onChange={(e) => {
              onChange({ op: e.target.value as PageFilterOp })
            }}
          >
            {PAGE_FILTER_OPS[filter.type].map((op) => (
              <option key={op} value={op}>
                {t(`builder.op.${op}`)}
              </option>
            ))}
          </NativeSelect>
        </label>
        <label className="grid gap-1 text-sm">
          {t('documents.pageFilters.scope')}
          <NativeSelect
            className="w-full"
            value={filterSection(filter) ?? ''}
            onChange={(e) => {
              const section = sections.find((x) => x.id === e.target.value)
              onChange({ scope: section ? { sectionId: section.id } : undefined })
            }}
          >
            <option value="">{t('documents.pageFilters.scope_report')}</option>
            {sections.map((sec, i) => (
              <option key={sec.id} value={sec.id}>
                {t('documents.pageFilters.scope_section', { n: i + 1, dimension: sec.dimension })}
              </option>
            ))}
          </NativeSelect>
        </label>
        <label className="grid gap-1 text-sm">
          {t('documents.pageFilters.control')}
          <NativeSelect
            className="w-full"
            value={filter.control ?? ''}
            onChange={(e) => {
              const c = controls.find((x) => x === e.target.value)
              onChange({ control: c })
            }}
          >
            <option value="">{t('documents.pageFilters.control_none')}</option>
            {controls.map((c) => (
              <option key={c} value={c}>
                {t(`documents.pageFilters.control_${c}`)}
              </option>
            ))}
          </NativeSelect>
        </label>
        {(filter.control === 'dropdown' || filter.control === 'multiselect') && (
          <label className="grid gap-1 text-sm">
            {t('documents.pageFilters.valuesQuery')}
            <NativeSelect
              className="w-full"
              value={filter.valuesQueryId ?? ''}
              onChange={(e) => {
                onChange({ valuesQueryId: e.target.value || undefined })
              }}
            >
              <option value="">{t('documents.pageFilters.valuesQuery_none')}</option>
              {definition.queries.map((q) => (
                <option key={q.id} value={q.id}>
                  {q.name}
                </option>
              ))}
            </NativeSelect>
          </label>
        )}
      </div>
      <div className="grid gap-1 text-sm">
        <span>
          {t(filter.control ? 'documents.pageFilters.default' : 'documents.pageFilters.value')}
        </span>
        <FilterInput
          key={`${filter.op}|${filter.type}|${filter.control ?? ''}|${filter.valuesQueryId ?? ''}`}
          filter={filter}
          definition={definition}
          reportId={reportId}
          values={filter.value ?? []}
          onChange={(value) => {
            onChange({ value })
          }}
        />
      </div>
      <Button
        type="button"
        variant="outline"
        className="min-h-11 justify-self-start"
        aria-label={t('documents.pageFilters.remove', { name })}
        onClick={onRemove}
      >
        <Trash2 aria-hidden="true" />
        {t('documents.pageFilters.removeShort')}
      </Button>
    </fieldset>
  )
}

/** The control a value of a filter is entered with: by the filter's control, else by type and operator. */
function FilterInput({
  filter,
  definition,
  reportId,
  values,
  onChange,
}: {
  filter: PageFilter
  definition: DocumentDefinition
  reportId: string
  values: PromptValue[]
  onChange: (values: PromptValue[]) => void
}) {
  const { t } = useTranslation()
  const model = filterModel(filter.field)
  const list = filter.control === 'dropdown' || filter.control === 'multiselect'
  // The choices of a values query come from the server, which reads the query
  // from the SAVED document: only when the saved filter names the same query.
  const saved = useContext(SavedDocumentContext)
  const wanted = list && filter.valuesQueryId !== undefined
  const isSaved = useMemo(() => {
    if (!wanted || !saved) return false
    try {
      const savedFilters = JSON.parse(saved.pageFilters.get(reportId) ?? '[]') as PageFilter[]
      return savedFilters.some(
        (f) => f.id === filter.id && f.valuesQueryId === filter.valuesQueryId,
      )
    } catch {
      return false
    }
  }, [wanted, saved, reportId, filter.id, filter.valuesQueryId])
  const fromQuery = wanted && isSaved
  const prompt = useMemo(
    () => ({
      ...asPrompt(filter),
      ...(list && filter.type !== 'boolean'
        ? {
            // A list of choices from the saved query is filled in below; the
            // marker only makes the control a picker.
            values: fromQuery
              ? { kind: 'static' as const, items: [] }
              : {
                  kind: 'field' as const,
                  model,
                  field: filter.field.slice(model.length + 1),
                },
          }
        : {}),
    }),
    [filter, list, model, fromQuery],
  )
  const fieldChoices = useChoices(prompt, definition)
  const queryChoices = usePageFilterValues(
    saved?.id ?? '',
    saved?.version ?? 0,
    reportId,
    filter.id,
    filter.type,
    fromQuery && saved !== undefined,
  )
  const choices = fromQuery ? queryChoices : fieldChoices
  const label = filterName(filter)
  if (filter.control === 'daterange') {
    return <DateRange label={label} values={values} onChange={onChange} />
  }
  // The choices need the query builder (a field) or the saved document (a query); without them the value is typed.
  const usable = choices && choices.status !== 'error'
  const note = !wanted
    ? undefined
    : !isSaved
      ? t('documents.pageFilters.valuesFallback', {
          query: findQuery(definition, filter.valuesQueryId ?? '')?.name ?? '',
        })
      : choices?.status === 'error'
        ? t('documents.pageFilters.valuesError')
        : choices?.truncated
          ? t('documents.pageFilters.valuesTruncated', { max: MAX_CHOICES })
          : undefined
  return (
    <div className="grid gap-1">
      <PromptControl
        prompt={usable ? prompt : { ...prompt, values: undefined }}
        label={label}
        values={values}
        onChange={onChange}
        choices={usable ? choices : undefined}
      />
      {note && <p className="text-xs text-muted-foreground">{note}</p>}
    </div>
  )
}

function DateRange({
  label,
  values,
  onChange,
}: {
  label: string
  values: PromptValue[]
  onChange: (values: PromptValue[]) => void
}) {
  const { t } = useTranslation()
  const [from, setFrom] = useState(values[0] === undefined ? '' : valueText(values[0]))
  const [to, setTo] = useState(values[1] === undefined ? '' : valueText(values[1]))
  const emit = (a: string, b: string) => {
    const x = parseValue('date', a)
    const y = parseValue('date', b)
    onChange(x !== undefined && y !== undefined ? [x, y] : [])
  }
  return (
    <div className="grid grid-cols-2 gap-2">
      <Input
        type="date"
        className="h-11"
        aria-label={t('documents.pageFilters.from', { name: label })}
        value={from}
        onChange={(e) => {
          setFrom(e.target.value)
          emit(e.target.value, to)
        }}
      />
      <Input
        type="date"
        className="h-11"
        aria-label={t('documents.pageFilters.to', { name: label })}
        value={to}
        onChange={(e) => {
          setTo(e.target.value)
          emit(from, e.target.value)
        }}
      />
    </div>
  )
}
