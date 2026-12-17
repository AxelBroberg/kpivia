// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { useMutation, useQuery } from '@tanstack/react-query'
import { createFileRoute, Link, useNavigate } from '@tanstack/react-router'
import { FileText, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { myPermissionsQueryOptions } from '@/api/access'
import { createDocument, documentsQueryOptions } from '@/api/documents'
import { Field, FormError } from '@/components/auth/fields'
import { emptyDocument } from '@/components/document/model'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
import { Card, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Skeleton } from '@/components/ui/skeleton'
import { ensureSections } from '@/i18n/sections'
import { formText } from '@/lib/form'

export const Route = createFileRoute('/documents')({
  loader: () => ensureSections('documents'),
  component: DocumentsPage,
})

function DocumentsPage() {
  const { t } = useTranslation()
  const list = useQuery(documentsQueryOptions)
  const canCreate = useQuery(myPermissionsQueryOptions).data?.includes('content.create') === true
  const [creating, setCreating] = useState(false)

  return (
    <>
      <PageHeader
        title={t('documents.title')}
        description={t('documents.description')}
        actions={
          canCreate ? (
            <Button
              onClick={() => {
                setCreating(true)
              }}
            >
              <Plus aria-hidden="true" />
              {t('documents.create')}
            </Button>
          ) : undefined
        }
      />
      {list.isPending ? (
        <Skeleton className="h-40 w-full" />
      ) : list.isError ? (
        <p role="alert" className="text-sm text-destructive">
          {t('documents.loadError')}
        </p>
      ) : list.data.length === 0 ? (
        <EmptyState icon={FileText} title={t('documents.empty')}>
          {t('documents.emptyBody')}
        </EmptyState>
      ) : (
        <ul className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {list.data.map((r) => (
            <li key={r.id}>
              <Card className="relative transition-colors hover:bg-muted/40">
                <CardHeader>
                  <CardTitle>
                    <Link
                      to="/documents/$documentId"
                      params={{ documentId: r.id }}
                      className="after:absolute after:inset-0"
                    >
                      {r.name}
                    </Link>
                  </CardTitle>
                  <CardDescription>
                    {r.description ||
                      t('documents.updated', {
                        date: new Intl.DateTimeFormat(defaultLocale(), {
                          dateStyle: 'medium',
                        }).format(new Date(r.updatedAt)),
                      })}
                  </CardDescription>
                </CardHeader>
              </Card>
            </li>
          ))}
        </ul>
      )}
      {creating && (
        <CreateDocumentDialog
          onClose={() => {
            setCreating(false)
          }}
        />
      )}
    </>
  )
}

function CreateDocumentDialog({ onClose }: { onClose: () => void }) {
  const { t } = useTranslation()
  const navigate = useNavigate()
  const create = useMutation({
    mutationFn: (name: string) => createDocument(name, emptyDocument()),
    onSuccess: async (r) => {
      toast.success(t('documents.created'))
      onClose()
      await navigate({ to: '/documents/$documentId', params: { documentId: r.id } })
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
            const name = formText(new FormData(e.currentTarget), 'name').trim()
            create.mutate(name || t('documents.defaultName'))
          }}
        >
          <DialogHeader>
            <DialogTitle>{t('documents.createTitle')}</DialogTitle>
            <DialogDescription>{t('documents.description')}</DialogDescription>
          </DialogHeader>
          <Field
            label={t('documents.nameLabel')}
            name="name"
            maxLength={200}
            placeholder={t('documents.defaultName')}
          />
          <FormError error={create.error} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              {t('documents.cancel')}
            </Button>
            <Button type="submit" disabled={create.isPending}>
              {t('documents.create')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
