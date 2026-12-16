// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { defaultLocale } from '@/viz/i18n'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, Link } from '@tanstack/react-router'
import { FileQuestion, Folder, Library, MoreHorizontal, Plus } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, unwrap } from '@/api/client'
import { type Collection, collectionsQueryOptions, contentQueryOptions } from '@/api/content'
import { Field, FormError } from '@/components/auth/fields'
import { useErrorMessage } from '@/components/auth/hooks'
import { QueryError } from '@/components/admin/common'
import { EmptyState, PageHeader } from '@/components/shell/page'
import { Button } from '@/components/ui/button'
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
import { Skeleton } from '@/components/ui/skeleton'
import { formText } from '@/lib/form'

interface CollectionsSearch {
  /** The open collection; the root when absent. */
  c?: string
}

export const Route = createFileRoute('/collections')({
  validateSearch: (search: Record<string, unknown>): CollectionsSearch =>
    typeof search.c === 'string' && search.c !== '' ? { c: search.c } : {},
  component: CollectionsPage,
})

function CollectionsPage() {
  const { t } = useTranslation()
  const { c: openId } = Route.useSearch()
  const collections = useQuery(collectionsQueryOptions)
  const items = useQuery(contentQueryOptions(openId))
  const [editing, setEditing] = useState<Collection | 'new'>()

  const all = collections.data ?? []
  const open = all.find((c) => c.id === openId)
  const known = new Set(all.map((c) => c.id))
  // Collections whose parent you cannot see are listed at the top.
  const children = all.filter((c) =>
    openId ? c.parentId === openId : c.parentId === null || !known.has(c.parentId),
  )
  const trail: Collection[] = []
  for (let c: Collection | undefined = open; c;) {
    trail.unshift(c)
    const parentId: string | null = c.parentId
    c = parentId ? all.find((p) => p.id === parentId) : undefined
  }

  const openDescription = open?.description ?? ''

  return (
    <>
      <PageHeader
        title={open?.name ?? t('pages.collections.title')}
        description={openDescription === '' ? t('pages.collections.description') : openDescription}
        actions={
          <Button
            onClick={() => {
              setEditing('new')
            }}
          >
            <Plus aria-hidden="true" />
            {t('content.newCollection')}
          </Button>
        }
      />
      <nav
        aria-label={t('content.breadcrumbs')}
        className="-mt-4 mb-6 text-sm text-muted-foreground"
      >
        <ol className="flex flex-wrap items-center gap-1.5">
          <li>
            <Link
              to="/collections"
              className="hover:text-foreground hover:underline pointer-coarse:inline-flex pointer-coarse:min-h-11 pointer-coarse:items-center"
            >
              {t('content.root')}
            </Link>
          </li>
          {trail.map((c, i) => (
            <li key={c.id} className="flex items-center gap-1.5">
              <span aria-hidden="true">/</span>
              {i === trail.length - 1 ? (
                <span aria-current="page" className="text-foreground">
                  {c.name}
                </span>
              ) : (
                <Link
                  to="/collections"
                  search={{ c: c.id }}
                  className="hover:text-foreground hover:underline pointer-coarse:inline-flex pointer-coarse:min-h-11 pointer-coarse:items-center"
                >
                  {c.name}
                </Link>
              )}
            </li>
          ))}
        </ol>
      </nav>
      {collections.isPending || items.isPending ? (
        <Skeleton className="h-64 w-full" />
      ) : collections.isError || items.isError ? (
        <QueryError
          error={collections.error ?? items.error}
          icon={Library}
          title={t('pages.collections.title')}
          permission="content.read"
        />
      ) : children.length === 0 && items.data.length === 0 ? (
        <EmptyState icon={Library} title={t('content.emptyTitle')}>
          {t('content.emptyBody')}
        </EmptyState>
      ) : (
        <div className="grid gap-8">
          {children.length > 0 && (
            <section aria-labelledby="subcollections">
              <h2 id="subcollections" className="mb-3 text-sm font-medium text-muted-foreground">
                {t('content.subcollections')}
              </h2>
              <ul className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3">
                {children.map((c) => (
                  <CollectionCard key={c.id} collection={c} onRename={setEditing} />
                ))}
              </ul>
            </section>
          )}
          {items.data.length > 0 && (
            <section aria-labelledby="questions">
              <h2 id="questions" className="mb-3 text-sm font-medium text-muted-foreground">
                {t('content.questions')}
              </h2>
              <ul className="divide-y rounded-xl border bg-card">
                {items.data.map((item) => (
                  <li key={item.id}>
                    <Link
                      to="/questions/$questionId"
                      params={{ questionId: item.id }}
                      className="flex items-center gap-3 px-4 py-3 hover:bg-accent/50"
                    >
                      <FileQuestion aria-hidden="true" className="size-4 shrink-0 text-brand" />
                      <span className="min-w-0 flex-1">
                        <span className="block truncate font-medium">{item.name}</span>
                        {item.description && (
                          <span className="block truncate text-xs text-muted-foreground">
                            {item.description}
                          </span>
                        )}
                      </span>
                      <span className="shrink-0 text-xs text-muted-foreground">
                        {t('content.questionMeta', {
                          version: item.version,
                          date: new Date(item.updatedAt).toLocaleDateString(defaultLocale()),
                        })}
                      </span>
                    </Link>
                  </li>
                ))}
              </ul>
            </section>
          )}
        </div>
      )}
      {editing && (
        <CollectionDialog
          collection={editing === 'new' ? undefined : editing}
          parentId={openId}
          onClose={() => {
            setEditing(undefined)
          }}
        />
      )}
    </>
  )
}

function CollectionCard({
  collection,
  onRename,
}: {
  collection: Collection
  onRename: (c: Collection) => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const remove = useMutation({
    mutationFn: async () => {
      const result = await api.DELETE('/api/v1/collections/{collectionId}', {
        params: { path: { collectionId: collection.id } },
      })
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: async () => {
      toast.success(t('content.collectionDeleted', { name: collection.name }))
      await queryClient.invalidateQueries({ queryKey: ['content'] })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })
  return (
    <li className="flex items-center gap-1 rounded-xl border bg-card pr-2 hover:bg-accent/50">
      <Link
        to="/collections"
        search={{ c: collection.id }}
        className="flex min-w-0 flex-1 items-center gap-3 px-4 py-3"
      >
        <Folder aria-hidden="true" className="size-4 shrink-0 text-brand" />
        <span className="truncate font-medium">{collection.name}</span>
      </Link>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button
            variant="ghost"
            size="icon-sm"
            aria-label={t('content.actions', { name: collection.name })}
          >
            <MoreHorizontal aria-hidden="true" />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem
            onSelect={() => {
              onRename(collection)
            }}
          >
            {t('content.rename')}
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem
            variant="destructive"
            onSelect={() => {
              remove.mutate()
            }}
          >
            {t('content.delete')}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
    </li>
  )
}

function CollectionDialog({
  collection,
  parentId,
  onClose,
}: {
  collection?: Collection
  parentId?: string
  onClose: () => void
}) {
  const { t } = useTranslation()
  const queryClient = useQueryClient()
  const save = useMutation({
    mutationFn: async (body: { name: string; description: string }) =>
      collection
        ? unwrap(
            await api.PUT('/api/v1/collections/{collectionId}', {
              params: { path: { collectionId: collection.id } },
              body: { ...body, parentId: collection.parentId },
            }),
          )
        : unwrap(
            await api.POST('/api/v1/collections', {
              body: { ...body, parentId: parentId ?? null },
            }),
          ),
    onSuccess: async (saved) => {
      toast.success(
        t(collection ? 'content.collectionSaved' : 'content.collectionCreated', {
          name: saved.name,
        }),
      )
      onClose()
      await queryClient.invalidateQueries({ queryKey: ['content'] })
    },
  })
  const title = t(collection ? 'content.editCollection' : 'content.newCollection')
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{title}</DialogTitle>
          <DialogDescription>{t('pages.collections.description')}</DialogDescription>
        </DialogHeader>
        <form
          id="collection-form"
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            const form = new FormData(e.currentTarget)
            save.mutate({
              name: formText(form, 'name'),
              description: formText(form, 'description'),
            })
          }}
        >
          <FormError error={save.error} />
          <Field
            label={t('content.collectionName')}
            name="name"
            required
            maxLength={200}
            defaultValue={collection?.name}
          />
          <Field
            label={t('content.collectionDescription')}
            name="description"
            maxLength={2000}
            defaultValue={collection?.description}
          />
        </form>
        <DialogFooter>
          <Button variant="outline" onClick={onClose}>
            {t('content.cancel')}
          </Button>
          <Button type="submit" form="collection-form" disabled={save.isPending}>
            {save.isPending ? t('content.working') : t('content.save')}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
