// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { X, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'

import type { Role } from '@/api/access'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'

/** One group-to-role mapping being edited. */
export interface MappingRow {
  key: number
  group: string
  role: string
}

/** Editable list of group-to-role mappings, shared by the OIDC and SAML forms. */
export function MappingsFieldset({
  rows,
  setRows,
  roles,
}: {
  rows: MappingRow[]
  setRows: (update: (rows: MappingRow[]) => MappingRow[]) => void
  roles: Role[]
}) {
  const { t } = useTranslation()
  const [nextKey, setNextKey] = useState(rows.length)
  return (
    <fieldset className="grid gap-2">
      <legend className="text-sm font-medium">{t('sso.admin.mappings')}</legend>
      <p className="text-xs text-muted-foreground">{t('sso.admin.mappingsHint')}</p>
      {rows.length === 0 && (
        <p className="text-sm text-muted-foreground">{t('sso.admin.noMappings')}</p>
      )}
      {rows.map((row) => (
        <div key={row.key} className="flex items-end gap-2">
          <div className="grid flex-1 gap-1">
            <Label htmlFor={`map-group-${String(row.key)}`}>{t('sso.admin.group')}</Label>
            <Input
              id={`map-group-${String(row.key)}`}
              value={row.group}
              maxLength={256}
              onChange={(e) => {
                setRows((rs) =>
                  rs.map((r) => (r.key === row.key ? { ...r, group: e.target.value } : r)),
                )
              }}
            />
          </div>
          <div className="grid w-44 gap-1">
            <Label htmlFor={`map-role-${String(row.key)}`}>{t('sso.admin.role')}</Label>
            <NativeSelect
              id={`map-role-${String(row.key)}`}
              value={row.role}
              onChange={(e) => {
                setRows((rs) =>
                  rs.map((r) => (r.key === row.key ? { ...r, role: e.target.value } : r)),
                )
              }}
            >
              {roles.map((r) => (
                <option key={r.key} value={r.key}>
                  {r.name}
                </option>
              ))}
            </NativeSelect>
          </div>
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label={t('sso.admin.removeMapping', { group: row.group })}
            onClick={() => {
              setRows((rs) => rs.filter((r) => r.key !== row.key))
            }}
          >
            <X aria-hidden="true" />
          </Button>
        </div>
      ))}
      <div>
        <Button
          type="button"
          variant="outline"
          size="sm"
          onClick={() => {
            setRows((rs) => [...rs, { key: nextKey, group: '', role: roles[0]?.key ?? 'viewer' }])
            setNextKey((k) => k + 1)
          }}
        >
          <Plus aria-hidden="true" />
          {t('sso.admin.addMapping')}
        </Button>
      </div>
    </fieldset>
  )
}

export function CheckField({
  id,
  label,
  hint,
  checked,
  onChange,
}: {
  id: string
  label: string
  hint?: string
  checked: boolean
  onChange: (v: boolean) => void
}) {
  return (
    <div className="flex items-start gap-3">
      <input
        id={id}
        type="checkbox"
        className="mt-1"
        checked={checked}
        aria-describedby={hint ? `${id}-hint` : undefined}
        onChange={(e) => {
          onChange(e.target.checked)
        }}
      />
      <div className="grid gap-0.5">
        <Label htmlFor={id}>{label}</Label>
        {hint && (
          <p id={`${id}-hint`} className="text-xs text-muted-foreground">
            {hint}
          </p>
        )}
      </div>
    </div>
  )
}
