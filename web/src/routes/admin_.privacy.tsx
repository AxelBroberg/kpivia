// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Download, FileText, UserRoundX } from 'lucide-react'
import { useId, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { type User, usersQueryOptions } from '@/api/auth'
import { api, unwrap } from '@/api/client'
import {
  personalDataExportUrl,
  type PrivacyCategory,
  privacyInventoryQueryOptions,
  privacyTemplateUrl,
} from '@/api/privacy'
import { QueryError } from '@/components/admin/common'
import { Field, FormError } from '@/components/auth/fields'
import { PageHeader } from '@/components/shell/page'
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
import { ensureSections } from '@/i18n/sections'

export const Route = createFileRoute('/admin_/privacy')({
  loader: () => ensureSections('privacy'),
  component: PrivacyPage,
})

function PrivacyPage() {
  const { t } = useTranslation()
  const inventory = useQuery(privacyInventoryQueryOptions)
  return (
    <>
      <PageHeader title={t('privacy.title')} description={t('privacy.description')} />
      {inventory.isPending ? (
        <Skeleton className="h-96 w-full" />
      ) : inventory.isError ? (
        <QueryError
          error={inventory.error}
          icon={UserRoundX}
          title={t('privacy.title')}
          permission="privacy.manage"
        />
      ) : (
        <div className="grid gap-8">
          <PeopleCard />
          <section aria-labelledby="inventory-h" className="grid gap-4">
            <div>
              <h2 id="inventory-h" className="text-lg font-semibold">
                {t('privacy.inventory.title')}
              </h2>
              <p className="max-w-prose text-sm text-muted-foreground">
                {t('privacy.inventory.description')}
              </p>
            </div>
            <ul className="grid gap-4 lg:grid-cols-2">
              {inventory.data.categories.map((c) => (
                <li key={c.key}>
                  <CategoryCard category={c} />
                </li>
              ))}
            </ul>
          </section>
          <RetentionCard retention={inventory.data.retention} />
          <DocumentsCard />
        </div>
      )}
    </>
  )
}

function CategoryCard({ category: c }: { category: PrivacyCategory }) {
  const { t, i18n } = useTranslation()
  return (
    <Card className="h-full">
      <CardHeader>
        <CardTitle className="flex flex-wrap items-center justify-between gap-2">
          {c.name}
          <Badge variant={c.export ? 'success' : 'outline'}>
            {c.export ? t('privacy.inventory.inExport') : t('privacy.inventory.notInExport')}
          </Badge>
        </CardTitle>
        <CardDescription>{c.subjects}</CardDescription>
      </CardHeader>
      <CardContent>
        <dl className="grid gap-2 text-sm">
          <Item label={t('privacy.inventory.data')}>{c.fields.join(', ')}</Item>
          <Item label={t('privacy.inventory.purpose')}>{c.purpose}</Item>
          <Item label={t('privacy.inventory.legalBasis')}>{c.legalBasis}</Item>
          <Item label={t('privacy.inventory.retention')}>{c.retention}</Item>
          <Item label={t('privacy.inventory.erasure')}>{c.erasure}</Item>
          {c.records >= 0 && (
            <Item label={t('privacy.inventory.records')}>
              {new Intl.NumberFormat(i18n.language).format(c.records)}
            </Item>
          )}
        </dl>
      </CardContent>
    </Card>
  )
}

function Item({ label, children }: { label: string; children: React.ReactNode }) {
  return (
    <div>
      <dt className="text-xs font-medium text-muted-foreground">{label}</dt>
      <dd>{children}</dd>
    </div>
  )
}

function RetentionCard({
  retention,
}: {
  retention: { name: string; value: string; setting: string }[]
}) {
  const { t } = useTranslation()
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('privacy.retention.title')}</CardTitle>
        <CardDescription>{t('privacy.retention.description')}</CardDescription>
      </CardHeader>
      <CardContent>
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t('privacy.retention.name')}</TableHead>
              <TableHead>{t('privacy.retention.value')}</TableHead>
              <TableHead>{t('privacy.retention.variable')}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {retention.map((r) => (
              <TableRow key={r.setting}>
                <TableCell>{r.name}</TableCell>
                <TableCell>{r.value}</TableCell>
                <TableCell>
                  <code className="text-xs">{r.setting}</code>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </CardContent>
    </Card>
  )
}

function DocumentsCard() {
  const { t } = useTranslation()
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('privacy.documents.title')}</CardTitle>
        <CardDescription>{t('privacy.documents.description')}</CardDescription>
      </CardHeader>
      <CardContent className="flex flex-wrap gap-2">
        {(['ropa', 'dpia'] as const).map((kind) => (
          <Button key={kind} variant="outline" asChild>
            <a href={privacyTemplateUrl(kind)} download={`${kind}.md`}>
              <FileText aria-hidden="true" />
              {t(`privacy.documents.${kind}`)}
            </a>
          </Button>
        ))}
      </CardContent>
    </Card>
  )
}

function PeopleCard() {
  const { t } = useTranslation()
  const id = useId()
  const users = useQuery(usersQueryOptions)
  const [selected, setSelected] = useState('')
  const [erasing, setErasing] = useState<User | undefined>()
  const person = users.data?.find((u) => u.id === selected)
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t('privacy.people.title')}</CardTitle>
        <CardDescription>{t('privacy.people.description')}</CardDescription>
      </CardHeader>
      <CardContent className="flex flex-wrap items-end gap-3">
        {users.isPending ? (
          <Skeleton className="h-9 w-64" />
        ) : users.isError || users.data.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('privacy.people.unavailable')}</p>
        ) : (
          <>
            <div className="grid gap-1">
              <Label htmlFor={id}>{t('privacy.people.person')}</Label>
              <NativeSelect
                id={id}
                value={selected}
                onChange={(e) => {
                  setSelected(e.target.value)
                }}
              >
                <option value="">{t('privacy.people.choose')}</option>
                {users.data.map((u) => (
                  <option key={u.id} value={u.id}>
                    {u.displayName} ({u.email})
                  </option>
                ))}
              </NativeSelect>
            </div>
            {person ? (
              <Button variant="outline" asChild>
                <a href={personalDataExportUrl(person.id)} download>
                  <Download aria-hidden="true" />
                  {t('privacy.people.export')}
                </a>
              </Button>
            ) : (
              <Button variant="outline" disabled>
                <Download aria-hidden="true" />
                {t('privacy.people.export')}
              </Button>
            )}
            <Button
              variant="destructive"
              disabled={!person}
              onClick={() => {
                setErasing(person)
              }}
            >
              <UserRoundX aria-hidden="true" />
              {t('privacy.people.erase')}
            </Button>
          </>
        )}
      </CardContent>
      {erasing && (
        <EraseDialog
          key={erasing.id}
          user={erasing}
          onClose={() => {
            setErasing(undefined)
          }}
          onErased={() => {
            setSelected('')
          }}
        />
      )}
    </Card>
  )
}

function EraseDialog({
  user,
  onClose,
  onErased,
}: {
  user: User
  onClose: () => void
  onErased: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const [confirm, setConfirm] = useState('')
  const erase = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.POST('/api/v1/users/{userId}/erasure', {
          params: { path: { userId: user.id } },
          body: { confirmEmail: confirm },
        }),
      ),
    onSuccess: async (res) => {
      toast.success(
        t('privacy.erase.done', {
          events: res.auditEventsPseudonymised,
          queries: res.queriesDeleted,
        }),
      )
      onErased()
      onClose()
      await queryClient.invalidateQueries({ queryKey: usersQueryOptions.queryKey })
      await queryClient.invalidateQueries({ queryKey: ['privacy'] })
    },
  })
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent>
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            erase.mutate()
          }}
        >
          <DialogHeader>
            <DialogTitle>{t('privacy.erase.title', { name: user.displayName })}</DialogTitle>
            <DialogDescription>{t('privacy.erase.description')}</DialogDescription>
          </DialogHeader>
          <Field
            label={t('privacy.erase.confirm', { email: user.email })}
            value={confirm}
            autoComplete="off"
            onChange={(e) => {
              setConfirm(e.target.value)
            }}
          />
          <FormError error={erase.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              {t('privacy.erase.cancel')}
            </Button>
            <Button
              type="submit"
              variant="destructive"
              disabled={
                erase.isPending || confirm.trim().toLowerCase() !== user.email.toLowerCase()
              }
            >
              {erase.isPending ? t('privacy.erase.working') : t('privacy.erase.submit')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
