// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { OfflineRecorderProvider } from '@/components/dashboard/offline-recorder'
import { TextStyleFields } from '@/components/dashboard/text-style'
import type { TextStyle } from '@/components/dashboard/text-style-css'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { createFileRoute, useNavigate } from '@tanstack/react-router'
import {
  CloudOff,
  Expand,
  FileText,
  LayoutDashboard,
  Minimize,
  MonitorPlay,
  Pencil,
  Plus,
  Share2,
  Trash2,
} from 'lucide-react'
import { useCallback, useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { api, ApiError, unwrap } from '@/api/client'
import { myPermissionsQueryOptions } from '@/api/access'
import { contentListOptions, dashboardOptions, type Dashboard } from '@/api/dashboards'
import { useErrorMessage } from '@/components/auth/hooks'
import { OfflineSettingsDialog } from '@/components/dashboard/offline-settings-dialog'
import { ShareDashboardDialog } from '@/components/share/share-dialog'
import { DashboardCanvas } from '@/components/dashboard/canvas'
import { FilterBar } from '@/components/dashboard/filter-bar'
import { FilterEditorDialog } from '@/components/dashboard/filter-editor'
import { crossFilterValues, defaultValues, type FilterValues } from '@/components/dashboard/filters'
import {
  type DashboardDefinition,
  addCard,
  addFilter,
  addParameter,
  addTab,
  applyLayout,
  duplicateCard,
  removeCard,
  removeFilter,
  removeParameter,
  removeTab,
  renameTab,
  updateCard,
  updateFilter,
  updateParameter,
} from '@/components/dashboard/model'
import { InputTablePickerDialog } from '@/components/dashboard/input-table-picker'
import { ParameterBar } from '@/components/dashboard/parameter-bar'
import { ParameterEditorDialog } from '@/components/dashboard/parameter-editor'
import { defaultParameterValues, type ParameterValues } from '@/components/dashboard/parameters'
import { DashboardFreshness } from '@/components/dashboard/dashboard-freshness'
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
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Skeleton } from '@/components/ui/skeleton'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { ensureSections } from '@/i18n/sections'

export const Route = createFileRoute('/dashboards_/$dashboardId')({
  validateSearch: (search: Record<string, unknown>): { edit?: boolean } =>
    search.edit === true || search.edit === 'true' ? { edit: true } : {},
  loader: () => ensureSections('documents'),
  component: DashboardPage,
})

const TV_ROTATE_MS = 20_000

function DashboardPage() {
  const { t } = useTranslation()
  const { dashboardId } = Route.useParams()
  const dashboard = useQuery(dashboardOptions(dashboardId))

  if (dashboard.isPending) return <Skeleton className="h-96 w-full" />
  if (dashboard.isError) {
    return (
      <EmptyState icon={LayoutDashboard} title={t('dashboards.notFound')}>
        {dashboard.error instanceof ApiError ? dashboard.error.message : ''}
      </EmptyState>
    )
  }
  // Remount when the saved version changes so the draft restarts from it.
  return (
    <OfflineRecorderProvider dashboard={dashboard.data}>
      <DashboardView
        key={`${dashboard.data.id}:${String(dashboard.data.version)}`}
        dashboard={dashboard.data}
      />
    </OfflineRecorderProvider>
  )
}

function DashboardView({ dashboard }: { dashboard: Dashboard }) {
  const { t } = useTranslation()
  const search = Route.useSearch()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const errorMessage = useErrorMessage()
  const [editing, setEditing] = useState(search.edit === true)
  const [draft, setDraft] = useState<DashboardDefinition>(dashboard.definition)
  const [tabId, setTabId] = useState(dashboard.definition.tabs[0]?.id ?? '')
  const [textEdit, setTextEdit] = useState<string>()
  const [picking, setPicking] = useState(false)
  const [sharing, setSharing] = useState(false)
  const [offlineOpen, setOfflineOpen] = useState(false)
  const [editingFilters, setEditingFilters] = useState(false)
  const [editingParams, setEditingParams] = useState(false)
  const [pickingInput, setPickingInput] = useState<'input_form' | 'input_table'>()
  const [paramValues, setParamValues] = useState<ParameterValues>(() =>
    defaultParameterValues(dashboard.definition.parameters ?? []),
  )
  const [values, setValues] = useState<FilterValues>(() =>
    defaultValues(dashboard.definition.filters ?? []),
  )
  const [tv, setTv] = useState(false)
  const permissions = useQuery(myPermissionsQueryOptions)
  const canConvert = permissions.data?.includes('content.create') === true
  const [full, setFull] = useState(false)
  const stage = useRef<HTMLDivElement>(null)

  const def = editing ? draft : dashboard.definition
  const activeTab = def.tabs.some((x) => x.id === tabId) ? tabId : (def.tabs[0]?.id ?? '')
  const cards = def.cards.filter((c) => c.tab === activeTab)
  const filters = def.filters ?? []
  const parameters = def.parameters ?? []
  // Values of parameters that no longer exist are ignored; new ones start at their default.
  const effectiveParamValues: ParameterValues = {
    ...defaultParameterValues(parameters),
    ...paramValues,
  }

  const save = useMutation({
    mutationFn: async () =>
      unwrap(
        await api.PUT('/api/v1/dashboards/{dashboardId}', {
          params: { path: { dashboardId: dashboard.id } },
          body: {
            version: dashboard.version,
            name: dashboard.name,
            description: dashboard.description,
            definition: draft,
          },
        }),
      ),
    onSuccess: async (saved) => {
      queryClient.setQueryData(['dashboard', dashboard.id], saved)
      await queryClient.invalidateQueries({ queryKey: ['content', 'dashboard'] })
      toast.success(t('dashboards.saved'))
      setEditing(false)
    },
    onError: (error) =>
      toast.error(
        error instanceof ApiError && error.status === 409
          ? t('dashboards.conflict')
          : errorMessage(error),
      ),
  })

  // Creates a NEW document from the dashboard; the converter is loaded only when asked for.
  const convert = useMutation({
    mutationFn: async () => {
      const { convertDashboard } = await import('@/components/document/convert-dashboard')
      return convertDashboard({
        dashboard,
        canAuthorSql: permissions.data?.includes('query.sql') === true,
        queryClient,
        t,
      })
    },
    onSuccess: async ({ document: created, conversion }) => {
      toast.success(t('documents.convert.done', { name: created.name }))
      if (conversion.skipped.length > 0) {
        const { skippedNote } = await import('@/components/document/convert-dashboard')
        toast.warning(t('documents.convert.skipped', { count: conversion.skipped.length }), {
          description: skippedNote(t, conversion.skipped),
        })
      }
      await navigate({
        to: '/documents/$documentId',
        params: { documentId: created.id },
        search: { mode: 'read' },
      })
    },
    onError: () => toast.error(t('documents.convert.error')),
  })

  const remove = useMutation({
    mutationFn: async () => {
      const result = await api.DELETE('/api/v1/dashboards/{dashboardId}', {
        params: { path: { dashboardId: dashboard.id } },
      })
      if (result.response.status !== 204) unwrap(result)
    },
    onSuccess: async () => {
      toast.success(t('dashboards.deleted'))
      await queryClient.invalidateQueries({ queryKey: ['content', 'dashboard'] })
      await navigate({ to: '/dashboards' })
    },
    onError: (error) => toast.error(errorMessage(error)),
  })

  const change = useCallback((f: (d: DashboardDefinition) => DashboardDefinition) => {
    setDraft(f)
  }, [])

  // Full screen follows the browser: Esc leaves it, and TV mode ends with it.
  useEffect(() => {
    const onChange = () => {
      const on = document.fullscreenElement === stage.current
      setFull(on)
      if (!on) setTv(false)
    }
    document.addEventListener('fullscreenchange', onChange)
    return () => {
      document.removeEventListener('fullscreenchange', onChange)
    }
  }, [])

  // TV mode rotates through the tabs.
  const tabCount = dashboard.definition.tabs.length
  useEffect(() => {
    if (!tv || tabCount < 2) return
    const timer = setInterval(() => {
      setTabId((cur) => {
        const tabs = dashboard.definition.tabs
        const i = tabs.findIndex((x) => x.id === cur)
        return tabs[(i + 1) % tabs.length]?.id ?? cur
      })
    }, TV_ROTATE_MS)
    return () => {
      clearInterval(timer)
    }
  }, [tv, tabCount, dashboard.definition.tabs])

  const enterFull = async (tvMode: boolean) => {
    setEditing(false)
    setTv(tvMode)
    await stage.current?.requestFullscreen().catch(() => {
      setTv(false)
    })
  }

  const tabActions = editing && (
    <>
      <Button
        variant="outline"
        size="sm"
        onClick={() => {
          change((d) => addTab(d, t('dashboards.newTab')))
        }}
      >
        <Plus aria-hidden="true" />
        {t('dashboards.addTab')}
      </Button>
      <Button
        variant="outline"
        size="sm"
        disabled={def.tabs.length < 2}
        onClick={() => {
          change((d) => removeTab(d, activeTab))
        }}
      >
        <Trash2 aria-hidden="true" />
        {t('dashboards.removeTab')}
      </Button>
    </>
  )

  return (
    <>
      <PageHeader
        title={dashboard.name}
        description={dashboard.description || undefined}
        actions={
          editing ? (
            <>
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button variant="outline">
                    <Plus aria-hidden="true" />
                    {t('dashboards.addCard')}
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuItem
                    onSelect={() => {
                      change((d) =>
                        addCard(d, activeTab, { type: 'text', title: '', markdown: '' }),
                      )
                    }}
                  >
                    <FileText aria-hidden="true" />
                    {t('dashboards.addText')}
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    onSelect={() => {
                      setPicking(true)
                    }}
                  >
                    <LayoutDashboard aria-hidden="true" />
                    {t('dashboards.addQuestion')}
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    onSelect={() => {
                      setPickingInput('input_form')
                    }}
                  >
                    <FileText aria-hidden="true" />
                    {t('dashboards.addInputForm')}
                  </DropdownMenuItem>
                  <DropdownMenuItem
                    onSelect={() => {
                      setPickingInput('input_table')
                    }}
                  >
                    <LayoutDashboard aria-hidden="true" />
                    {t('dashboards.addInputTable')}
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
              <Button
                variant="outline"
                onClick={() => {
                  setEditingFilters(true)
                }}
              >
                {t('dashboards.editFilters')}
              </Button>
              <Button
                variant="outline"
                onClick={() => {
                  setEditingParams(true)
                }}
              >
                {t('dashboards.editParameters')}
              </Button>
              <Button
                variant="outline"
                onClick={() => {
                  setDraft(dashboard.definition)
                  setEditing(false)
                }}
              >
                {t('dashboards.discard')}
              </Button>
              <Button
                disabled={save.isPending}
                onClick={() => {
                  save.mutate()
                }}
              >
                {save.isPending ? t('dashboards.saving') : t('dashboards.save')}
              </Button>
            </>
          ) : (
            <>
              <DashboardFreshness
                dashboardId={dashboard.id}
                cards={cards}
                filters={filters}
                values={values}
                parameters={parameters}
                parameterValues={effectiveParamValues}
              />
              <Button
                variant="outline"
                onClick={() => {
                  setDraft(dashboard.definition)
                  setEditing(true)
                }}
              >
                <Pencil aria-hidden="true" />
                {t('dashboards.edit')}
              </Button>
              {canConvert && (
                <Button
                  variant="outline"
                  disabled={convert.isPending}
                  onClick={() => {
                    convert.mutate()
                  }}
                >
                  <FileText aria-hidden="true" />
                  {convert.isPending
                    ? t('documents.convert.working')
                    : t('documents.convert.action')}
                </Button>
              )}
              <Button
                variant="outline"
                onClick={() => {
                  setSharing(true)
                }}
              >
                <Share2 aria-hidden="true" />
                {t('dashboards.share')}
              </Button>
              <DropdownMenu>
                <DropdownMenuTrigger asChild>
                  <Button variant="outline">
                    <Expand aria-hidden="true" />
                    {t('dashboards.fullscreen')}
                  </Button>
                </DropdownMenuTrigger>
                <DropdownMenuContent align="end">
                  <DropdownMenuItem onSelect={() => void enterFull(false)}>
                    <Expand aria-hidden="true" />
                    {t('dashboards.fullscreen')}
                  </DropdownMenuItem>
                  <DropdownMenuItem onSelect={() => void enterFull(true)}>
                    <MonitorPlay aria-hidden="true" />
                    <span>
                      {t('dashboards.tvMode')}
                      <span className="block text-xs text-muted-foreground">
                        {t('dashboards.tvModeHint')}
                      </span>
                    </span>
                  </DropdownMenuItem>
                  {permissions.data?.includes('settings.manage') === true && (
                    <DropdownMenuItem
                      onSelect={() => {
                        setOfflineOpen(true)
                      }}
                    >
                      <CloudOff aria-hidden="true" />
                      {t('dashboards.offline.menu')}
                    </DropdownMenuItem>
                  )}
                  <DropdownMenuSeparator />
                  <DropdownMenuItem
                    variant="destructive"
                    onSelect={() => {
                      if (globalThis.confirm(t('dashboards.deleteConfirm'))) remove.mutate()
                    }}
                  >
                    <Trash2 aria-hidden="true" />
                    {t('dashboards.delete')}
                  </DropdownMenuItem>
                </DropdownMenuContent>
              </DropdownMenu>
            </>
          )
        }
      />
      <div ref={stage} className={full ? 'overflow-auto bg-background p-6' : undefined}>
        {full && (
          <div className="mb-4 flex items-center justify-between">
            <h2 className="text-xl font-semibold">{dashboard.name}</h2>
            <Button variant="outline" size="sm" onClick={() => void document.exitFullscreen()}>
              <Minimize aria-hidden="true" />
              {t('dashboards.exitFullscreen')}
            </Button>
          </div>
        )}
        <FilterBar
          filters={filters}
          values={values}
          onChange={(id, v) => {
            setValues((cur) => ({ ...cur, [id]: v }))
          }}
          onClear={() => {
            setValues({})
          }}
        />
        <ParameterBar
          params={parameters}
          values={effectiveParamValues}
          onChange={(id, v) => {
            setParamValues((cur) => ({ ...cur, [id]: v }))
          }}
          onReset={() => {
            setParamValues(defaultParameterValues(parameters))
          }}
        />
        <Tabs value={activeTab} onValueChange={setTabId} className="gap-0">
          <div className="mb-4 flex flex-wrap items-center gap-2">
            <TabsList aria-label={t('dashboards.tabs')}>
              {def.tabs.map((x) => (
                <TabsTrigger key={x.id} value={x.id}>
                  {x.name}
                </TabsTrigger>
              ))}
            </TabsList>
            {tabActions}
          </div>
          {editing && (
            <div className="mb-4 max-w-xs">
              <Label htmlFor="tab-name" className="mb-1 block text-xs">
                {t('dashboards.tabName')}
              </Label>
              <Input
                id="tab-name"
                value={def.tabs.find((x) => x.id === activeTab)?.name ?? ''}
                maxLength={100}
                onChange={(e) => {
                  const name = e.currentTarget.value
                  change((d) => renameTab(d, activeTab, name))
                }}
              />
            </div>
          )}
          <TabsContent value={activeTab}>
            {cards.length === 0 ? (
              <EmptyState icon={LayoutDashboard} title={t('dashboards.emptyTab')}>
                {t('dashboards.emptyTabBody')}
              </EmptyState>
            ) : (
              <DashboardCanvas
                dashboardId={editing ? undefined : dashboard.id}
                cards={cards}
                filters={filters}
                values={values}
                parameters={parameters}
                parameterValues={effectiveParamValues}
                editable={editing}
                onCrossFilter={(source, mark) => {
                  setValues((cur) => crossFilterValues(filters, cur, source, mark) ?? cur)
                }}
                onLayout={(layout) => {
                  if (editing) change((d) => applyLayout(d, activeTab, layout))
                }}
                onDuplicate={(id) => {
                  change((d) => duplicateCard(d, id))
                }}
                onRemove={(id) => {
                  change((d) => removeCard(d, id))
                }}
                onEditText={setTextEdit}
              />
            )}
          </TabsContent>
        </Tabs>
      </div>
      {textEdit && (
        <TextCardDialog
          card={draft.cards.find((c) => c.id === textEdit)}
          onClose={() => {
            setTextEdit(undefined)
          }}
          onApply={(patch) => {
            change((d) => updateCard(d, textEdit, patch))
            setTextEdit(undefined)
          }}
        />
      )}
      {editingFilters && (
        <FilterEditorDialog
          filters={filters}
          onAdd={(f) => {
            change((d) => addFilter(d, f))
          }}
          onUpdate={(f) => {
            change((d) => updateFilter(d, f))
          }}
          onRemove={(id) => {
            change((d) => removeFilter(d, id))
          }}
          onClose={() => {
            setEditingFilters(false)
          }}
        />
      )}
      {editingParams && (
        <ParameterEditorDialog
          params={parameters}
          onAdd={(p) => {
            change((d) => addParameter(d, p))
          }}
          onUpdate={(p) => {
            change((d) => updateParameter(d, p))
          }}
          onRemove={(id) => {
            change((d) => removeParameter(d, id))
          }}
          onClose={() => {
            setEditingParams(false)
          }}
        />
      )}
      {pickingInput && (
        <InputTablePickerDialog
          onClose={() => {
            setPickingInput(undefined)
          }}
          onPick={(id, name) => {
            change((d) =>
              addCard(d, activeTab, { type: pickingInput, inputTableId: id, title: name }),
            )
            setPickingInput(undefined)
          }}
        />
      )}
      {offlineOpen && (
        <OfflineSettingsDialog
          dashboardId={dashboard.id}
          onClose={() => {
            setOfflineOpen(false)
          }}
        />
      )}
      {sharing && (
        <ShareDashboardDialog
          dashboardId={dashboard.id}
          onClose={() => {
            setSharing(false)
          }}
        />
      )}
      {picking && (
        <QuestionPickerDialog
          onClose={() => {
            setPicking(false)
          }}
          onPick={(id, title) => {
            change((d) => addCard(d, activeTab, { type: 'question', questionId: id, title }))
            setPicking(false)
          }}
        />
      )}
    </>
  )
}

function TextCardDialog({
  card,
  onClose,
  onApply,
}: {
  card: DashboardDefinition['cards'][number] | undefined
  onClose: () => void
  onApply: (patch: { title: string; markdown: string; textStyle: TextStyle | undefined }) => void
}) {
  const { t } = useTranslation()
  const [title, setTitle] = useState(card?.title ?? '')
  const [markdown, setMarkdown] = useState(card?.markdown ?? '')
  const [style, setStyle] = useState<TextStyle>(card?.textStyle ?? {})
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
            onApply({
              title,
              markdown,
              textStyle: Object.keys(style).length > 0 ? style : undefined,
            })
          }}
        >
          <DialogHeader>
            <DialogTitle>{t('dashboards.editText')}</DialogTitle>
            <DialogDescription>{t('dashboards.textHint')}</DialogDescription>
          </DialogHeader>
          <div className="grid gap-2">
            <Label htmlFor="card-title">{t('dashboards.cardTitle')}</Label>
            <Input
              id="card-title"
              value={title}
              maxLength={200}
              onChange={(e) => {
                setTitle(e.currentTarget.value)
              }}
            />
          </div>
          <div className="grid gap-2">
            <Label htmlFor="card-text">{t('dashboards.textLabel')}</Label>
            <textarea
              id="card-text"
              rows={8}
              maxLength={10000}
              value={markdown}
              onChange={(e) => {
                setMarkdown(e.currentTarget.value)
              }}
              className="rounded-md border bg-transparent px-3 py-2 font-mono text-sm shadow-xs focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
            />
          </div>
          <TextStyleFields style={style} onChange={setStyle} />
          <DialogFooter>
            <Button type="button" variant="outline" onClick={onClose}>
              {t('dashboards.cancel')}
            </Button>
            <Button type="submit">{t('dashboards.apply')}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

function QuestionPickerDialog({
  onClose,
  onPick,
}: {
  onClose: () => void
  onPick: (id: string, title: string) => void
}) {
  const { t } = useTranslation()
  const questions = useQuery(contentListOptions('question'))
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open) onClose()
      }}
    >
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{t('dashboards.pickQuestion')}</DialogTitle>
          <DialogDescription>{t('dashboards.addQuestion')}</DialogDescription>
        </DialogHeader>
        {questions.isPending ? (
          <Skeleton className="h-24 w-full" />
        ) : questions.isError ? (
          <p role="alert" className="text-sm text-destructive">
            {t('dashboards.loadError')}
          </p>
        ) : questions.data.length === 0 ? (
          <p className="text-sm text-muted-foreground">{t('dashboards.noQuestions')}</p>
        ) : (
          <ul className="max-h-80 overflow-auto">
            {questions.data.map((q) => (
              <li key={q.id}>
                <Button
                  variant="ghost"
                  className="w-full justify-start"
                  onClick={() => {
                    onPick(q.id, q.name)
                  }}
                >
                  {q.name}
                </Button>
              </li>
            ))}
          </ul>
        )}
      </DialogContent>
    </Dialog>
  )
}
