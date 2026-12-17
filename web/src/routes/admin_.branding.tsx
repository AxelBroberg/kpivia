// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Palette, Trash2, Upload } from 'lucide-react'
import { useId, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { type Branding, brandingLogoUrl, brandingQueryOptions } from '@/api/branding'
import { api, expectOk, unwrap } from '@/api/client'
import { QueryError } from '@/components/admin/common'
import { Field, FormError } from '@/components/auth/fields'
import { PageHeader } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Label } from '@/components/ui/label'
import { NativeSelect } from '@/components/ui/native-select'
import { Skeleton } from '@/components/ui/skeleton'
import { FONT_PRESETS, foregroundFor, normalizeColor } from '@/lib/branding'
import { ensureSections } from '@/i18n/sections'

export const Route = createFileRoute('/admin_/branding')({
  loader: () => ensureSections('branding'),
  component: BrandingPage,
})

const textareaClass =
  'min-h-20 w-full rounded-md border border-input bg-transparent px-3 py-2 text-base shadow-xs outline-none placeholder:text-muted-foreground focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 md:text-sm dark:bg-input/30'

function BrandingPage() {
  const { t } = useTranslation()
  const branding = useQuery(brandingQueryOptions)
  return (
    <>
      <PageHeader title={t('branding.title')} description={t('branding.description')} />
      {branding.isPending ? (
        <Skeleton className="h-96 w-full" />
      ) : branding.isError ? (
        <QueryError
          error={branding.error}
          icon={Palette}
          title={t('branding.title')}
          permission="settings.manage"
        />
      ) : (
        <div className="grid gap-6">
          <LogoCard branding={branding.data} />
          <SettingsCard key={branding.data.updatedAt ?? 'new'} branding={branding.data} />
          <p className="max-w-prose text-sm text-muted-foreground">
            <strong className="font-medium text-foreground">{t('branding.embedTitle')}. </strong>
            {t('branding.embedBody')}
          </p>
        </div>
      )}
    </>
  )
}

function LogoCard({ branding }: { branding: Branding }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const input = useRef<HTMLInputElement>(null)
  const refresh = async (saved: Branding) => {
    queryClient.setQueryData(brandingQueryOptions.queryKey, saved)
    await queryClient.invalidateQueries({ queryKey: brandingQueryOptions.queryKey })
  }
  const upload = useMutation({
    mutationFn: async (file: File) =>
      unwrap(
        await api.PUT('/api/v1/branding/logo', {
          // The body is the image itself, not JSON.
          body: file as unknown as string,
          bodySerializer: (body: unknown) => body as BodyInit,
          headers: { 'Content-Type': 'application/octet-stream' },
        }),
      ),
    onSuccess: async (saved) => {
      await refresh(saved)
      toast.success(t('branding.logoUploaded'))
    },
  })
  const remove = useMutation({
    mutationFn: async () => {
      const result = await api.DELETE('/api/v1/branding/logo')
      expectOk(result)
      return result.data as Branding
    },
    onSuccess: async (saved) => {
      await refresh(saved)
      toast.success(t('branding.logoRemoved'))
    },
  })
  const has = branding.logoVersion > 0
  const fileId = useId()
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('branding.logo')}</CardTitle>
        <CardDescription>{t('branding.logoHint')}</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        <div className="flex items-center gap-4">
          {has ? (
            <img
              src={brandingLogoUrl(branding.logoVersion)}
              alt={t('branding.logoAlt')}
              className="size-16 rounded-md border bg-card object-contain p-1"
            />
          ) : (
            <p className="text-sm text-muted-foreground">{t('branding.logoNone')}</p>
          )}
        </div>
        <div className="flex flex-wrap gap-2">
          <input
            ref={input}
            id={fileId}
            type="file"
            className="sr-only"
            accept="image/png,image/jpeg,image/webp,image/svg+xml"
            aria-label={has ? t('branding.logoReplace') : t('branding.logoUpload')}
            onChange={(e) => {
              const file = e.target.files?.[0]
              e.target.value = ''
              if (file) upload.mutate(file)
            }}
          />
          <Button
            variant="outline"
            disabled={upload.isPending}
            onClick={() => {
              input.current?.click()
            }}
          >
            <Upload aria-hidden="true" />
            {upload.isPending
              ? t('branding.working')
              : has
                ? t('branding.logoReplace')
                : t('branding.logoUpload')}
          </Button>
          {has && (
            <Button
              variant="outline"
              disabled={remove.isPending}
              onClick={() => {
                remove.mutate()
              }}
            >
              <Trash2 aria-hidden="true" />
              {t('branding.logoRemove')}
            </Button>
          )}
        </div>
        <FormError error={upload.error ?? remove.error} />
      </CardContent>
    </Card>
  )
}

function SettingsCard({ branding }: { branding: Branding }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const fontId = useId()
  const headerId = useId()
  const footerId = useId()
  const [productName, setProductName] = useState(branding.productName)
  const [primaryColor, setPrimaryColor] = useState(branding.primaryColor)
  const [primaryColorDark, setPrimaryColorDark] = useState(branding.primaryColorDark)
  const [font, setFont] = useState<string>(branding.font)
  const [emailHeader, setEmailHeader] = useState(branding.emailHeader)
  const [emailFooter, setEmailFooter] = useState(branding.emailFooter)
  const save = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.PUT('/api/v1/branding', {
          body: {
            productName,
            primaryColor,
            primaryColorDark,
            font: font as Branding['font'],
            emailHeader,
            emailFooter,
          },
        }),
      ),
    onSuccess: (saved) => {
      queryClient.setQueryData(brandingQueryOptions.queryKey, saved)
      toast.success(t('branding.saved'))
    },
  })
  const preview = normalizeColor(primaryColor)
  return (
    <form
      className="grid gap-6"
      onSubmit={(e) => {
        e.preventDefault()
        save.mutate()
      }}
    >
      <Card>
        <CardHeader>
          <CardTitle>{t('branding.identity')}</CardTitle>
        </CardHeader>
        <CardContent>
          <Field
            label={t('branding.productName')}
            hint={t('branding.productNameHint')}
            value={productName}
            maxLength={60}
            placeholder="Kpivia"
            onChange={(e) => {
              setProductName(e.target.value)
            }}
          />
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>{t('branding.appearance')}</CardTitle>
        </CardHeader>
        <CardContent className="grid gap-4 sm:grid-cols-2">
          <Field
            label={t('branding.primaryColor')}
            hint={t('branding.primaryColorHint')}
            value={primaryColor}
            maxLength={7}
            placeholder="#4f46e5"
            pattern="(#[0-9a-fA-F]{6})?"
            onChange={(e) => {
              setPrimaryColor(e.target.value.trim())
            }}
          />
          <Field
            label={t('branding.primaryColorDark')}
            hint={t('branding.primaryColorDarkHint')}
            value={primaryColorDark}
            maxLength={7}
            placeholder="#818cf8"
            pattern="(#[0-9a-fA-F]{6})?"
            onChange={(e) => {
              setPrimaryColorDark(e.target.value.trim())
            }}
          />
          <div className="grid gap-2">
            <Label htmlFor={fontId}>{t('branding.font')}</Label>
            <NativeSelect
              id={fontId}
              value={font}
              onChange={(e) => {
                setFont(e.target.value)
              }}
            >
              <option value="">{t('branding.fontDefault')}</option>
              {FONT_PRESETS.map((f) => (
                <option key={f} value={f}>
                  {t(`branding.fonts.${f}`)}
                </option>
              ))}
            </NativeSelect>
            <p className="text-xs text-muted-foreground">{t('branding.fontHint')}</p>
          </div>
          <div className="grid gap-2">
            <span className="text-sm font-medium">{t('branding.preview')}</span>
            <div className="flex items-center gap-3">
              <span
                className="inline-flex h-9 items-center rounded-md px-4 text-sm font-medium"
                style={
                  preview
                    ? { backgroundColor: preview, color: foregroundFor(preview) }
                    : { backgroundColor: 'var(--brand)', color: 'var(--brand-foreground)' }
                }
              >
                {t('branding.previewButton')}
              </span>
              <Badge variant="secondary">{t('branding.previewBadge')}</Badge>
            </div>
          </div>
        </CardContent>
      </Card>
      <Card>
        <CardHeader>
          <CardTitle>{t('branding.emails')}</CardTitle>
          <CardDescription>{t('branding.emailHint')}</CardDescription>
        </CardHeader>
        <CardContent className="grid gap-4">
          <div className="grid gap-2">
            <Label htmlFor={headerId}>{t('branding.emailHeader')}</Label>
            <textarea
              id={headerId}
              className={textareaClass}
              maxLength={500}
              value={emailHeader}
              onChange={(e) => {
                setEmailHeader(e.target.value)
              }}
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor={footerId}>{t('branding.emailFooter')}</Label>
            <textarea
              id={footerId}
              className={textareaClass}
              maxLength={1000}
              value={emailFooter}
              onChange={(e) => {
                setEmailFooter(e.target.value)
              }}
            />
          </div>
        </CardContent>
      </Card>
      <FormError error={save.error} />
      <div>
        <Button type="submit" disabled={save.isPending}>
          {save.isPending ? t('branding.working') : t('branding.save')}
        </Button>
      </div>
    </form>
  )
}
