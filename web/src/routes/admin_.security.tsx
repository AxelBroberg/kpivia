// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { ShieldCheck } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, ApiError, unwrap } from '@/api/client'
import { type MfaPolicy, mfaSettingsQueryOptions } from '@/api/mfa'
import { FormError } from '@/components/auth/fields'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'

export const Route = createFileRoute('/admin_/security')({
  component: SecuritySettingsPage,
})

const POLICIES: { value: MfaPolicy; title: 'off' | 'privileged' | 'all' }[] = [
  { value: 'off', title: 'off' },
  { value: 'privileged', title: 'privileged' },
  { value: 'all', title: 'all' },
]

function SecuritySettingsPage() {
  const { t } = useTranslation()
  const settings = useQuery(mfaSettingsQueryOptions)
  return (
    <>
      <PageHeader title={t('mfa.admin.title')} description={t('mfa.admin.description')} />
      {settings.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : settings.isError ? (
        settings.error instanceof ApiError && settings.error.status === 403 ? (
          <EmptyState icon={ShieldCheck} title={t('mfa.admin.title')}>
            {t('mfa.admin.forbidden')}
          </EmptyState>
        ) : (
          <FormError error={settings.error} />
        )
      ) : (
        <PolicyCard current={settings.data.required} />
      )}
    </>
  )
}

function PolicyCard({ current }: { current: MfaPolicy }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [value, setValue] = useState<MfaPolicy>(current)
  const save = useMutation({
    mutationFn: async (required: MfaPolicy) =>
      unwrap(await api.PUT('/api/v1/settings/mfa', { body: { required } })),
    onSuccess: async (saved) => {
      toast.success(t('mfa.admin.saved'))
      queryClient.setQueryData(mfaSettingsQueryOptions.queryKey, saved)
      await queryClient.invalidateQueries({ queryKey: ['users'] })
    },
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{t('mfa.admin.policyTitle')}</h2>
        </CardTitle>
        <CardDescription>{t('mfa.admin.policyDescription')}</CardDescription>
      </CardHeader>
      <CardContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            save.mutate(value)
          }}
        >
          <FormError error={save.error} />
          <fieldset className="grid gap-3">
            <legend className="sr-only">{t('mfa.admin.policyTitle')}</legend>
            {POLICIES.map(({ value: v, title }) => (
              <div
                key={v}
                className="flex items-start gap-3 rounded-lg border p-3 has-[:checked]:border-brand has-[:checked]:bg-brand-subtle"
              >
                <input
                  id={`policy-${v}`}
                  type="radio"
                  name="policy"
                  value={v}
                  checked={value === v}
                  aria-describedby={`policy-${v}-hint`}
                  onChange={() => {
                    setValue(v)
                  }}
                  className="mt-1"
                />
                <div className="grid gap-0.5">
                  <Label htmlFor={`policy-${v}`}>{t(`mfa.admin.${title}`)}</Label>
                  <p id={`policy-${v}-hint`} className="text-sm text-muted-foreground">
                    {t(`mfa.admin.${title}Body`)}
                  </p>
                </div>
              </div>
            ))}
          </fieldset>
          <div>
            <Button type="submit" disabled={save.isPending || value === current}>
              {save.isPending ? t('auth.working') : t('mfa.admin.save')}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  )
}
