// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation } from '@tanstack/react-query'
import { CircleCheck, CircleX, PlugZap } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { api, unwrap } from '@/api/client'
import {
  type ConnectionTestResult,
  type DataSource,
  type DataSourceInput,
  type DataSourceKind,
  type TLSMode,
  UPLOADS_KIND,
} from '@/api/datasources'
import { Field, FormError, PasswordField } from '@/components/auth/fields'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { formText } from '@/lib/form'
import { cn } from '@/lib/utils'

const TLS_MODES: TLSMode[] = ['verify-full', 'verify-ca', 'require', 'disable']

/** Classes of a native select, matching Input. */
export const selectClassName =
  'h-9 w-full min-w-0 rounded-md border border-input bg-transparent px-3 py-1 text-base shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 disabled:cursor-not-allowed disabled:opacity-50 md:text-sm dark:bg-input/30'

interface SelectFieldProps extends React.ComponentProps<'select'> {
  label: string
  hint?: string
}

export function SelectField({ label, hint, id, className, children, ...props }: SelectFieldProps) {
  const auto = useId()
  const selectId = id ?? auto
  const hintId = `${selectId}-hint`
  return (
    <div className="grid gap-2">
      <Label htmlFor={selectId}>{label}</Label>
      <select
        id={selectId}
        aria-describedby={hint ? hintId : undefined}
        className={cn(selectClassName, className)}
        {...props}
      >
        {children}
      </select>
      {hint && (
        <p id={hintId} className="text-xs text-muted-foreground">
          {hint}
        </p>
      )}
    </div>
  )
}

/**
 * Reads the form into a DataSourceInput. Secrets left empty are omitted so
 * the server keeps the stored ones; settings the form does not show (SSH,
 * limits, TLS certificates) are carried over from the stored source.
 */
function readInput(form: HTMLFormElement, kind: DataSourceKind, source?: DataSource) {
  const data = new FormData(form)
  const text = (name: string) => formText(data, name).trim()
  const input: DataSourceInput = {
    name: text('name'),
    description: text('description'),
    kind: kind.kind,
  }
  if (kind.kind !== UPLOADS_KIND || source) input.database = text('database') || source?.database
  if (kind.capabilities.network) {
    input.host = text('host')
    const port = text('port')
    input.port = port ? Number(port) : 0
    input.username = text('username')
    const password = formText(data, 'password')
    if (password) input.password = password
  }
  if (kind.capabilities.tls) {
    input.tlsMode = text('tlsMode') as TLSMode
  }
  const options = new Map(Object.entries(source?.options ?? {}))
  for (const opt of kind.options) {
    const v = formText(data, `option.${opt.key}`)
    if (opt.secret) {
      if (v) options.set(opt.key, v)
    } else if (v.trim()) {
      options.set(opt.key, v.trim())
    } else {
      options.delete(opt.key)
    }
  }
  input.options = Object.fromEntries(options)
  if (source) {
    input.tlsServerName = source.tlsServerName
    input.tlsCaCert = source.tlsCaCert
    input.tlsClientCert = source.tlsClientCert
    input.limits = source.limits
    if (source.ssh) {
      const { host, port, user, hostKey } = source.ssh
      input.ssh = { host, port, user, hostKey }
    }
  }
  return input
}

interface SourceFormProps {
  id: string
  kind: DataSourceKind
  /** The stored source when editing. */
  source?: DataSource
  error?: unknown
  onSubmit: (input: DataSourceInput) => void
}

/** Connection settings of one data source, shaped by its connector kind. */
export function SourceForm({ id, kind, source, error, onSubmit }: SourceFormProps) {
  const { t } = useTranslation()
  const [result, setResult] = useState<ConnectionTestResult>()
  const network = kind.capabilities.network
  const uploads = kind.kind === UPLOADS_KIND
  const keep = t('dataSources.form.keepSecret')

  const test = useMutation({
    mutationFn: async (body: DataSourceInput) =>
      source
        ? unwrap(
            await api.POST('/api/v1/datasources/{dataSourceId}/test', {
              params: { path: { dataSourceId: source.id } },
              body,
            }),
          )
        : unwrap(await api.POST('/api/v1/datasources/test', { body })),
    onMutate: () => {
      setResult(undefined)
    },
    onSuccess: setResult,
  })

  return (
    <form
      id={id}
      className="grid gap-4"
      onSubmit={(e) => {
        e.preventDefault()
        onSubmit(readInput(e.currentTarget, kind, source))
      }}
    >
      <FormError error={error ?? test.error} />
      <Field
        label={t('dataSources.form.name')}
        name="name"
        defaultValue={source?.name}
        maxLength={200}
        required
      />
      <Field
        label={t('dataSources.form.description')}
        name="description"
        defaultValue={source?.description}
        maxLength={2000}
      />
      {network && (
        <div className="grid gap-4 sm:grid-cols-[1fr_8rem]">
          <Field
            label={t('dataSources.form.host')}
            name="host"
            defaultValue={source?.host}
            autoComplete="off"
            required
          />
          <Field
            label={t('dataSources.form.port')}
            name="port"
            type="number"
            min={1}
            max={65535}
            placeholder={kind.defaultPort ? String(kind.defaultPort) : undefined}
            defaultValue={source?.port === 0 ? undefined : source?.port}
          />
        </div>
      )}
      {!uploads && (
        <Field
          label={network ? t('dataSources.form.database') : t('dataSources.form.file')}
          hint={network ? undefined : t('dataSources.form.fileHint')}
          name="database"
          defaultValue={source?.database}
          autoComplete="off"
          required={!network}
        />
      )}
      {uploads && !source && (
        <p className="text-sm text-muted-foreground">{t('dataSources.form.uploadsHint')}</p>
      )}
      {network && (
        <div className="grid gap-4 sm:grid-cols-2">
          <Field
            label={t('dataSources.form.username')}
            name="username"
            defaultValue={source?.username}
            autoComplete="off"
          />
          <PasswordField
            label={t('dataSources.form.password')}
            name="password"
            autoComplete="new-password"
            placeholder={source?.hasPassword ? keep : undefined}
          />
        </div>
      )}
      {kind.capabilities.tls && (
        <SelectField
          label={t('dataSources.form.tlsMode')}
          hint={t('dataSources.form.tlsHint')}
          name="tlsMode"
          defaultValue={source?.tlsMode ?? 'verify-full'}
        >
          {TLS_MODES.map((m) => (
            <option key={m} value={m}>
              {t(`dataSources.tls.${m}`)}
            </option>
          ))}
        </SelectField>
      )}
      {kind.options.map((opt) =>
        opt.secret ? (
          <PasswordField
            key={opt.key}
            label={opt.key}
            hint={opt.description}
            name={`option.${opt.key}`}
            autoComplete="new-password"
            placeholder={source?.secretOptions.includes(opt.key) ? keep : undefined}
          />
        ) : (
          <Field
            key={opt.key}
            label={opt.key}
            hint={opt.description}
            name={`option.${opt.key}`}
            defaultValue={source?.options[opt.key]}
            autoComplete="off"
          />
        ),
      )}
      {source?.ssh && (
        <p className="text-xs text-muted-foreground">
          {t('dataSources.form.sshKept', { host: source.ssh.host })}
        </p>
      )}
      {!uploads && (
        <div className="flex flex-wrap items-center gap-3">
          <Button
            type="button"
            variant="outline"
            disabled={test.isPending}
            onClick={(e) => {
              const form = e.currentTarget.form
              if (!form?.reportValidity()) return
              test.mutate(readInput(form, kind, source))
            }}
          >
            <PlugZap aria-hidden="true" />
            {test.isPending ? t('dataSources.testing') : t('dataSources.test')}
          </Button>
          <TestResult result={result} />
        </div>
      )}
    </form>
  )
}

export function TestResult({ result }: { result?: ConnectionTestResult }) {
  const { t } = useTranslation()
  if (!result) return null
  return result.ok ? (
    <p role="status" className="flex items-center gap-1.5 text-sm text-success">
      <CircleCheck aria-hidden="true" className="size-4" />
      {t('dataSources.testOk', { ms: result.latencyMs })}
    </p>
  ) : (
    <p role="status" className="flex items-center gap-1.5 text-sm text-destructive">
      <CircleX aria-hidden="true" className="size-4 shrink-0" />
      {t('dataSources.testFailed', { error: result.error ?? '' })}
    </p>
  )
}
