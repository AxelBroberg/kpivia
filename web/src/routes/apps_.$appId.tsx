// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute } from '@tanstack/react-router'
import { Pencil } from 'lucide-react'
import { useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, unwrap } from '@/api/client'
import { dataAppOptions, dataAppViewerOptions, visibleTo } from '@/api/apps'
import { useErrorMessage } from '@/components/auth/hooks'
import { WebhooksDialog } from '@/components/apps/webhooks-dialog'
import { RequestsPanel } from '@/components/apps/requests-panel'
import { DashboardCanvas } from '@/components/dashboard/canvas'
import type { DashboardCard } from '@/components/dashboard/model'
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
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { AppWindow } from 'lucide-react'

export const Route = createFileRoute('/apps_/$appId')({
  component: AppPage,
})

const NO_OP = () => undefined

function AppPage() {
  const { appId } = Route.useParams()
  const { t } = useTranslation()
  const app = useQuery(dataAppOptions(appId))
  const viewer = useQuery(dataAppViewerOptions(appId))
  const [editing, setEditing] = useState(false)
  const [hooks, setHooks] = useState(false)
  const [page, setPage] = useState<string>()

  if (app.isPending || viewer.isPending) return <Skeleton className="h-64 w-full" />
  if (app.isError || viewer.isError) {
    return (
      <p role="alert" className="text-sm text-destructive">
        {t('apps.loadError')}
      </p>
    )
  }
  const def = app.data.definition
  const roles = viewer.data
  const pages = def.pages.filter((p) => visibleTo(p.visibleTo, roles))
  const active = pages.find((p) => p.id === page)?.id ?? pages[0]?.id

  return (
    <>
      <PageHeader
        title={app.data.name}
        description={app.data.description || undefined}
        actions={
          <div className="flex gap-2">
            {(def.webhooks?.length ?? 0) > 0 && (
              <Button
                variant="outline"
                onClick={() => {
                  setHooks(true)
                }}
              >
                {t('apps.webhooks')}
              </Button>
            )}
            <Button
              variant="outline"
              onClick={() => {
                setEditing(true)
              }}
            >
              <Pencil aria-hidden="true" />
              {t('apps.editDefinition')}
            </Button>
          </div>
        }
      />
      {pages.length === 0 || active === undefined ? (
        <EmptyState icon={AppWindow} title={t('apps.noPages')}>
          {t('apps.noPagesBody')}
        </EmptyState>
      ) : (
        <Tabs value={active} onValueChange={setPage} className="gap-0">
          <TabsList aria-label={t('apps.pages')}>
            {pages.map((p) => (
              <TabsTrigger key={p.id} value={p.id}>
                {p.name}
              </TabsTrigger>
            ))}
          </TabsList>
          {pages.map((p) => (
            <TabsContent key={p.id} value={p.id}>
              <DashboardCanvas
                cards={(def.cards ?? [])
                  .filter((c) => c.tab === p.id && visibleTo(c.visibleTo, roles))
                  .map((c) => c as DashboardCard)}
                filters={[]}
                values={{}}
                editable={false}
                custom={(card) =>
                  (card.type as string) === 'requests' ? (
                    <RequestsPanel appId={appId} definition={def} roles={roles} />
                  ) : null
                }
                onLayout={NO_OP}
                onDuplicate={NO_OP}
                onRemove={NO_OP}
                onEditText={NO_OP}
              />
            </TabsContent>
          ))}
        </Tabs>
      )}
      {hooks && (
        <WebhooksDialog
          appId={appId}
          onClose={() => {
            setHooks(false)
          }}
        />
      )}
      {editing && (
        <DefinitionDialog
          appId={appId}
          name={app.data.name}
          version={app.data.version}
          json={JSON.stringify(def, null, 2)}
          onClose={() => {
            setEditing(false)
          }}
        />
      )}
    </>
  )
}

/** Edits the stored definition as JSON; the server validates it and the app's grants decide who may save. */
function DefinitionDialog({
  appId,
  name,
  version,
  json,
  onClose,
}: {
  appId: string
  name: string
  version: number
  json: string
  onClose: () => void
}) {
  const { t } = useTranslation()
  const message = useErrorMessage()
  const qc = useQueryClient()
  const [text, setText] = useState(json)
  const [parseError, setParseError] = useState(false)
  const save = useMutation({
    mutationFn: async (definition: unknown) =>
      unwrap(
        await api.PUT('/api/v1/data-apps/{appId}', {
          params: { path: { appId } },
          // The server validates the structure; the editor only checks the JSON syntax.
          body: { version, name, definition: definition as never },
        }),
      ),
    onSuccess: async () => {
      toast.success(t('apps.saved'))
      await qc.invalidateQueries({ queryKey: ['data-app', appId] })
      onClose()
    },
  })
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent className="sm:max-w-2xl">
        <form
          className="grid gap-4"
          onSubmit={(e) => {
            e.preventDefault()
            try {
              setParseError(false)
              save.mutate(JSON.parse(text))
            } catch {
              setParseError(true)
            }
          }}
        >
          <DialogHeader>
            <DialogTitle>{t('apps.editDefinition')}</DialogTitle>
            <DialogDescription>{t('apps.definitionHelp')}</DialogDescription>
          </DialogHeader>
          <label className="grid gap-1 text-sm">
            {t('apps.definition')}
            <textarea
              className="min-h-72 rounded-md border bg-background p-2 font-mono text-xs"
              spellCheck={false}
              value={text}
              onChange={(e) => {
                setText(e.target.value)
              }}
            />
          </label>
          {parseError && (
            <p role="alert" className="text-sm text-destructive">
              {t('apps.invalidJson')}
            </p>
          )}
          {save.isError && (
            <p role="alert" className="text-sm text-destructive">
              {message(save.error)}
            </p>
          )}
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              {t('apps.cancel')}
            </Button>
            <Button type="submit" disabled={save.isPending}>
              {t('apps.save')}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
