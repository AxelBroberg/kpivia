// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { LogIn, MoreHorizontal, Plus, X } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { rolesQueryOptions } from '@/api/access'
import { api, expectOk, unwrap } from '@/api/client'
import {
  type SamlCertificate,
  type SamlMetadataImportResult,
  type SamlProvider,
  type SamlProviderInput,
  samlProvidersQueryOptions,
} from '@/api/saml'
import { ssoSettingsQueryOptions } from '@/api/sso'
import { QueryError } from '@/components/admin/common'
import { CheckField, type MappingRow, MappingsFieldset } from '@/components/admin/sso-fields'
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
import { ensureSections } from '@/i18n/sections'

export const Route = createFileRoute('/admin_/saml')({
  loader: () => ensureSections('saml'),
  component: SamlPage,
})

const NAME_ID_FORMATS = ['unspecified', 'emailAddress', 'persistent'] as const

function SamlPage() {
  const { t } = useTranslation()
  const settings = useQuery(ssoSettingsQueryOptions)
  const providers = useQuery(samlProvidersQueryOptions)
  const [editing, setEditing] = useState<SamlProvider | 'new'>()
  const [deleting, setDeleting] = useState<SamlProvider>()

  return (
    <>
      <PageHeader
        title={t('saml.admin.title')}
        description={t('saml.admin.description')}
        actions={
          <Button
            onClick={() => {
              setEditing('new')
            }}
          >
            <Plus aria-hidden="true" />
            {t('saml.admin.add')}
          </Button>
        }
      />
      <div className="grid gap-6">
        {settings.isPending ? (
          <Skeleton className="h-40 w-full" />
        ) : settings.isError ? (
          <QueryError
            error={settings.error}
            icon={LogIn}
            title={t('saml.admin.title')}
            permission="settings.manage"
          />
        ) : (
          <ServiceProviderCard
            entityId={settings.data.samlEntityId}
            acsUrl={settings.data.samlAcsUrl}
            metadataUrl={settings.data.samlMetadataUrl}
          />
        )}
        {providers.isPending ? (
          <Skeleton className="h-48 w-full" />
        ) : providers.isError ? null : providers.data.length === 0 ? (
          <EmptyState icon={LogIn} title={t('saml.admin.empty')}>
            {t('saml.admin.emptyBody')}
          </EmptyState>
        ) : (
          <ProvidersTable providers={providers.data} onEdit={setEditing} onDelete={setDeleting} />
        )}
        <p className="text-sm text-muted-foreground">
          <Link to="/admin/sso" className="underline underline-offset-2">
            {t('saml.admin.policyLink')}
          </Link>
        </p>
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

function ServiceProviderCard({
  entityId,
  acsUrl,
  metadataUrl,
}: {
  entityId?: string
  acsUrl?: string
  metadataUrl?: string
}) {
  const { t } = useTranslation()
  return (
    <Card>
      <CardHeader>
        <CardTitle>
          <h2>{t('saml.admin.spTitle')}</h2>
        </CardTitle>
        <CardDescription>{t('saml.admin.spDescription')}</CardDescription>
      </CardHeader>
      <CardContent className="grid gap-4">
        {entityId && acsUrl && metadataUrl ? (
          <>
            <ReadOnly id="saml-entity-id" label={t('saml.admin.spEntityId')} value={entityId} />
            <ReadOnly id="saml-acs-url" label={t('saml.admin.acsUrl')} value={acsUrl} />
            <ReadOnly
              id="saml-metadata-url"
              label={t('saml.admin.metadataUrl')}
              value={metadataUrl}
              hint={t('saml.admin.metadataHint')}
            />
          </>
        ) : (
          <p role="status" className="rounded-md border bg-muted px-3 py-2 text-sm">
            {t('saml.admin.noPublicUrl')}
          </p>
        )}
      </CardContent>
    </Card>
  )
}

function ReadOnly({
  id,
  label,
  value,
  hint,
}: {
  id: string
  label: string
  value: string
  hint?: string
}) {
  return (
    <div className="grid gap-1">
      <Label htmlFor={id}>{label}</Label>
      <Input id={id} readOnly value={value} aria-describedby={hint ? `${id}-hint` : undefined} />
      {hint && (
        <p id={`${id}-hint`} className="text-xs text-muted-foreground">
          {hint}
        </p>
      )}
    </div>
  )
}

function soonestExpiry(certs: SamlCertificate[]): string | undefined {
  return certs.map((c) => c.notAfter).sort()[0]
}

function ProvidersTable({
  providers,
  onEdit,
  onDelete,
}: {
  providers: SamlProvider[]
  onEdit: (p: SamlProvider) => void
  onDelete: (p: SamlProvider) => void
}) {
  const { t } = useTranslation()
  const fmt = new Intl.DateTimeFormat(defaultLocale(), { dateStyle: 'medium' })
  return (
    <div className="rounded-xl border bg-card">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t('saml.admin.name')}</TableHead>
            <TableHead>{t('saml.admin.idpEntityId')}</TableHead>
            <TableHead>{t('saml.admin.certificates')}</TableHead>
            <TableHead>{t('saml.admin.status')}</TableHead>
            <TableHead className="w-12">
              <span className="sr-only">{t('saml.admin.actions', { name: '' })}</span>
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {providers.map((p) => {
            const expiry = soonestExpiry(p.certificates)
            return (
              <TableRow key={p.id}>
                <TableCell className="font-medium">{p.name}</TableCell>
                <TableCell className="max-w-xs truncate text-muted-foreground">
                  {p.idpEntityId}
                </TableCell>
                <TableCell className="text-muted-foreground">
                  {t('saml.admin.certSummary', {
                    count: p.certificates.length,
                    date: expiry ? fmt.format(new Date(expiry)) : '–',
                  })}
                </TableCell>
                <TableCell>
                  <div className="flex flex-wrap gap-1.5">
                    <Badge variant={p.enabled ? 'default' : 'secondary'}>
                      {p.enabled ? t('saml.admin.enabled') : t('saml.admin.disabled')}
                    </Badge>
                    {p.jitProvisioning && <Badge variant="outline">{t('saml.admin.jit')}</Badge>}
                  </div>
                </TableCell>
                <TableCell>
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button
                        variant="ghost"
                        size="icon-sm"
                        aria-label={t('saml.admin.actions', { name: p.name })}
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
                        {t('saml.admin.edit')}
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                      <DropdownMenuItem
                        variant="destructive"
                        onSelect={() => {
                          onDelete(p)
                        }}
                      >
                        {t('saml.admin.delete')}
                      </DropdownMenuItem>
                    </DropdownMenuContent>
                  </DropdownMenu>
                </TableCell>
              </TableRow>
            )
          })}
        </TableBody>
      </Table>
    </div>
  )
}

function DeleteDialog({ provider, onClose }: { provider: SamlProvider; onClose: () => void }) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const remove = useMutation({
    mutationFn: async () => {
      expectOk(
        await api.DELETE('/api/v1/settings/saml/providers/{providerId}', {
          params: { path: { providerId: provider.id } },
        }),
      )
    },
    onSuccess: async () => {
      toast.success(t('saml.admin.deleted', { name: provider.name }))
      onClose()
      await queryClient.invalidateQueries({ queryKey: ['settings'] })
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
          <DialogTitle>{t('saml.admin.deleteTitle', { name: provider.name })}</DialogTitle>
          <DialogDescription>{t('saml.admin.deleteBody')}</DialogDescription>
        </DialogHeader>
        <FormError error={remove.error} />
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t('saml.admin.cancel')}
          </Button>
          <Button
            variant="destructive"
            disabled={remove.isPending}
            onClick={() => {
              remove.mutate()
            }}
          >
            {remove.isPending ? t('saml.admin.working') : t('saml.admin.delete')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

/** A signing certificate in the form: stored ones carry details, new ones only their PEM. */
interface CertRow {
  pem: string
  subject?: string
  fingerprint?: string
  notAfter?: string
}

const fromCertificate = (c: SamlCertificate): CertRow => c

/** Splits pasted text into PEM blocks, or returns it as one bare base64 certificate. */
function splitCertificates(text: string): string[] {
  const blocks = text.match(/-----BEGIN CERTIFICATE-----[\s\S]*?-----END CERTIFICATE-----/g)
  if (blocks) return blocks
  const bare = text.trim()
  return bare ? [bare] : []
}

function ProviderDialog({ provider, onClose }: { provider?: SamlProvider; onClose: () => void }) {
  const { t } = useTranslation()
  const fmt = new Intl.DateTimeFormat(defaultLocale(), { dateStyle: 'medium' })
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const roles = useQuery(rolesQueryOptions)
  const [entityId, setEntityId] = useState(provider?.idpEntityId ?? '')
  const [ssoUrl, setSsoUrl] = useState(provider?.ssoUrl ?? '')
  const [metadataUrl, setMetadataUrl] = useState(provider?.metadataUrl ?? '')
  const [metadataXml, setMetadataXml] = useState('')
  const [nameIdFormat, setNameIdFormat] = useState<(typeof NAME_ID_FORMATS)[number]>(
    provider?.nameIdFormat ?? 'unspecified',
  )
  const [certs, setCerts] = useState<CertRow[]>((provider?.certificates ?? []).map(fromCertificate))
  const [pasted, setPasted] = useState('')
  const [enabled, setEnabled] = useState(provider?.enabled ?? true)
  const [jit, setJit] = useState(provider?.jitProvisioning ?? false)
  const [trustEmail, setTrustEmail] = useState(provider?.trustEmail ?? false)
  const [trustMfa, setTrustMfa] = useState(provider?.trustIdpMfa ?? false)
  const [privLink, setPrivLink] = useState(provider?.allowPrivilegedLinking ?? false)
  const [rows, setRows] = useState<MappingRow[]>(
    (provider?.groupRoleMappings ?? []).map((m, i) => ({ key: i, ...m })),
  )
  const [imported, setImported] = useState<SamlMetadataImportResult>()

  const importMetadata = useMutation({
    mutationFn: async (source: { metadataUrl: string } | { metadataXml: string }) =>
      unwrap(await api.POST('/api/v1/settings/saml/metadata/import', { body: source })),
    onSuccess: (result) => {
      setImported(result)
      if (!result.ok) return
      if (result.idpEntityId) setEntityId(result.idpEntityId)
      if (result.ssoUrl) setSsoUrl(result.ssoUrl)
      if (result.nameIdFormat) setNameIdFormat(result.nameIdFormat)
      // Certificates are added, never replaced: during a rotation the old one
      // stays until it is removed by hand.
      setCerts((current) => {
        const known = new Set(current.map((c) => c.fingerprint ?? c.pem))
        const added = (result.certificates ?? []).filter((c) => !known.has(c.fingerprint))
        return [...current, ...added.map(fromCertificate)]
      })
    },
  })

  const save = useMutation({
    mutationFn: async (body: SamlProviderInput) =>
      provider
        ? unwrap(
            await api.PUT('/api/v1/settings/saml/providers/{providerId}', {
              params: { path: { providerId: provider.id } },
              body,
            }),
          )
        : unwrap(await api.POST('/api/v1/settings/saml/providers', { body })),
    onSuccess: async (saved) => {
      toast.success(t(provider ? 'saml.admin.saved' : 'saml.admin.created', { name: saved.name }))
      onClose()
      await queryClient.invalidateQueries({ queryKey: ['settings'] })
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
      <DialogContent className="max-h-[90dvh] overflow-y-auto sm:max-w-2xl">
        <DialogHeader>
          <DialogTitle>
            {provider
              ? t('saml.admin.editTitle', { name: provider.name })
              : t('saml.admin.createTitle')}
          </DialogTitle>
          <DialogDescription>{t('saml.admin.formDescription')}</DialogDescription>
        </DialogHeader>
        <form
          id="saml-provider-form"
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            const form = new FormData(e.currentTarget)
            save.mutate({
              name: formText(form, 'name'),
              idpEntityId: entityId,
              ssoUrl,
              metadataUrl,
              certificates: certs.map((c) => c.pem),
              nameIdFormat,
              subjectAttribute: formText(form, 'subjectAttribute'),
              emailAttribute: formText(form, 'emailAttribute'),
              nameAttribute: formText(form, 'nameAttribute'),
              groupsAttribute: formText(form, 'groupsAttribute'),
              enabled,
              jitProvisioning: jit,
              trustEmail,
              trustIdpMfa: trustMfa,
              allowPrivilegedLinking: privLink,
              defaultRole: formText(form, 'defaultRole'),
              groupRoleMappings: rows
                .filter((r) => r.group.trim() !== '' && r.role !== '')
                .map((r) => ({ group: r.group.trim(), role: r.role })),
            })
          }}
        >
          <FormError error={save.error} />
          <Field
            label={t('saml.admin.name')}
            name="name"
            required
            maxLength={100}
            defaultValue={provider?.name}
          />

          <fieldset className="grid gap-3 rounded-md border p-3">
            <legend className="px-1 text-sm font-medium">{t('saml.admin.importTitle')}</legend>
            <p className="text-xs text-muted-foreground">{t('saml.admin.importHint')}</p>
            <div className="grid gap-2">
              <Field
                label={t('saml.admin.metadataUrlInput')}
                name="metadataUrl"
                type="url"
                value={metadataUrl}
                onChange={(e) => {
                  setMetadataUrl(e.target.value)
                }}
              />
              <div>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={importMetadata.isPending || metadataUrl.trim() === ''}
                  onClick={() => {
                    importMetadata.mutate({ metadataUrl: metadataUrl.trim() })
                  }}
                >
                  {importMetadata.isPending ? t('saml.admin.importing') : t('saml.admin.importUrl')}
                </Button>
              </div>
            </div>
            <div className="grid gap-2">
              <Label htmlFor="saml-metadata-xml">{t('saml.admin.metadataXml')}</Label>
              <textarea
                id="saml-metadata-xml"
                rows={3}
                value={metadataXml}
                spellCheck={false}
                onChange={(e) => {
                  setMetadataXml(e.target.value)
                }}
                className="min-w-0 rounded-md border border-input bg-transparent px-3 py-2 font-mono text-xs shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 dark:bg-input/30"
              />
              <div>
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  disabled={importMetadata.isPending || metadataXml.trim() === ''}
                  onClick={() => {
                    importMetadata.mutate({ metadataXml })
                  }}
                >
                  {t('saml.admin.importXml')}
                </Button>
              </div>
            </div>
            <div role="status" className="text-sm">
              {imported && (
                <span className={imported.ok ? 'text-foreground' : 'text-destructive'}>
                  {t(`saml.admin.import_${imported.code}`)}
                </span>
              )}
              {importMetadata.isError && (
                <span className="text-destructive">{errorMessage(importMetadata.error)}</span>
              )}
            </div>
          </fieldset>

          <Field
            label={t('saml.admin.idpEntityId')}
            name="idpEntityId"
            required
            maxLength={1024}
            hint={t('saml.admin.idpEntityIdHint')}
            value={entityId}
            onChange={(e) => {
              setEntityId(e.target.value)
            }}
          />
          <Field
            label={t('saml.admin.ssoUrl')}
            name="ssoUrl"
            type="url"
            required
            maxLength={2048}
            hint={t('saml.admin.ssoUrlHint')}
            value={ssoUrl}
            onChange={(e) => {
              setSsoUrl(e.target.value)
            }}
          />

          <fieldset className="grid gap-2">
            <legend className="text-sm font-medium">{t('saml.admin.certificates')}</legend>
            <p className="text-xs text-muted-foreground">{t('saml.admin.certificatesHint')}</p>
            {certs.length === 0 && (
              <p className="text-sm text-muted-foreground">{t('saml.admin.noCertificates')}</p>
            )}
            <ul className="grid gap-2">
              {certs.map((c) => (
                <li
                  key={c.fingerprint ?? c.pem}
                  className="flex items-start justify-between gap-2 rounded-md border p-2 text-xs"
                >
                  <div className="grid min-w-0 gap-0.5">
                    <span className="truncate font-medium">
                      {c.subject ?? t('saml.admin.certNew')}
                    </span>
                    {c.fingerprint && (
                      <span className="font-mono break-all text-muted-foreground">
                        SHA-256 {c.fingerprint}
                      </span>
                    )}
                    {c.notAfter && (
                      <span className="text-muted-foreground">
                        {t('saml.admin.certExpires', { date: fmt.format(new Date(c.notAfter)) })}
                      </span>
                    )}
                  </div>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t('saml.admin.removeCertificate', {
                      name: c.subject ?? t('saml.admin.certNew'),
                    })}
                    onClick={() => {
                      setCerts((cs) => cs.filter((x) => x !== c))
                    }}
                  >
                    <X aria-hidden="true" />
                  </Button>
                </li>
              ))}
            </ul>
            <Label htmlFor="saml-cert-paste">{t('saml.admin.addCertificate')}</Label>
            <textarea
              id="saml-cert-paste"
              rows={3}
              value={pasted}
              spellCheck={false}
              placeholder="-----BEGIN CERTIFICATE-----"
              onChange={(e) => {
                setPasted(e.target.value)
              }}
              className="min-w-0 rounded-md border border-input bg-transparent px-3 py-2 font-mono text-xs shadow-xs outline-none focus-visible:border-ring focus-visible:ring-[3px] focus-visible:ring-ring/50 dark:bg-input/30"
            />
            <div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={splitCertificates(pasted).length === 0}
                onClick={() => {
                  setCerts((cs) => [...cs, ...splitCertificates(pasted).map((pem) => ({ pem }))])
                  setPasted('')
                }}
              >
                <Plus aria-hidden="true" />
                {t('saml.admin.addCertificateButton')}
              </Button>
            </div>
          </fieldset>

          <div className="grid gap-2">
            <Label htmlFor="saml-name-id">{t('saml.admin.nameIdFormat')}</Label>
            <NativeSelect
              id="saml-name-id"
              value={nameIdFormat}
              aria-describedby="saml-name-id-hint"
              onChange={(e) => {
                setNameIdFormat(e.target.value as (typeof NAME_ID_FORMATS)[number])
              }}
            >
              {NAME_ID_FORMATS.map((f) => (
                <option key={f} value={f}>
                  {t(`saml.admin.nameId_${f}`)}
                </option>
              ))}
            </NativeSelect>
            <p id="saml-name-id-hint" className="text-xs text-muted-foreground">
              {t('saml.admin.nameIdHint')}
            </p>
          </div>

          <div className="grid gap-3">
            <CheckField
              id="saml-enabled"
              label={t('saml.admin.enabledLabel')}
              checked={enabled}
              onChange={setEnabled}
            />
            <CheckField
              id="saml-jit"
              label={t('saml.admin.jitLabel')}
              hint={t('saml.admin.jitHint')}
              checked={jit}
              onChange={setJit}
            />
            <CheckField
              id="saml-trust-email"
              label={t('saml.admin.trustEmail')}
              hint={t('saml.admin.trustEmailHint')}
              checked={trustEmail}
              onChange={setTrustEmail}
            />
            <CheckField
              id="saml-trust-mfa"
              label={t('saml.admin.trustMfa')}
              hint={t('saml.admin.trustMfaHint')}
              checked={trustMfa}
              onChange={setTrustMfa}
            />
            <CheckField
              id="saml-priv-link"
              label={t('saml.admin.allowPrivilegedLinking')}
              hint={t('saml.admin.allowPrivilegedLinkingHint')}
              checked={privLink}
              onChange={setPrivLink}
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="saml-default-role">{t('saml.admin.defaultRole')}</Label>
            <NativeSelect
              id="saml-default-role"
              name="defaultRole"
              defaultValue={provider?.defaultRole ?? ''}
            >
              <option value="">{t('saml.admin.noRole')}</option>
              {assignable.map((r) => (
                <option key={r.key} value={r.key}>
                  {r.name}
                </option>
              ))}
            </NativeSelect>
          </div>
          <p className="text-xs text-muted-foreground">{t('saml.admin.attributesHint')}</p>
          <div className="grid gap-4 sm:grid-cols-2">
            <Field
              label={t('saml.admin.emailAttribute')}
              name="emailAttribute"
              maxLength={256}
              defaultValue={provider?.emailAttribute}
            />
            <Field
              label={t('saml.admin.nameAttribute')}
              name="nameAttribute"
              maxLength={256}
              defaultValue={provider?.nameAttribute}
            />
            <Field
              label={t('saml.admin.groupsAttribute')}
              name="groupsAttribute"
              maxLength={256}
              defaultValue={provider?.groupsAttribute}
            />
            <Field
              label={t('saml.admin.subjectAttribute')}
              name="subjectAttribute"
              maxLength={256}
              hint={t('saml.admin.subjectAttributeHint')}
              defaultValue={provider?.subjectAttribute}
            />
          </div>
          <MappingsFieldset rows={rows} setRows={setRows} roles={roleOptions} />
        </form>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t('saml.admin.cancel')}
          </Button>
          <Button type="submit" form="saml-provider-form" disabled={save.isPending}>
            {save.isPending ? t('saml.admin.working') : t('saml.admin.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
