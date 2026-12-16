// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import { ApiError } from '@/api/client'
import {
  type InputColumn,
  type InputRow,
  type InputTable,
  createInputRow,
  deleteInputRow,
  inputRowsOptions,
  inputTableOptions,
  updateInputRow,
} from '@/api/inputs'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table'

import { type InputDraft, type InputErrors, draftFromValues, valuesFromDraft } from './input-values'

/** Columns a person may see: restricted ones only for people who manage the table. */
function visible(table: InputTable): InputColumn[] {
  return table.columns.filter((c) => !c.restricted || table.level === 'manage')
}

/** What a failed request means for the person, as a message key and detail. */
function useProblemText() {
  const { t } = useTranslation()
  return (e: unknown): string => {
    if (e instanceof ApiError) {
      if (e.status === 409) return t('input.conflict')
      if (e.status === 403) return t('input.forbidden')
      if (e.status === 404) return t('input.notFound')
      if (e.status === 422) return e.message
    }
    return t('input.saveFailed')
  }
}

function Field({
  column,
  value,
  error,
  idPrefix,
  onChange,
}: {
  column: InputColumn
  value: string
  error?: InputErrors[string]
  idPrefix: string
  onChange: (v: string) => void
}) {
  const { t } = useTranslation()
  const id = `${idPrefix}-${column.name}`
  const common = {
    id,
    'aria-invalid': error ? true : undefined,
    'aria-describedby': error ? `${id}-error` : undefined,
  }
  let control
  switch (column.type) {
    case 'boolean':
      control = (
        <NativeSelect
          {...common}
          value={value}
          onChange={(e) => {
            onChange(e.currentTarget.value)
          }}
        >
          <option value="" />
          <option value="true">{t('input.yes')}</option>
          <option value="false">{t('input.no')}</option>
        </NativeSelect>
      )
      break
    case 'enum':
      control = (
        <NativeSelect
          {...common}
          value={value}
          onChange={(e) => {
            onChange(e.currentTarget.value)
          }}
        >
          <option value="" />
          {(column.options ?? []).map((o) => (
            <option key={o} value={o}>
              {o}
            </option>
          ))}
        </NativeSelect>
      )
      break
    default: {
      const type =
        column.type === 'integer' || column.type === 'number'
          ? 'number'
          : column.type === 'date'
            ? 'date'
            : column.type === 'timestamp'
              ? 'datetime-local'
              : 'text'
      control = (
        <Input
          {...common}
          type={type}
          step={column.type === 'number' ? 'any' : undefined}
          min={column.min}
          max={column.max}
          value={value}
          onChange={(e) => {
            onChange(e.currentTarget.value)
          }}
        />
      )
    }
  }
  return (
    <div className="grid gap-1">
      <Label htmlFor={id} className="text-xs">
        {column.label === '' ? column.name : column.label}
        {column.required && <span aria-hidden="true"> *</span>}
      </Label>
      {control}
      {error && (
        <p id={`${id}-error`} className="text-xs text-destructive">
          {t(`input.error_${error}`)}
        </p>
      )}
    </div>
  )
}

function Loading({ label }: { label: string }) {
  return <Skeleton className="h-full w-full" aria-label={label} />
}

/** A form that adds rows to an input table, as the viewer. */
export function InputFormCardBody({ tableId, readOnly }: { tableId: string; readOnly?: boolean }) {
  const { t } = useTranslation()
  const problem = useProblemText()
  const client = useQueryClient()
  const table = useQuery(inputTableOptions(tableId))
  const [draft, setDraft] = useState<InputDraft>({})
  const [errors, setErrors] = useState<InputErrors>({})
  const [saved, setSaved] = useState(false)
  const add = useMutation({
    mutationFn: (values: Parameters<typeof createInputRow>[1]) => createInputRow(tableId, values),
    onSuccess: async () => {
      setDraft({})
      setSaved(true)
      await client.invalidateQueries({ queryKey: ['input-rows', tableId] })
    },
  })

  if (table.isPending) return <Loading label={t('dashboards.cardLoading')} />
  if (table.isError) {
    return (
      <p role="alert" className="p-2 text-sm text-muted-foreground">
        {table.error instanceof ApiError && table.error.status === 404
          ? t('input.notFound')
          : t('dashboards.cardError')}
      </p>
    )
  }
  const tab = table.data
  if (readOnly || tab.level === 'view') {
    return <p className="p-2 text-sm text-muted-foreground">{t('input.formReadOnly')}</p>
  }
  const columns = visible(tab).filter((c) => !c.restricted)
  return (
    <form
      className="grid gap-3"
      noValidate
      onSubmit={(e) => {
        e.preventDefault()
        setSaved(false)
        const r = valuesFromDraft(columns, draft)
        setErrors(r.errors)
        if (Object.keys(r.errors).length > 0) return
        add.mutate(r.values)
      }}
    >
      {columns.map((c) => (
        <Field
          key={c.name}
          column={c}
          idPrefix={`form-${tableId}`}
          value={draft[c.name] ?? ''}
          error={errors[c.name]}
          onChange={(v) => {
            setSaved(false)
            setDraft((d) => ({ ...d, [c.name]: v }))
          }}
        />
      ))}
      <div className="flex items-center gap-3">
        <Button type="submit" size="sm" disabled={add.isPending}>
          {add.isPending ? t('input.saving') : t('input.addRow')}
        </Button>
        {saved && (
          <p role="status" className="text-sm text-muted-foreground">
            {t('input.saved')}
          </p>
        )}
      </div>
      {add.isError && (
        <p role="alert" className="text-sm text-destructive">
          {problem(add.error)}
        </p>
      )}
    </form>
  )
}

function cellText(c: InputColumn, v: unknown, t: (k: 'input.yes' | 'input.no') => string): string {
  if (v === undefined || v === null) return ''
  if (c.type === 'boolean') return v === true ? t('input.yes') : t('input.no')
  if (c.type === 'timestamp' && typeof v === 'string')
    return new Date(v).toLocaleString(defaultLocale())
  return typeof v === 'string' || typeof v === 'number' ? String(v) : JSON.stringify(v)
}

/** An editable grid of the rows of an input table the viewer may see. */
export function InputTableCardBody({
  tableId,
  readOnly,
  label,
}: {
  tableId: string
  readOnly?: boolean
  label?: string
}) {
  const { t } = useTranslation()
  const problem = useProblemText()
  const client = useQueryClient()
  const table = useQuery(inputTableOptions(tableId))
  const rows = useQuery(inputRowsOptions(tableId))
  const [editing, setEditing] = useState<{ row: InputRow; draft: InputDraft }>()
  const [errors, setErrors] = useState<InputErrors>({})
  const [confirming, setConfirming] = useState<string>()

  const reload = async () => {
    setEditing(undefined)
    setConfirming(undefined)
    await client.invalidateQueries({ queryKey: ['input-rows', tableId] })
  }
  const save = useMutation({
    mutationFn: (v: { row: InputRow; values: Parameters<typeof createInputRow>[1] }) =>
      updateInputRow(tableId, v.row.id, v.values, v.row.version),
    onSuccess: reload,
  })
  const remove = useMutation({
    mutationFn: (row: InputRow) => deleteInputRow(tableId, row.id, row.version),
    onSuccess: reload,
  })

  if (table.isPending || rows.isPending) return <Loading label={t('dashboards.cardLoading')} />
  if (table.isError || rows.isError) {
    const e = table.error ?? rows.error
    return (
      <p role="alert" className="p-2 text-sm text-muted-foreground">
        {e instanceof ApiError && (e.status === 403 || e.status === 404)
          ? t('input.notFound')
          : t('dashboards.cardError')}
      </p>
    )
  }
  const tab = table.data
  const columns = visible(tab)
  const canEdit = !readOnly && tab.level !== 'view'
  const failure = save.error ?? remove.error
  const conflict = failure instanceof ApiError && failure.status === 409

  return (
    <div className="grid gap-2">
      {failure && (
        <div role="alert" className="flex items-center gap-2 text-sm text-destructive">
          <span>{problem(failure)}</span>
          {conflict && (
            <Button
              size="sm"
              variant="outline"
              onClick={() => {
                save.reset()
                remove.reset()
                void reload()
              }}
            >
              {t('input.reload')}
            </Button>
          )}
        </div>
      )}
      <Table aria-label={label ?? tab.name}>
        <TableHeader>
          <TableRow>
            {columns.map((c) => (
              <TableHead key={c.name}>{c.label === '' ? c.name : c.label}</TableHead>
            ))}
            {canEdit && (
              <TableHead>
                <span className="sr-only">{t('input.actions')}</span>
              </TableHead>
            )}
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.data.length === 0 && (
            <TableRow>
              <TableCell colSpan={columns.length + 1} className="text-muted-foreground">
                {t('input.empty')}
              </TableCell>
            </TableRow>
          )}
          {rows.data.map((row) => {
            const isEditing = editing?.row.id === row.id
            return (
              <TableRow key={`${row.id}-${String(row.version)}`}>
                {columns.map((c) => (
                  <TableCell key={c.name}>
                    {isEditing ? (
                      <Field
                        column={c}
                        idPrefix={`row-${row.id}`}
                        value={editing.draft[c.name] ?? ''}
                        error={errors[c.name]}
                        onChange={(v) => {
                          setEditing({ row, draft: { ...editing.draft, [c.name]: v } })
                        }}
                      />
                    ) : (
                      cellText(c, row.values[c.name], t)
                    )}
                  </TableCell>
                ))}
                {canEdit && (
                  <TableCell className="whitespace-nowrap">
                    {isEditing ? (
                      <>
                        <Button
                          size="sm"
                          disabled={save.isPending}
                          onClick={() => {
                            const r = valuesFromDraft(columns, editing.draft)
                            setErrors(r.errors)
                            if (Object.keys(r.errors).length === 0) {
                              save.mutate({ row, values: r.values })
                            }
                          }}
                        >
                          {t('input.save')}
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() => {
                            setEditing(undefined)
                            setErrors({})
                          }}
                        >
                          {t('input.cancel')}
                        </Button>
                      </>
                    ) : (
                      <>
                        <Button
                          size="sm"
                          variant="ghost"
                          onClick={() => {
                            save.reset()
                            setErrors({})
                            setEditing({ row, draft: draftFromValues(columns, row.values) })
                          }}
                        >
                          {t('input.edit')}
                        </Button>
                        <Button
                          size="sm"
                          variant="ghost"
                          disabled={remove.isPending}
                          onClick={() => {
                            if (confirming === row.id) remove.mutate(row)
                            else setConfirming(row.id)
                          }}
                        >
                          {confirming === row.id ? t('input.confirmDelete') : t('input.delete')}
                        </Button>
                      </>
                    )}
                  </TableCell>
                )}
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
    </div>
  )
}
