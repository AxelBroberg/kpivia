// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { useIsFetching, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useNavigate } from '@tanstack/react-router'
import {
  ArrowLeft,
  Database,
  Maximize,
  Minimize,
  PanelRight,
  PanelRightClose,
  PanelRightOpen,
  Pencil,
  Redo2,
  RefreshCw,
  Save,
  Share2,
  Undo2,
  CalendarClock,
} from 'lucide-react'
import { lazy, Suspense, useCallback, useContext, useMemo, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'
import { toast } from 'sonner'

import { saveDocument, type Document } from '@/api/documents'
import { modelsQueryOptions } from '@/api/semantic'
import { FormError } from '@/components/auth/fields'
import { ShareDocumentDialog } from '@/components/share/share-dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Sheet, SheetContent, SheetDescription, SheetTitle } from '@/components/ui/sheet'
import { buildFields } from '@/lib/query-builder'
import { useDocumentTitle } from '@/lib/use-document-title'

import { DocumentCanvas } from './canvas'
import type { DragPayload, Point } from './dnd'
import { DragProvider } from './dnd-react'
import {
  canRedo,
  canUndo,
  checkpoint,
  commit,
  createHistory,
  dropIdleCheckpoint,
  redo,
  replace,
  undo,
  type History,
} from './history'
import {
  addBlock,
  addDocumentVariable,
  addReport,
  splitReport,
  assignedFields,
  assignObject,
  bringToFront,
  documentTree,
  duplicateBlock,
  editVariable,
  findBlock,
  findQuery,
  findReport,
  findSection,
  isRunnable,
  MAX_VARIABLES,
  moveBlock,
  moveInStack,
  moveToSection,
  setBlockRanking,
  setBlockSort,
  setBlockSorts,
  setSectionDimension,
  setSectionSort,
  pasteBlock,
  removeBlock,
  removeReport,
  removeSection,
  parseQuery,
  renameReport,
  sendToBack,
  setBlockFormat,
  setTableSizes,
  setFormula,
  setText,
  snap,
  takesData,
  toggleSectionBreak,
  turnInto,
  unassignField,
  type BlockSpec,
  type DocumentBlock,
  type DocumentDefinition,
  type ObjectRef,
  type Refusal,
  switchObjectRole,
  type DocQuery,
} from './model'
import { parseItem, withItems, type MergeKey } from './merge'
import { objectsOf, readableName, type DataObject } from './objects'
import { isMeasure } from '@/viz/result'
import type { BlockFormat } from './block-format'
import type { FormatTarget } from './format-section'
import type { QueryResult } from '@/viz/types'
import type { Classify, SlotId } from './slots'
import { RANK_PANEL_ID, SORT_PANEL_ID } from './analyse-panel'
import { Inspector, ObjectsPanel, TURN_INTO_ID } from './panels'
import { ReportTabs } from './report-tabs'
import { ExportButton } from './export-button'
import { SummariseButton } from './summarise-button'
import { setReportPrint } from './print'
import { SplitBy } from './split-by'
import { Ribbon, type RibbonActions } from './ribbon'
import { FxBar, FX_INPUT_ID } from './fx-bar'
import { DrillProvider } from './drill-state'
import { PromptDialog } from './prompt-dialog'
import { PageFilterBar } from './page-filter-bar'
import {
  applyPageFilters,
  exportPageFilters,
  pageAnswersFromSearch,
  pageFiltersOf,
  searchWithPageAnswers,
  setPageFilters,
} from './page-filters'
import { ReadingBar } from './reading-bar'
import {
  modeFromSearch,
  searchWithMode,
  useCanEdit,
  useCanSchedule,
  useCanShare,
  useFullscreen,
  type Mode,
} from './reading-mode'
import {
  answersFromSearch,
  applyPrompts,
  defaultAnswers,
  type DocumentPrompt,
  searchWithAnswers,
  unanswered,
  type Answers,
} from './prompts'
import {
  markStale,
  NO_PAGE_FILTERS,
  pageRun,
  PageFiltersContext,
  askingQuery,
  promptRun,
  PromptsContext,
  refreshAll,
  resultKey,
  RunsPausedContext,
  SavedDocumentContext,
  savedResultKey,
  savedDocument,
  useCanQuery,
  useQueryResult,
  type PageFilterState,
  type PromptState,
} from './use-results'
import { SidePanel } from './side-panel'
import { useWide } from './use-wide'
import { ensureSections } from '@/i18n/sections'
import {
  findVariable,
  isVariableItem,
  itemVariables,
  nameProblem,
  variableIdOf,
  type Variable,
} from './variables'

// The builder and the SQL editor are large: they load when the query panel first opens.
const QueryPanel = lazy(() => import('./query-panel').then((m) => ({ default: m.QueryPanel })))
const MergeDialog = lazy(() => import('./merge-dialog').then((m) => ({ default: m.MergeDialog })))
const VariablesDialog = lazy(() =>
  import('./variables-dialog').then((m) => ({ default: m.VariablesDialog })),
)
const HierarchiesDialog = lazy(() =>
  import('./hierarchies-dialog').then((m) => ({ default: m.HierarchiesDialog })),
)
const PrintSetupDialog = lazy(() =>
  import('./print-setup-dialog').then((m) => ({ default: m.PrintSetupDialog })),
)
const ScheduleDialog = lazy(async () => {
  const [tab] = await Promise.all([
    import('@/components/schedules/reports-tab'),
    ensureSections('schedules', 'reports'),
  ])
  return { default: tab.SubscriptionDialog }
})
const PageFiltersDialog = lazy(() =>
  import('./page-filters-dialog').then((m) => ({ default: m.PageFiltersDialog })),
)
const PromptsManager = lazy(() =>
  import('./prompts-manager').then((m) => ({ default: m.PromptsManager })),
)

type SheetName = 'properties' | 'objects' | null

const toolbarButton = 'min-h-11 min-w-11'
const NO_PROMPT_LIST: DocumentPrompt[] = []
const NO_KEYS: MergeKey[] = []
const NO_VARIABLES: Variable[] = []

export function DocumentEditor({
  document: doc,
  initialMode,
}: {
  document: Document
  /** Reading when the address says `?mode=read`. */
  initialMode?: 'read'
}) {
  // Saved queries run through the document's own endpoint (viewers need only read access).
  const saved = useMemo(
    () =>
      savedDocument(
        doc.id,
        doc.version,
        doc.definition.queries,
        doc.definition.prompts ?? [],
        doc.definition.hierarchies ?? [],
        doc.definition.reports,
      ),
    [
      doc.id,
      doc.version,
      doc.definition.queries,
      doc.definition.prompts,
      doc.definition.hierarchies,
      doc.definition.reports,
    ],
  )
  return (
    <SavedDocumentContext.Provider value={saved}>
      <EditorBody document={doc} initialMode={initialMode} />
    </SavedDocumentContext.Provider>
  )
}

function EditorBody({ document: doc, initialMode }: { document: Document; initialMode?: 'read' }) {
  const saved = useContext(SavedDocumentContext)
  const { t, i18n } = useTranslation()
  const canQuery = useCanQuery()
  const queryClient = useQueryClient()
  const wide = useWide()
  const navigate = useNavigate()

  const [name, setName] = useState(doc.name)
  const [history, setHistory] = useState<History<DocumentDefinition>>(() =>
    // The API types prompt answers and list sources loosely; the validator keeps them in shape.
    createHistory<DocumentDefinition>(doc.definition as DocumentDefinition),
  )
  const definition = history.present
  const [reportId, setReportId] = useState(definition.reports[0]?.id ?? '')
  const [blockId, setBlockId] = useState<string | undefined>()
  const [sectionId, setSectionId] = useState<string | undefined>()
  const [clipboard, setClipboard] = useState<DocumentBlock | undefined>()
  // Reading is the only mode for people who cannot edit, and `?mode=read` opens it for anyone.
  const canEdit = useCanEdit()
  const canShare = useCanShare()
  const canSchedule = useCanSchedule()
  const [scheduling, setScheduling] = useState(false)
  const [asked, setAsked] = useState<Mode>(
    () => (initialMode ? 'reading' : modeFromSearch(globalThis.location.search)) ?? 'design',
  )
  const mode: Mode = canEdit ? asked : 'reading'
  const root = useRef<HTMLDivElement>(null)
  const screen = useFullscreen(root)
  const [instantApply, setInstantApply] = useState(true)
  const [sheet, setSheet] = useState<SheetName>(null)
  // Side panels beside the page (from 1280 px); below that they are in the bottom sheet.
  const [propertiesOpen, setPropertiesOpen] = useState(true)
  const [objectsOpen, setObjectsOpen] = useState(true)
  const [queriesOpen, setQueriesOpen] = useState(false)
  const [queryId, setQueryId] = useState<string | undefined>(definition.queries[0]?.id)

  useDocumentTitle(name || t('documents.defaultName'))

  // Prompts: asked when the document opens and on every refresh. Answers live in this
  // session (and the URL), never in the document.
  const prompts = definition.prompts ?? NO_PROMPT_LIST
  const [initial] = useState(() => {
    const given = answersFromSearch(prompts, new URLSearchParams(globalThis.location.search))
    const full = { ...defaultAnswers(prompts), ...given }
    // A link that already answers every required prompt opens without asking.
    const complete = unanswered(prompts, full).length === 0
    // Reading does not interrupt with a dialog when nothing is required: the answers can be
    // changed from the filter bar.
    const done =
      prompts.length > 0 && complete && (Object.keys(given).length > 0 || mode === 'reading')
    return { answers: done ? full : given, confirmed: done }
  })
  const [answers, setAnswers] = useState<Answers>(initial.answers)
  const [confirmed, setConfirmed] = useState(initial.confirmed)
  // Asked when the document opens; Refresh asks again.
  const [asking, setAsking] = useState(prompts.length > 0 && !initial.confirmed)
  const [managing, setManaging] = useState(false)
  const [pageSetup, setPageSetup] = useState(false)
  const [merging, setMerging] = useState(false)
  const [drilling, setDrilling] = useState(false)
  // The variables dialog (open on this variable id, or on a new one with ''), and the calculated column of the formula bar.
  const [varsOpen, setVarsOpen] = useState<string | undefined>()
  const [fxTarget, setFxTarget] = useState<string | undefined>()
  const promptState = useMemo<PromptState>(
    () => ({
      prompts,
      // Until the viewer has been asked, nothing runs that needs an answer.
      answers: confirmed ? answers : {},
      ready: prompts.length === 0 || confirmed,
    }),
    [prompts, answers, confirmed],
  )

  const report = findReport(definition, reportId) ?? definition.reports[0]
  const activeReportId = report?.id ?? ''
  // Page filters of the shown tab. A viewer's answers are session state (and the URL as
  // `f.<id>`), never saved; the filters themselves are part of the document.
  const pageFilters = pageFiltersOf(report)
  const [pageAnswers, setPageAnswers] = useState<Answers>(() =>
    pageAnswersFromSearch(
      definition.reports.flatMap(pageFiltersOf),
      new URLSearchParams(globalThis.location.search),
    ),
  )
  const [pageDialog, setPageDialog] = useState(false)
  const [sharing, setSharing] = useState(false)
  const pageState = useMemo<PageFilterState>(
    () =>
      pageFilters.length === 0
        ? NO_PAGE_FILTERS
        : { reportId: activeReportId, filters: pageFilters, answers: pageAnswers },
    [pageFilters, activeReportId, pageAnswers],
  )
  const block = blockId ? findBlock(definition, activeReportId, blockId) : undefined
  const tree = useMemo(() => documentTree(definition, activeReportId), [definition, activeReportId])
  const readOnly = mode === 'reading'
  const selectedQuery = findQuery(definition, queryId ?? '') ?? definition.queries[0]
  const queryResult = useQueryResult(selectedQuery, queriesOpen, promptState, pageState)
  const objects = useMemo(() => objectsOf(queryResult.data), [queryResult.data])
  const roleModels = useQuery({ ...modelsQueryOptions, enabled: canQuery && !readOnly })
  const groupable = useMemo(
    () =>
      new Set(
        buildFields(roleModels.data ?? [])
          .filter((f) => f.groupable)
          .map((f) => f.ref),
      ),
    [roleModels.data],
  )
  const refreshing = useIsFetching({
    predicate: (q) =>
      q.queryKey[0] === 'semantic' || q.queryKey[1] === 'sql' || q.queryKey[1] === 'run',
  })
  const dirty = name !== doc.name || JSON.stringify(definition) !== JSON.stringify(doc.definition)

  const submitPrompts = (next: Answers) => {
    // New answers change what the blocks run, which refreshes them; the same ones run again.
    const same = confirmed && JSON.stringify(next) === JSON.stringify(answers)
    if (same) void refreshAll(queryClient)
    else void markStale(queryClient)
    setAnswers(next)
    setConfirmed(true)
    setAsking(false)
    globalThis.history.replaceState(
      globalThis.history.state as unknown,
      '',
      `${globalThis.location.pathname}${searchWithAnswers(globalThis.location.search, prompts, next)}${globalThis.location.hash}`,
    )
  }
  const submitPageFilters = (next: { definition: DocumentDefinition; answers: Answers }) => {
    const before = pageFilters
    let answersNext = next.answers
    if (next.definition !== definition) {
      const edited = setPageFilters(
        definition,
        activeReportId,
        pageFiltersOf(findReport(next.definition, activeReportId)),
      )
      apply(edited)
      // An answer to a filter that was changed or removed no longer means what it did.
      const after = pageFiltersOf(findReport(edited, activeReportId))
      answersNext = Object.fromEntries(
        Object.entries(next.answers).filter(([id]) => {
          const a = after.find((f) => f.id === id)
          const b = before.find((f) => f.id === id)
          return a && b && JSON.stringify(a) === JSON.stringify(b)
        }),
      )
    }
    setPageAnswers(answersNext)
    setPageDialog(false)
    globalThis.history.replaceState(
      globalThis.history.state as unknown,
      '',
      `${globalThis.location.pathname}${searchWithPageAnswers(
        globalThis.location.search,
        definition.reports.flatMap(pageFiltersOf),
        answersNext,
      )}${globalThis.location.hash}`,
    )
  }
  const refresh = () => {
    if (prompts.length > 0) setAsking(true)
    else void refreshAll(queryClient)
  }

  const save = useMutation({
    // A definition is passed when it is not yet the one in the editor's state.
    mutationFn: (next: DocumentDefinition | undefined) =>
      saveDocument({
        id: doc.id,
        version: doc.version,
        name: name.trim() || t('documents.defaultName'),
        definition: next ?? definition,
      }),
    onSuccess: async () => {
      toast.success(t('documents.saved'))
      await queryClient.invalidateQueries({ queryKey: ['document', doc.id] })
      await queryClient.invalidateQueries({ queryKey: ['content', 'document'] })
    },
  })

  /** One undoable change; also reselects after an edit that creates a block. */
  const apply = useCallback((next: DocumentDefinition) => {
    setHistory((h) => commit(h, next))
    // A field added or dropped from the Data objects sheet: let the page show it.
    setSheet((s) => (s === 'objects' ? null : s))
  }, [])
  const select = useCallback((id: string | undefined) => {
    setBlockId(id)
    setSectionId(undefined)
    setFxTarget(undefined)
  }, [])
  const setMode = (m: Mode) => {
    setAsked(m)
    select(undefined)
    globalThis.history.replaceState(
      globalThis.history.state as unknown,
      '',
      `${globalThis.location.pathname}${searchWithMode(globalThis.location.search, m)}${globalThis.location.hash}`,
    )
  }

  /** The cached result of a stored query: an edited one has its own, an unchanged one the saved run's. */
  const cachedResult = (qid: string) => {
    const stored = findQuery(definition, qid)
    const q = stored && parseQuery(stored.query)
    if (!q || !isRunnable(q)) return undefined
    const asking = askingQuery(stored.query, saved)
    const asked = promptRun(asking, promptState).asked
    const resolved =
      q.kind === 'semantic'
        ? applyPageFilters(
            applyPrompts(q, prompts, promptState.answers),
            pageState.filters,
            pageState.answers,
          )
        : q
    return (
      queryClient.getQueryData<QueryResult>(resultKey(resolved)) ??
      (saved
        ? queryClient.getQueryData<QueryResult>(
            savedResultKey(saved, qid, asked + pageRun(asking, pageState).asked),
          )
        : undefined)
    )
  }
  /** What an object of a stored query (or a merged dimension) is, from its cached result. */
  const classify: Classify = withItems((qid, field) => {
    const col = cachedResult(qid)?.columns.find((c) => c.name === field)
    return col ? (isMeasure(col) ? 'measure' : 'dimension') : undefined
  })
  const mergeKeys = definition.mergeKeys ?? NO_KEYS
  const variables = definition.variables ?? NO_VARIABLES
  const queryName = (id: string) => findQuery(definition, id)?.name ?? id
  /** The label of an assignment item: a merged dimension's name, a column's label (with its query when it is another one's). */
  const labelOf = (item: string) => {
    const primary = block?.queryId ?? selectedQuery?.id
    if (isVariableItem(item)) return findVariable(variables, variableIdOf(item))?.name ?? item
    const ref = parseItem(item, primary)
    if (ref.kind === 'merged') return ref.name
    const own =
      ref.queryId === selectedQuery?.id
        ? objects.find((o) => o.name === ref.field)?.label
        : undefined
    const label =
      own ??
      (ref.queryId
        ? cachedResult(ref.queryId)?.columns.find((c) => c.name === ref.field)?.label
        : undefined) ??
      readableName(ref.field)
    return ref.queryId && ref.queryId !== primary && queryName(ref.queryId) !== label
      ? t('documents.merge.queryField', { label, query: queryName(ref.queryId) })
      : label
  }
  /**
   * Where a block that was not dropped anywhere goes: into the split of a split
   * report, so that it repeats; text is a title and stays on the page.
   */
  const homeOf = (spec: BlockSpec) => {
    const all = report?.sections ?? []
    return all.length === 1 && !(spec.type === 'cell' && spec.kind === 'text')
      ? all[0]?.id
      : undefined
  }
  /** A new block starts empty; its placeholder says what to add. */
  const create = (spec: BlockSpec, at?: Point, inSection?: string) => {
    const r = addBlock(
      definition,
      activeReportId,
      spec,
      at,
      inSection ?? (at ? undefined : homeOf(spec)),
    )
    if (!r.id) return
    apply(r.definition)
    select(r.id)
  }
  const add = (spec: BlockSpec) => {
    create(spec)
  }
  const dropSpec = (spec: BlockSpec, at: Point, inSection?: string) => {
    create(spec, at, inSection)
  }
  /** An object dropped on empty page space: a dimension becomes a table, a measure a number. */
  const dropObject = (p: DragPayload, at: Point, inSection?: string) => {
    const ref = refOf(p, undefined)
    if (!ref) return
    const kind =
      'merged' in ref
        ? 'dimension'
        : 'variable' in ref
          ? 'measure'
          : classify(ref.queryId, ref.field)
    const spec: BlockSpec =
      kind === 'measure' ? { type: 'cell', kind: 'number' } : { type: 'table', kind: 'vertical' }
    const r = addBlock(definition, activeReportId, spec, at, inSection)
    if (!r.id) return
    apply(
      assignObject(r.definition, activeReportId, r.id, ref, {
        classify,
        queryId: selectedQuery?.id,
      }).definition,
    )
    select(r.id)
  }
  const openQueries = () => {
    setHistory(checkpoint)
    setQueriesOpen(true)
  }
  /** The object a drag carries (a column of a query or a merged dimension), for the block it lands on. */
  const refOf = (p: DragPayload, onBlock: DocumentBlock | undefined): ObjectRef | undefined => {
    if (p.type === 'object') return { queryId: p.queryId, field: p.field }
    if (p.type === 'merged') return { merged: p.name }
    if (p.type === 'variable') return { variable: p.id }
    if ((p.type === 'slot' || p.type === 'column') && onBlock?.queryId) {
      if (isVariableItem(p.field)) return { variable: variableIdOf(p.field) }
      const ref = parseItem(p.field, onBlock.queryId)
      if (ref.kind === 'merged') return { merged: ref.name }
      return { queryId: ref.queryId ?? onBlock.queryId, field: ref.field }
    }
    return undefined
  }
  /** Says why a drop was refused and offers to merge, in one tap. */
  const refuse = (r: Refusal) => {
    toast.info(t('documents.merge.refused', { query: queryName(r.queryId) }), {
      duration: 12000,
      action: {
        label: t('documents.merge.refusedAction'),
        onClick: () => {
          setMerging(true)
        },
      },
      classNames: { actionButton: 'min-h-11 min-w-11' },
    })
  }
  const putInBlock = (
    id: string,
    p: DragPayload,
    opts: { slot?: SlotId; index?: number; tap?: boolean } = {},
  ) => {
    const ref = refOf(p, findBlock(definition, activeReportId, id))
    if (!ref) return
    const r = assignObject(definition, activeReportId, id, ref, {
      ...opts,
      classify,
      queryId: selectedQuery?.id,
    })
    if (r.refused) {
      refuse(r.refused)
      return
    }
    if (opts.tap) {
      // A tap has no visible target like a drop does: say what happened.
      if (JSON.stringify(r.definition) === JSON.stringify(definition)) {
        toast.info(t('documents.objects.alreadyThere'))
        return
      }
      toast.success(t('documents.objects.added'))
    }
    apply(r.definition)
  }
  const addObject = (o: DataObject) => {
    if (!selectedQuery) return
    if (!block || !takesData(block)) {
      toast.info(t('documents.objects.selectBlock'))
      return
    }
    putInBlock(
      block.id,
      { type: 'object', queryId: selectedQuery.id, field: o.name },
      { tap: true },
    )
  }
  const addVariableToBlock = (id: string) => {
    if (!block || !takesData(block)) {
      toast.info(t('documents.objects.selectBlock'))
      return
    }
    putInBlock(block.id, { type: 'variable', id }, { tap: true })
  }
  /** The formula bar's "add": a new variable named after the block, put in the selected block. */
  const createCalculation = (formula: string) => {
    if (!block) return
    let n = variables.length + 1
    while (nameProblem(t('documents.variables.defaultName', { n }), variables)) n++
    const added = addDocumentVariable(
      definition,
      t('documents.variables.defaultName', { n }),
      formula,
    )
    if (!added.id) {
      toast.info(t('documents.variables.limit', { max: MAX_VARIABLES }))
      return
    }
    const r = assignObject(
      added.definition,
      activeReportId,
      block.id,
      { variable: added.id },
      { classify, queryId: selectedQuery?.id },
    )
    apply(r.definition)
    setFxTarget(added.id)
  }
  const addMerged = (name: string) => {
    if (!block || !takesData(block)) {
      toast.info(t('documents.objects.selectBlock'))
      return
    }
    putInBlock(block.id, { type: 'merged', name }, { tap: true })
  }
  const openMerge = () => {
    setMerging(true)
  }
  const dropField = (id: string, p: DragPayload) => {
    const target = findBlock(definition, activeReportId, id)
    if (!target || !takesData(target)) {
      toast.info(t('documents.objects.selectBlock'))
      return
    }
    putInBlock(id, p)
    select(id)
  }
  const insertField = (id: string, p: DragPayload, index: number) => {
    putInBlock(id, p, { slot: 'fields', index })
  }
  const withBlock = (fn: (id: string) => DocumentDefinition) => () => {
    if (blockId) apply(fn(blockId))
  }
  const openProperties = () => {
    if (!wide) setSheet('properties')
    // The select is in the sheet on small screens: focus it once it has mounted.
    setTimeout(() => {
      globalThis.document.getElementById(TURN_INTO_ID)?.focus()
    }, 50)
  }
  const selectedSection = sectionId ? findSection(definition, activeReportId, sectionId) : undefined
  const isDimension = (p: DragPayload) =>
    p.type === 'merged' || (p.type === 'object' && classify(p.queryId, p.field) !== 'measure')
  const selectSection = (id: string) => {
    setBlockId(undefined)
    setSectionId(id)
  }
  /** The dimension of a drag, as a section stores it (a merged dimension has no query). */
  const sectionDim = (p: DragPayload) => {
    if (!isDimension(p)) return undefined
    if (p.type === 'merged') return { dimension: `m:${p.name}`, queryId: undefined }
    if (p.type === 'object') return { dimension: p.field, queryId: p.queryId }
    return undefined
  }
  /** Splits the report by a dimension; blocks that have no such column stay once on the page. */
  const split = (dimension: string, queryId: string | undefined) => {
    const merged = dimension.startsWith('m:')
    const r = splitReport(definition, activeReportId, dimension, queryId, (b) => {
      if (merged || !b.queryId || b.queryId === queryId) return true
      // A query that has not run yet is assumed to have the dimension.
      return !cachedResult(b.queryId) || classify(b.queryId, dimension) !== undefined
    })
    if (!r.id) return
    apply(r.definition)
    select(undefined)
  }
  /** A dimension dropped on "Split by" splits by it (or changes the only split). */
  const dropSplit = (p: DragPayload) => {
    const dim = sectionDim(p)
    if (!dim) return
    const [only, more] = report?.sections ?? []
    if (only && !more) setDimension(only.id, p)
    else split(dim.dimension, dim.queryId)
  }
  const splitDimensions = [
    ...objects.filter((o) => o.kind === 'dimension').map((o) => ({ name: o.name, label: o.label })),
    ...mergeKeys.map((k) => ({ name: `m:${k.name}`, label: k.name })),
  ]
  const removeSplit = (id: string) => {
    apply(removeSection(definition, activeReportId, id))
    setSectionId(undefined)
  }
  const setDimension = (id: string, p: DragPayload) => {
    const dim = sectionDim(p)
    if (!dim) return
    apply(setSectionDimension(definition, activeReportId, id, dim.dimension, dim.queryId))
    selectSection(id)
  }
  /** Opens the properties and puts the cursor in the sort or ranking controls. */
  const openAnalyse = (id: string) => {
    if (wide) setPropertiesOpen(true)
    else setSheet('properties')
    setTimeout(() => {
      globalThis.document.getElementById(id)?.focus()
    }, 50)
  }

  const actions: RibbonActions = {
    add,
    sort: () => {
      openAnalyse(SORT_PANEL_ID)
    },
    rank: () => {
      openAnalyse(RANK_PANEL_ID)
    },
    turnInto: openProperties,
    copy: () => {
      if (block) setClipboard(block)
    },
    paste: () => {
      if (!clipboard) return
      const r = pasteBlock(definition, activeReportId, clipboard)
      apply(r.definition)
      select(r.id)
    },
    duplicate: () => {
      if (!blockId) return
      const r = duplicateBlock(definition, activeReportId, blockId)
      apply(r.definition)
      select(r.id)
    },
    remove: () => {
      if (blockId) {
        apply(removeBlock(definition, activeReportId, blockId))
        select(undefined)
      } else if (sectionId) {
        removeSplit(sectionId)
      }
    },
    position: withBlock((id) => {
      const b = findBlock(definition, activeReportId, id)
      return b ? moveBlock(definition, activeReportId, id, snap(b.x), snap(b.y)) : definition
    }),
    front: withBlock((id) => bringToFront(definition, activeReportId, id)),
    back: withBlock((id) => sendToBack(definition, activeReportId, id)),
    prompts: () => {
      setManaging(true)
    },
    hierarchies: () => {
      setDrilling(true)
    },
    pageSetup: () => {
      setPageSetup(true)
    },
  }

  const doUndo = () => {
    setHistory(undo)
  }
  const doRedo = () => {
    setHistory(redo)
  }

  // Shortcuts, except while typing in a field.
  const onKeyDown = (e: React.KeyboardEvent) => {
    const el = e.target as HTMLElement
    if (el.closest('input, textarea, select')) return
    const mod = e.ctrlKey || e.metaKey
    if (mod && e.key.toLowerCase() === 'z') {
      e.preventDefault()
      setHistory(e.shiftKey ? redo : undo)
    } else if (mod && e.key.toLowerCase() === 'y') {
      e.preventDefault()
      setHistory(redo)
    } else if (
      !readOnly &&
      (e.key === 'Delete' || e.key === 'Backspace') &&
      el.closest('[data-block-id]')
    ) {
      e.preventDefault()
      actions.remove()
    }
  }

  const fxValue = block?.type === 'cell' ? (block.formula ?? block.text ?? '') : ''
  const fxEnabled = block?.type === 'cell' && !readOnly
  const onFx = (value: string) => {
    if (!blockId || block?.type !== 'cell') return
    const useFormula = block.kind === 'formula' || value.startsWith('=')
    setHistory((h) =>
      replace(
        h,
        useFormula
          ? setFormula(h.present, activeReportId, blockId, value)
          : setText(h.present, activeReportId, blockId, value),
      ),
    )
  }
  // Tables, charts and number cells take calculated columns: the formula bar edits those.
  const calcBlock = block !== undefined && takesData(block)
  const blockVariables = block ? itemVariables(assignedFields(block), variables) : []
  const fxColumn = blockVariables.find((v) => v.id === fxTarget)
  const fxResult = block?.queryId ? cachedResult(block.queryId) : queryResult.data
  const focusFx = (id: string) => {
    setFxTarget(id)
    setTimeout(() => {
      globalThis.document.getElementById(FX_INPUT_ID)?.focus()
    }, 50)
  }

  // The Format section works on the columns the block shows, from the block's own query.
  const formatResult = block?.queryId ? cachedResult(block.queryId) : undefined
  const formatTarget: FormatTarget | undefined =
    block && formatResult
      ? {
          columns: assignedFields(block).flatMap((f) => {
            const c = formatResult.columns.find((x) => x.name === f)
            return c ? [c] : []
          }),
          sample: (name) => {
            const i = formatResult.columns.findIndex((c) => c.name === name)
            return (formatResult.data[i] ?? []).slice(0, 3)
          },
          locale: i18n.language,
        }
      : undefined
  // Typing in a format field is one undo step: edits of one block's format a moment apart replace each other.
  const lastFormat = useRef<{ id: string; at: number; def: DocumentDefinition } | undefined>(
    undefined,
  )
  const editFormat = (next: BlockFormat | undefined) => {
    if (!blockId) return
    const edited = setBlockFormat(definition, activeReportId, blockId, next)
    const now = Date.now()
    const last = lastFormat.current
    // Clearing the format is a step of its own.
    const burst = next !== undefined && last?.id === blockId && now - last.at < 1500
    lastFormat.current = { id: blockId, at: now, def: edited }
    // Only while the present is still that edit: after an undo or another change a new step starts.
    setHistory((h) =>
      burst && Object.is(h.present, last.def) && h.past.length > 0
        ? replace(h, edited)
        : commit(h, edited),
    )
  }

  const inspector = (
    <Inspector
      block={block}
      tree={tree}
      selectedId={blockId}
      selectedSectionId={sectionId}
      instantApply={instantApply}
      readOnly={readOnly}
      onInstantApply={setInstantApply}
      onTurnInto={(spec) => {
        if (blockId) apply(turnInto(definition, activeReportId, blockId, spec, classify))
      }}
      onSelectBlock={(id) => {
        select(id)
      }}
      onSelectSection={selectSection}
      onSelectReport={() => {
        select(undefined)
      }}
      objectLabel={labelOf}
      objects={objects}
      queryId={selectedQuery?.id}
      mergeKeys={mergeKeys}
      queryName={queryName}
      classify={classify}
      onPutField={(slot, p, index) => {
        if (blockId) putInBlock(blockId, p, { slot, index })
      }}
      onRemoveField={(field) => {
        if (blockId) apply(unassignField(definition, activeReportId, blockId, field, classify))
      }}
      onReorderBlock={(id, toIndex) => {
        apply(moveInStack(definition, activeReportId, id, toIndex))
      }}
      onRemoveBlock={(id) => {
        apply(removeBlock(definition, activeReportId, id))
        if (id === blockId) select(undefined)
      }}
      onMoveToSection={(id, to) => {
        apply(moveToSection(definition, activeReportId, id, to))
      }}
      sections={report?.sections ?? []}
      selectedSection={selectedSection}
      onSorts={(sorts) => {
        if (blockId) apply(setBlockSorts(definition, activeReportId, blockId, sorts))
      }}
      onRanking={(ranking) => {
        if (blockId) apply(setBlockRanking(definition, activeReportId, blockId, ranking))
      }}
      onSectionDimension={(id, field) => {
        apply(setSectionDimension(definition, activeReportId, id, field, selectedQuery?.id))
      }}
      onSectionSort={(id, sort) => {
        apply(setSectionSort(definition, activeReportId, id, sort))
      }}
      onSectionBreak={(id) => {
        apply(toggleSectionBreak(definition, activeReportId, id))
      }}
      onSectionRemove={removeSplit}
      variables={variables}
      onEditVariable={focusFx}
      formatTarget={formatTarget}
      onFormat={editFormat}
    />
  )

  const semanticQuery = (selectedQuery?.query as DocQuery | undefined)?.kind === 'semantic'
  const switchRole = (o: DataObject) => {
    if (!selectedQuery) return
    apply(switchObjectRole(definition, selectedQuery.id, o.name, classify))
    toast.success(
      t(o.kind === 'measure' ? 'documents.queryPanel.groupedBy' : 'documents.queryPanel.addedUp', {
        name: o.label,
      }),
    )
  }

  const objectsPanel = (
    <ObjectsPanel
      queries={definition.queries}
      queryId={selectedQuery?.id}
      objects={objects}
      status={
        !selectedQuery
          ? 'idle'
          : queryResult.isError
            ? 'error'
            : queryResult.data
              ? 'ready'
              : queryResult.fetchStatus === 'fetching'
                ? 'loading'
                : 'idle'
      }
      readOnly={readOnly}
      onSelectQuery={setQueryId}
      onAdd={addObject}
      switchable={semanticQuery ? groupable : undefined}
      onSwitch={canQuery ? switchRole : undefined}
      mergeKeys={mergeKeys}
      onAddMerged={addMerged}
      onMerge={definition.queries.length > 1 && !readOnly ? openMerge : undefined}
      onEditQueries={canQuery ? openQueries : undefined}
      variables={variables}
      onAddVariable={addVariableToBlock}
      onManageVariables={
        readOnly
          ? undefined
          : () => {
              setVarsOpen('')
            }
      }
    />
  )

  return (
    <PromptsContext.Provider value={promptState}>
      <PageFiltersContext.Provider value={pageState}>
        <DrillProvider>
          <DragProvider>
            {/* Keyboard shortcuts (undo, redo, delete) are caught on the whole editor. */}
            {/* eslint-disable-next-line jsx-a11y/no-noninteractive-element-interactions */}
            <div
              ref={root}
              role="region"
              aria-label={t('documents.editor.label')}
              onKeyDown={onKeyDown}
              className={
                readOnly
                  ? // Reading uses the whole window, over the app chrome (dialogs and menus stay above it).
                    'fixed inset-0 z-40 flex flex-col overflow-hidden bg-background'
                  : 'flex h-[calc(100dvh-5.5rem)] min-h-[34rem] flex-col overflow-hidden rounded-lg border bg-background'
              }
            >
              <h1 className="sr-only">{name || t('documents.defaultName')}</h1>

              {/* Top bar */}
              <div className="flex flex-wrap items-center gap-2 border-b px-3 py-2">
                {readOnly ? (
                  <>
                    <Button
                      variant="ghost"
                      className={toolbarButton}
                      aria-label={t('documents.reading.back')}
                      onClick={() => {
                        void navigate({ to: '/documents' })
                      }}
                    >
                      <ArrowLeft aria-hidden="true" />
                    </Button>
                    <p
                      className="min-w-0 flex-1 truncate text-base font-semibold"
                      aria-hidden="true"
                    >
                      {name || t('documents.defaultName')}
                    </p>
                  </>
                ) : (
                  <Input
                    aria-label={t('documents.nameLabel')}
                    value={name}
                    maxLength={200}
                    className="h-11 w-full max-w-72 min-w-40 flex-1"
                    onChange={(e) => {
                      setName(e.target.value)
                    }}
                  />
                )}
                {!readOnly && (
                  <div className="flex items-center gap-1">
                    <Button
                      variant="ghost"
                      size="icon"
                      className={toolbarButton}
                      aria-label={t('documents.editor.undo')}
                      disabled={!canUndo(history)}
                      onClick={doUndo}
                    >
                      <Undo2 aria-hidden="true" />
                    </Button>
                    <Button
                      variant="ghost"
                      size="icon"
                      className={toolbarButton}
                      aria-label={t('documents.editor.redo')}
                      disabled={!canRedo(history)}
                      onClick={doRedo}
                    >
                      <Redo2 aria-hidden="true" />
                    </Button>
                  </div>
                )}
                <div className="ml-auto flex flex-wrap items-center gap-2">
                  {readOnly && (
                    <PageFilterBar
                      filters={pageFilters}
                      sections={report?.sections}
                      answers={pageAnswers}
                      design={false}
                      onOpen={() => {
                        setPageDialog(true)
                      }}
                    />
                  )}
                  {readOnly && (
                    <ReadingBar
                      prompts={prompts}
                      answers={confirmed ? answers : {}}
                      onOpen={() => {
                        setAsking(true)
                      }}
                    />
                  )}
                  {canEdit && (
                    <div
                      role="group"
                      aria-label={t('documents.editor.mode')}
                      className="flex rounded-md border p-0.5"
                    >
                      {(['reading', 'design'] as const).map((m) => (
                        <Button
                          key={m}
                          variant={mode === m ? 'default' : 'ghost'}
                          className={toolbarButton}
                          aria-pressed={mode === m}
                          onClick={() => {
                            setMode(m)
                          }}
                        >
                          {t(`documents.editor.${m}`)}
                        </Button>
                      ))}
                    </div>
                  )}
                  {readOnly || !canQuery ? null : (
                    <Button variant="outline" className={toolbarButton} onClick={openQueries}>
                      <Pencil aria-hidden="true" />
                      <span className="max-xl:sr-only">{t('documents.editor.editQueries')}</span>
                    </Button>
                  )}
                  <Button
                    variant="outline"
                    className={toolbarButton}
                    disabled={definition.queries.length === 0}
                    aria-busy={refreshing > 0}
                    onClick={refresh}
                  >
                    <RefreshCw
                      aria-hidden="true"
                      className={refreshing > 0 ? 'animate-spin' : undefined}
                    />
                    <span className="max-xl:sr-only">{t('documents.editor.refresh')}</span>
                  </Button>
                  <SummariseButton name={name} definition={definition} />
                  {report && (
                    <ExportButton
                      documentId={doc.id}
                      documentName={name}
                      definition={definition}
                      reportId={report.id}
                      prompts={prompts}
                      answers={confirmed ? answers : {}}
                      pageFilters={exportPageFilters(pageFilters, pageAnswers)}
                      ready={prompts.length === 0 || confirmed}
                      dirty={dirty}
                      onSave={
                        canEdit
                          ? async (next) => {
                              if (next) setHistory((h) => commit(h, next))
                              await save.mutateAsync(next)
                            }
                          : undefined
                      }
                    />
                  )}
                  {readOnly && screen.supported && (
                    <Button variant="outline" className={toolbarButton} onClick={screen.toggle}>
                      {screen.full ? (
                        <Minimize aria-hidden="true" />
                      ) : (
                        <Maximize aria-hidden="true" />
                      )}
                      {screen.full
                        ? t('documents.reading.exitFullscreen')
                        : t('documents.reading.fullscreen')}
                    </Button>
                  )}
                  {canEdit && (
                    <Button
                      className={toolbarButton}
                      disabled={!dirty || save.isPending}
                      onClick={() => {
                        save.mutate(undefined)
                      }}
                    >
                      <Save aria-hidden="true" />
                      {t('documents.save')}
                    </Button>
                  )}
                  {canSchedule && (
                    <Button
                      variant="outline"
                      className={toolbarButton}
                      onClick={() => {
                        setScheduling(true)
                      }}
                    >
                      <CalendarClock aria-hidden="true" />
                      <span className="max-xl:sr-only">{t('documents.schedule')}</span>
                    </Button>
                  )}
                  {canShare && (
                    <Button
                      variant="outline"
                      className={toolbarButton}
                      onClick={() => {
                        setSharing(true)
                      }}
                    >
                      <Share2 aria-hidden="true" />
                      <span className="max-xl:sr-only">{t('documents.share')}</span>
                    </Button>
                  )}
                </div>
              </div>

              {readOnly ? null : (
                <Ribbon
                  actions={actions}
                  hasSelection={Boolean(blockId ?? sectionId)}
                  canAnalyse={Boolean(block && block.type !== 'cell')}
                  canPaste={Boolean(clipboard)}
                  disabled={false}
                />
              )}

              {/* Formula bar */}
              {!readOnly && (
                <div className="flex flex-wrap items-center gap-2 border-b px-3 py-1.5 lg:flex-nowrap">
                  <div className="flex min-w-0 flex-1 items-center gap-2 max-lg:basis-full">
                    <span
                      aria-hidden="true"
                      className="w-6 shrink-0 text-sm font-semibold text-brand italic"
                    >
                      fx
                    </span>
                    {calcBlock ? (
                      <FxBar
                        key={block.id}
                        columns={blockVariables}
                        variables={variables}
                        result={fxResult}
                        targetId={fxColumn?.id}
                        onTarget={setFxTarget}
                        onEdit={(id, formula) => {
                          setHistory((h) => replace(h, editVariable(h.present, id, { formula })))
                        }}
                        onCreate={createCalculation}
                        disabled={readOnly}
                        onFocus={() => {
                          setHistory(checkpoint)
                        }}
                        onBlur={() => {
                          setHistory(dropIdleCheckpoint)
                        }}
                        placeholder={t('documents.fx.placeholder')}
                      />
                    ) : (
                      <Input
                        aria-label={t('documents.editor.fx')}
                        className="h-11 min-w-0 flex-1 font-mono"
                        disabled={!fxEnabled}
                        placeholder={
                          block ? t('documents.editor.fxPlaceholder') : t('documents.editor.fxNone')
                        }
                        value={fxValue}
                        onFocus={() => {
                          setHistory(checkpoint)
                        }}
                        onChange={(e) => {
                          onFx(e.target.value)
                        }}
                        onBlur={() => {
                          setHistory(dropIdleCheckpoint)
                        }}
                      />
                    )}
                  </div>
                  <SplitBy
                    sections={report?.sections ?? []}
                    dimensions={splitDimensions}
                    label={labelOf}
                    onSplit={(d) => {
                      split(d, d.startsWith('m:') ? undefined : selectedQuery?.id)
                    }}
                    onDimension={(id, d) => {
                      apply(
                        setSectionDimension(definition, activeReportId, id, d, selectedQuery?.id),
                      )
                    }}
                    onSort={(id, sort) => {
                      apply(setSectionSort(definition, activeReportId, id, sort))
                    }}
                    onBreak={(id) => {
                      apply(toggleSectionBreak(definition, activeReportId, id))
                    }}
                    onRemove={removeSplit}
                    onDrop={dropSplit}
                    isDimension={isDimension}
                  />
                  <PageFilterBar
                    filters={pageFilters}
                    sections={report?.sections}
                    answers={pageAnswers}
                    design
                    onOpen={() => {
                      setPageDialog(true)
                    }}
                  />
                  {wide && (
                    <div className="ml-auto flex gap-2">
                      <Button
                        variant="outline"
                        className={toolbarButton}
                        aria-expanded={objectsOpen}
                        aria-label={t(
                          objectsOpen
                            ? 'documents.editor.hideObjects'
                            : 'documents.editor.showObjects',
                        )}
                        onClick={() => {
                          setObjectsOpen((o) => !o)
                        }}
                      >
                        <Database aria-hidden="true" />
                        {objectsOpen ? null : (
                          <span className="max-xl:sr-only">
                            {t('documents.editor.openObjects')}
                          </span>
                        )}
                      </Button>
                      <Button
                        variant="outline"
                        className={toolbarButton}
                        aria-expanded={propertiesOpen}
                        aria-label={t(
                          propertiesOpen
                            ? 'documents.editor.hideProperties'
                            : 'documents.editor.showProperties',
                        )}
                        onClick={() => {
                          setPropertiesOpen((o) => !o)
                        }}
                      >
                        {propertiesOpen ? (
                          <PanelRightClose aria-hidden="true" />
                        ) : (
                          <PanelRightOpen aria-hidden="true" />
                        )}
                        {propertiesOpen ? null : (
                          <span className="max-xl:sr-only">
                            {t('documents.editor.openProperties')}
                          </span>
                        )}
                      </Button>
                    </div>
                  )}
                  {!wide && (
                    <div className="ml-auto flex gap-2">
                      <Button
                        variant="outline"
                        className={toolbarButton}
                        onClick={() => {
                          setSheet('properties')
                        }}
                      >
                        <PanelRight aria-hidden="true" />
                        <span className="max-xl:sr-only">
                          {t('documents.editor.openProperties')}
                        </span>
                      </Button>
                      <Button
                        variant="outline"
                        className={toolbarButton}
                        onClick={() => {
                          setSheet('objects')
                        }}
                      >
                        <Database aria-hidden="true" />
                        <span className="max-xl:sr-only">{t('documents.editor.openObjects')}</span>
                      </Button>
                    </div>
                  )}
                </div>
              )}

              <div className="flex min-h-0 flex-1">
                <div className="flex min-w-0 flex-1 flex-col gap-2 p-2">
                  {report && (
                    <RunsPausedContext.Provider value={queriesOpen}>
                      <DocumentCanvas
                        definition={definition}
                        report={report}
                        selectedId={blockId}
                        readOnly={readOnly}
                        onSelect={select}
                        onGestureStart={() => {
                          setHistory(checkpoint)
                        }}
                        onChange={(d) => {
                          setHistory((h) => replace(h, d))
                        }}
                        onGestureEnd={() => {
                          setHistory(dropIdleCheckpoint)
                        }}
                        onDropField={dropField}
                        onInsertField={insertField}
                        onDropSpec={dropSpec}
                        onDropObject={dropObject}
                        onSortField={(id, field, dir) => {
                          apply(setBlockSort(definition, activeReportId, id, field, dir))
                        }}
                        onResizeTable={(id, sizes) => {
                          apply(setTableSizes(definition, activeReportId, id, sizes))
                        }}
                        onSetSectionDimension={setDimension}
                        selectedSectionId={sectionId}
                        onSelectSection={selectSection}
                        isDimension={isDimension}
                        hasQueries={definition.queries.length > 0}
                        onOpenQueries={canQuery ? openQueries : undefined}
                      />
                    </RunsPausedContext.Provider>
                  )}
                  {!readOnly && (
                    <p className="text-xs text-muted-foreground">
                      {t('documents.editor.canvasHint')}
                    </p>
                  )}
                  <FormError error={save.error} />
                </div>

                {wide && !readOnly && propertiesOpen && (
                  <SidePanel
                    label={t('documents.editor.openProperties')}
                    storageKey="kpivia.documents.propertiesWidth"
                    // Wide enough for a whole sort (name, direction, move, delete) on one row.
                    defaultWidth={416}
                    minWidth={256}
                  >
                    {inspector}
                  </SidePanel>
                )}
                {wide && !readOnly && objectsOpen && (
                  <SidePanel
                    label={t('documents.editor.openObjects')}
                    storageKey="kpivia.documents.objectsWidth"
                    defaultWidth={208}
                    minWidth={176}
                  >
                    {objectsPanel}
                  </SidePanel>
                )}
              </div>

              <ReportTabs
                reports={definition.reports}
                activeId={activeReportId}
                readOnly={readOnly}
                onSelect={(id) => {
                  setReportId(id)
                  select(undefined)
                }}
                onAdd={() => {
                  const r = addReport(definition)
                  apply(r.definition)
                  if (r.id) {
                    setReportId(r.id)
                    select(undefined)
                  }
                }}
                onRename={(id, value) => {
                  apply(renameReport(definition, id, value))
                }}
                onRemove={(id) => {
                  const next = removeReport(definition, id)
                  apply(next)
                  setReportId(next.reports[0]?.id ?? '')
                  select(undefined)
                }}
              />

              {!wide && !readOnly && (
                <Sheet
                  open={sheet !== null}
                  onOpenChange={(open) => {
                    if (!open) setSheet(null)
                  }}
                >
                  <SheetContent side="bottom" className="max-h-[75dvh] gap-0">
                    <SheetTitle className="px-4 pt-4">
                      {sheet === 'objects'
                        ? t('documents.editor.openObjects')
                        : t('documents.editor.openProperties')}
                    </SheetTitle>
                    <SheetDescription className="sr-only">
                      {t('documents.editor.panels')}
                    </SheetDescription>
                    <div className="min-h-0 overflow-y-auto">
                      {sheet === 'objects' ? objectsPanel : inspector}
                    </div>
                  </SheetContent>
                </Sheet>
              )}
              {queriesOpen && (
                <Suspense fallback={null}>
                  <QueryPanel
                    open
                    onOpenChange={(open) => {
                      if (!open) {
                        setQueriesOpen(false)
                        setHistory(dropIdleCheckpoint)
                      }
                    }}
                    definition={definition}
                    queryId={selectedQuery?.id}
                    onSelect={setQueryId}
                    onCommit={apply}
                    onEdit={(fn) => {
                      setHistory((h) => replace(h, fn(h.present)))
                    }}
                  />
                </Suspense>
              )}
              {asking && (
                <PromptDialog
                  prompts={prompts}
                  answers={confirmed ? answers : { ...defaultAnswers(prompts), ...answers }}
                  definition={definition}
                  onSubmit={submitPrompts}
                  onCancel={() => {
                    setAsking(false)
                  }}
                />
              )}
              {merging && (
                <Suspense fallback={null}>
                  <MergeDialog
                    definition={definition}
                    readOnly={readOnly}
                    onCommit={apply}
                    onClose={() => {
                      setMerging(false)
                    }}
                  />
                </Suspense>
              )}
              {varsOpen !== undefined && (
                <Suspense fallback={null}>
                  <VariablesDialog
                    definition={definition}
                    result={queryResult.data}
                    initialId={varsOpen || undefined}
                    onCommit={apply}
                    onClose={() => {
                      setVarsOpen(undefined)
                    }}
                  />
                </Suspense>
              )}
              {drilling && (
                <Suspense fallback={null}>
                  <HierarchiesDialog
                    definition={definition}
                    onCommit={apply}
                    onClose={() => {
                      setDrilling(false)
                    }}
                  />
                </Suspense>
              )}
              {pageSetup && report && (
                <Suspense fallback={null}>
                  <PrintSetupDialog
                    print={report.print}
                    reportName={report.name}
                    onApply={(settings) => {
                      apply(setReportPrint(definition, report.id, settings))
                    }}
                    onClose={() => {
                      setPageSetup(false)
                    }}
                  />
                </Suspense>
              )}
              {scheduling && (
                <Suspense fallback={null}>
                  <ScheduleDialog
                    subscription={undefined}
                    document={{ id: doc.id, name: name || t('documents.defaultName') }}
                    onClose={() => {
                      setScheduling(false)
                    }}
                  />
                </Suspense>
              )}
              {sharing && (
                <ShareDocumentDialog
                  documentId={doc.id}
                  onClose={() => {
                    setSharing(false)
                  }}
                />
              )}
              {pageDialog && report && (
                <Suspense fallback={null}>
                  <PageFiltersDialog
                    mode={readOnly ? 'reading' : 'design'}
                    definition={definition}
                    reportId={report.id}
                    answers={pageAnswers}
                    onSubmit={submitPageFilters}
                    onCancel={() => {
                      setPageDialog(false)
                    }}
                  />
                </Suspense>
              )}
              {managing && (
                <Suspense fallback={null}>
                  <PromptsManager
                    definition={definition}
                    onChange={apply}
                    onClose={() => {
                      setManaging(false)
                    }}
                  />
                </Suspense>
              )}
            </div>
          </DragProvider>
        </DrillProvider>
      </PageFiltersContext.Provider>
    </PromptsContext.Provider>
  )
}
