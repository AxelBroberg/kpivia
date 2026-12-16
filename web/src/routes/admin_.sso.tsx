import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { LogIn, MoreHorizontal, Plus, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { rolesQueryOptions } from '@/api/access'
import { api, expectOk, unwrap } from '@/api/client'
import {
  type SsoProvider,
  type SsoProviderInput,
  type SsoSettings,
  type SsoTestResult,
  ssoProvidersQueryOptions,
  ssoSettingsQueryOptions,
} from '@/api/sso'
import { QueryError } from '@/components/admin/common'
import { Field, FormError } from '@/components/auth/fields'
import { useErrorMessage } from '@/components/auth/hooks'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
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
import { formText } from '@/lib/form'

export const Route = createFileRoute('/admin_/sso')({
  component: SsoPage,
})

function SsoPage() {
  const { t } = useTranslation()
  const settings = useQuery(ssoSettingsQueryOptions)
  const providers = useQuery(ssoProvidersQueryOptions)
  const [editing, setEditing] = useState<SsoProvider | 'new'>()
  const [deleting, setDeleting] = useState<SsoProvider>()

  return (
    <>
      <PageHeader
        title={t('sso.admin.title')}
        description={t('sso.admin.description')}
        actions={
          <Button
            onClick={() => {
              setEditing('new')
            }}
          >
            <Plus aria-hidden="true" />
            {t('sso.admin.add')}
          </Button>
        }
      />
      <div className="grid gap-6">
        {settings.isPending ? (
          <Skeleton className="h-48 w-full" />
        ) : settings.isError ? (
          <QueryError
            error={settings.error}
            icon={LogIn}
            title={t('sso.admin.title')}
            permission="settings.manage"
          />
        ) : (
          <PolicyCard key={JSON.stringify(settings.data)} settings={settings.data} />
        )}
        {providers.isPending ? (
          <Skeleton className="h-48 w-full" />
        ) : providers.isError ? null : providers.data.length === 0 ? (
          <EmptyState icon={LogIn} title={t('sso.admin.empty')}>
            {t('sso.admin.emptyBody')}
          </EmptyState>
        ) : (
          <ProvidersTable providers={providers.data} onEdit={setEditing} onDelete={setDeleting} />
        )}
      </div>
      {editing && (
        <ProviderDialog
          provider={editing === 'new' ? undefined : editing}
          onClose={() => {
            setEditing(undefined)
          }}
        />
      )}
      {deleting && (
        <DeleteDialog
          provider={deleting}
          onClose={() => {
            setDeleting(undefined)
          }}
        />
      )}
    </>
  )
}

function PolicyCard({ settings }: { settings: SsoSettings }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [enforce, setEnforce] = useState(settings.enforce)
  const [emails, setEmails] = useState(settings.breakGlassEmails.join('\n'))
  const save = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.PUT('/api/v1/settings/sso', {
          body: {
            enforce,
            breakGlassEmails: emails
              .split(/[\s,;]+/)
              .map((e) => e.trim())
              .filter(Boolean),
          },
        }),
      ),
    onSuccess: async (saved) => {
      toast.success(t('sso.admin.settingsSaved'))
      queryClient.setQueryData(ssoSettingsQueryOptions.queryKey, saved)
      await queryClient.invalidateQueries({ queryKey: ['auth', 'sso'] })
    },
  })

  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{t('sso.admin.policyTitle')}</h2>
        </CardTitle>
        <CardDescription>{t('sso.admin.policyDescription')}</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        {settings.callbackUrl ? (
          <div className="grid gap-1">
            <Label htmlFor="sso-callback">{t('sso.admin.callbackLabel')}</Label>
            <Input
              id="sso-callback"
              readOnly
              value={settings.callbackUrl}
              aria-describedby="sso-callback-hint"
            />
            <p id="sso-callback-hint" className="text-xs text-muted-foreground">
              {t('sso.admin.callbackHint')}
            </p>
          </div>
        ) : (
          <p role="status" className="rounded-md border bg-muted px-3 py-2 text-sm">
            {t('sso.admin.noCallback')}
          </p>
        )}
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            save.mutate()
          }}
        >
          <FormError error={save.error} />
          <div className="flex items-start gap-3">
            <input
              id="sso-enforce"
              type="checkbox"
              className="mt-1"
              checked={enforce}
              aria-describedby="sso-enforce-hint"
              onChange={(e) => {
                setEnforce(e.target.checked)
              }}
            />
            <div className="grid gap-0.5">
              <Label htmlFor="sso-enforce">{t('sso.admin.enforce')}</Label>
              <p id="sso-enforce-hint" className="text-sm text-muted-foreground">
                {t('sso.admin.enforceHint')}
              </p>
            </div>
          </div>
          <div className="grid gap-2">
            <Label htmlFor="sso-break-glass">{t('sso.admin.breakGlass')}</Label>
            <textarea
              id="sso-break-glass"
              rows={3}
              value={emails}
              aria-describedby="sso-break-glass-hint"
              onChange={(e) => {
                setEmails(e.target.value)
              }}
              className="min-w-0 rounded-md border border-input bg-transparent px-3 py-2 text-base shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 md:text-sm dark:bg-input/30"
            />
            <p id="sso-break-glass-hint" className="text-xs text-muted-foreground">
              {t('sso.admin.breakGlassHint')}
            </p>
          </div>
          <div>
            <Button type="submit" disabled={save.isPending}>
              {save.isPending ? t('sso.admin.working') : t('sso.admin.saveSettings')}
            </Button>
          </div>
        </form>
      </CardContent>
    </Card>
  )
}

function ProvidersTable({
  providers,
  onEdit,
  onDelete,
}: {
  providers: SsoProvider[]
  onEdit: (p: SsoProvider) => void
  onDelete: (p: SsoProvider) => void
}) {
  const { t } = useTranslation()
  const errorMessage = useErrorMessage()
  const test = useMutation({
    mutationFn: async (p: SsoProvider) =>
      unwrap(
        await api.POST('/api/v1/settings/sso/providers/{providerId}/test', {
          params: { path: { providerId: p.id } },
        }),
      ),
    onSuccess: (result) => {
      if (result.ok) toast.success(t('sso.admin.test_ok'))
      else toast.error(t(`sso.admin.test_${result.code}`))
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  return (
    <div className="rounded-xl border bg-card">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('sso.admin.name')}</TableHead>
            <TableHead>{t('sso.admin.issuer')}</TableHead>
            <TableHead>{t('sso.admin.status')}</TableHead>
            <TableHead className="w-12">
              <span className="sr-only">{t('sso.admin.actions', { name: '' })}</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {providers.map((p) => (
            <TableRow key={p.id}>
              <TableCell className="font-medium">{p.name}</TableCell>
              <TableCell className="max-w-xs truncate text-muted-foreground">
                {p.issuerUrl}
              </TableCell>
              <TableCell>
                <div className="flex flex-wrap gap-1.5">
                  <Badge variant={p.enabled ? 'default' : 'secondary'}>
                    {p.enabled ? t('sso.admin.enabled') : t('sso.admin.disabled')}
                  </Badge>
                  {p.jitProvisioning && <Badge variant="outline">{t('sso.admin.jit')}</Badge>}
                </div>
              </TableCell>
              <TableCell>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      aria-label={t('sso.admin.actions', { name: p.name })}
                    >
                      <MoreHorizontal aria-hidden="true" />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem
                      onSelect={() => {
                        onEdit(p)
                      }}
                    >
                      {t('sso.admin.edit')}
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      onSelect={() => {
                        test.mutate(p)
                      }}
                    >
                      {t('sso.admin.test')}
                    </DropdownMenuItem>
                    <DropdownMenuSeparator />
                    <DropdownMenuItem
                      variant="destructive"
                      onSelect={() => {
                        onDelete(p)
                      }}
                    >
                      {t('sso.admin.delete')}
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}

function DeleteDialog({ provider, onClose }: { provider: SsoProvider; onClose: () => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const remove = useMutation({
    mutationFn: async () => {
      expectOk(
        await api.DELETE('/api/v1/settings/sso/providers/{providerId}', {
          params: { path: { providerId: provider.id } },
        }),
      )
    },
    onSuccess: async () => {
      toast.success(t('sso.admin.deleted', { name: provider.name }))
      onClose()
      await queryClient.invalidateQueries({ queryKey: ['settings', 'sso'] })
      await queryClient.invalidateQueries({ queryKey: ['auth', 'sso'] })
    },
  })
  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('sso.admin.deleteTitle', { name: provider.name })}</DialogTitle>
          <DialogDescription>{t('sso.admin.deleteBody')}</DialogDescription>
        </DialogHeader>
        <FormError error={remove.error} />
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t('sso.admin.cancel')}
          </Button>
          <Button
            variant="destructive"
            disabled={remove.isPending}
            onClick={() => {
              remove.mutate()
            }}
          >
            {remove.isPending ? t('sso.admin.working') : t('sso.admin.delete')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

interface MappingRow {
  key: number
  group: string
  role: string
}

function ProviderDialog({ provider, onClose }: { provider?: SsoProvider; onClose: () => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const roles = useQuery(rolesQueryOptions)
  const [issuer, setIssuer] = useState(provider?.issuerUrl ?? '')
  const [enabled, setEnabled] = useState(provider?.enabled ?? true)
  const [jit, setJit] = useState(provider?.jitProvisioning ?? false)
  const [verified, setVerified] = useState(provider?.requireEmailVerified ?? true)
  const [nextKey, setNextKey] = useState(provider?.groupRoleMappings.length ?? 0)
  const [rows, setRows] = useState<MappingRow[]>(
    (provider?.groupRoleMappings ?? []).map((m, i) => ({ key: i, ...m })),
  )
  const [testResult, setTestResult] = useState<SsoTestResult>()

  const test = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST('/api/v1/settings/sso/providers/test', { body: { issuerUrl: issuer } }),
      ),
    onSuccess: setTestResult,
  })

  const save = useMutation({
    mutationFn: async (body: SsoProviderInput) =>
      provider
        ? unwrap(
            await api.PUT('/api/v1/settings/sso/providers/{providerId}', {
              params: { path: { providerId: provider.id } },
              body,
            }),
          )
        : unwrap(await api.POST('/api/v1/settings/sso/providers', { body })),
    onSuccess: async (saved) => {
      toast.success(t(provider ? 'sso.admin.saved' : 'sso.admin.created', { name: saved.name }))
      onClose()
      await queryClient.invalidateQueries({ queryKey: ['settings', 'sso'] })
      await queryClient.invalidateQueries({ queryKey: ['auth', 'sso'] })
    },
  })

  const roleOptions = roles.data ?? []
  const assignable = roleOptions.filter((r) => r.key !== 'admin')

  return (
    <Dialog
      open
      onOpenChange={(o) => {
        if (!o) onClose()
      }}
    >
      <DialogContent className="max-h-[90vh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>
            {provider
              ? t('sso.admin.editTitle', { name: provider.name })
              : t('sso.admin.createTitle')}
          </DialogTitle>
          <DialogDescription>{t('sso.admin.formDescription')}</DialogDescription>
        </DialogHeader>
        <form
          id="sso-provider-form"
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            const form = new FormData(e.currentTarget)
            const secret = formText(form, 'clientSecret')
            save.mutate({
              name: formText(form, 'name'),
              issuerUrl: issuer,
              clientId: formText(form, 'clientId'),
              ...(secret ? { clientSecret: secret } : {}),
              scopes: formText(form, 'scopes').split(/\s+/).filter(Boolean),
              enabled,
              jitProvisioning: jit,
              requireEmailVerified: verified,
              defaultRole: formText(form, 'defaultRole'),
              emailClaim: formText(form, 'emailClaim'),
              nameClaim: formText(form, 'nameClaim'),
              groupsClaim: formText(form, 'groupsClaim'),
              groupRoleMappings: rows
                .filter((r) => r.group.trim() !== '' && r.role !== '')
                .map((r) => ({ group: r.group.trim(), role: r.role })),
            })
          }}
        >
          <FormError error={save.error} />
          <Field
            label={t('sso.admin.name')}
            name="name"
            required
            maxLength={100}
            defaultValue={provider?.name}
          />
          <div className="grid gap-2">
            <Field
              label={t('sso.admin.issuerUrl')}
              name="issuerUrl"
              type="url"
              required
              hint={t('sso.admin.issuerHint')}
              value={issuer}
              onChange={(e) => {
                setIssuer(e.target.value)
                setTestResult(undefined)
              }}
            />
            <div className="flex flex-wrap items-center gap-3">
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={test.isPending || issuer.trim() === ''}
                onClick={() => {
                  test.mutate()
                }}
              >
                {test.isPending ? t('sso.admin.testing') : t('sso.admin.testIssuer')}
              </Button>
              <div role="status" className="text-sm">
                {testResult && (
                  <span className={testResult.ok ? 'text-foreground' : 'text-destructive'}>
                    {t(`sso.admin.test_${testResult.code}`)}
                    {testResult.ok && testResult.pkce === false && ` ${t('sso.admin.test_pkce')}`}
                  </span>
                )}
                {test.isError && <FormError error={test.error} />}
              </div>
            </div>
          </div>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              label={t('sso.admin.clientId')}
              name="clientId"
              required
              maxLength={512}
              defaultValue={provider?.clientId}
              autoComplete="off"
            />
            <Field
              label={t('sso.admin.clientSecret')}
              name="clientSecret"
              type="password"
              autoComplete="new-password"
              maxLength={4096}
              hint={
                provider?.secretSet
                  ? t('sso.admin.clientSecretKept')
                  : t('sso.admin.clientSecretHint')
              }
            />
          </div>
          <Field
            label={t('sso.admin.scopes')}
            name="scopes"
            hint={t('sso.admin.scopesHint')}
            defaultValue={(provider?.scopes ?? ['openid', 'email', 'profile']).join(' ')}
          />
          <div className="grid gap-3">
            <CheckField
              id="sso-enabled"
              label={t('sso.admin.enabledLabel')}
              checked={enabled}
              onChange={setEnabled}
            />
            <CheckField
              id="sso-jit"
              label={t('sso.admin.jitLabel')}
              hint={t('sso.admin.jitHint')}
              checked={jit}
              onChange={setJit}
            />
            <CheckField
              id="sso-verified"
              label={t('sso.admin.requireVerified')}
              hint={t('sso.admin.requireVerifiedHint')}
              checked={verified}
              onChange={setVerified}
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="sso-default-role">{t('sso.admin.defaultRole')}</Label>
            <NativeSelect
              id="sso-default-role"
              name="defaultRole"
              defaultValue={provider?.defaultRole ?? ''}
            >
              <option value="">{t('sso.admin.noRole')}</option>
              {assignable.map((r) => (
                <option key={r.key} value={r.key}>
                  {r.name}
                </option>
              ))}
            </NativeSelect>
          </div>
          <div className="grid gap-4 sm:grid-cols-3">
            <Field
              label={t('sso.admin.emailClaim')}
              name="emailClaim"
              defaultValue={provider?.emailClaim ?? 'email'}
            />
            <Field
              label={t('sso.admin.nameClaim')}
              name="nameClaim"
              defaultValue={provider?.nameClaim ?? 'name'}
            />
            <Field
              label={t('sso.admin.groupsClaim')}
              name="groupsClaim"
              hint={t('sso.admin.groupsClaimHint')}
              defaultValue={provider?.groupsClaim ?? 'groups'}
            />
          </div>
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
                    {roleOptions.map((r) => (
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
                  setRows((rs) => [
                    ...rs,
                    { key: nextKey, group: '', role: roleOptions[0]?.key ?? 'viewer' },
                  ])
                  setNextKey((k) => k + 1)
                }}
              >
                <Plus aria-hidden="true" />
                {t('sso.admin.addMapping')}
              </Button>
            </div>
          </fieldset>
        </form>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t('sso.admin.cancel')}
          </Button>
          <Button type="submit" form="sso-provider-form" disabled={save.isPending}>
            {save.isPending ? t('sso.admin.working') : t('sso.admin.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function CheckField({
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
