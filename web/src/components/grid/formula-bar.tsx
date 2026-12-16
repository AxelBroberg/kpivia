// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { BookOpen, Plus } from 'lucide-react'
import { useEffect, useId, useMemo, useRef, useState } from 'react'
import { localizeDocs } from '@/grid/function-help-sv'
import { useTranslation } from 'react-i18next'

import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import type { GridFormulaCheck } from '@/api/grid'
import { cn } from '@/lib/utils'
import {
  compile,
  FormulaError,
  FUNCTION_DOCS,
  type FnCategory,
  type FnDoc,
  type Scope,
} from '@/grid/formula'
import { callAt } from '@/grid/format'
import { at } from '@/grid/util'

interface Suggestion {
  kind: 'function' | 'column'
  label: string
  insert: string
  doc?: FnDoc
}

function suggestionsAt(
  text: string,
  caret: number,
  columns: string[],
  docs: readonly FnDoc[],
): { items: Suggestion[]; start: number } {
  const before = text.slice(0, caret)
  const ref = /\[([^\]]*)$/.exec(before)
  const q = ref ? at(ref, 1) : (/([\p{L}_][\p{L}\p{N}_.]*)$/u.exec(before)?.[1] ?? '')
  const start = caret - q.length
  if (!ref && !q) return { items: [], start }
  const lower = q.toLowerCase()
  const cols: Suggestion[] = columns
    .filter((c) => c.toLowerCase().includes(lower))
    .map((c) => ({ kind: 'column', label: c, insert: ref ? `${c}]` : `[${c}]` }))
  const fns: Suggestion[] = ref
    ? []
    : docs
        .filter((f) => f.name.toLowerCase().startsWith(lower))
        .map((f) => ({
          kind: 'function',
          label: f.name,
          insert: `${f.name}(`,
          doc: f,
        }))
  const insertStart = ref ? start : start
  return { items: [...fns, ...cols].slice(0, 8), start: insertStart }
}

function Signature({ doc, arg }: { doc: FnDoc; arg: number }) {
  // Highlight the argument being typed in "NAME(a, b, …)".
  const open = doc.signature.indexOf('(')
  const inner = doc.signature.slice(open + 1, doc.signature.lastIndexOf(')'))
  const parts = inner.split(/,\s*/).filter(Boolean)
  const at = Math.min(arg, Math.max(0, parts.length - 1))
  return (
    <code className="font-mono text-xs">
      {doc.name}(
      {parts.map((p, i) => (
        <span key={i}>
          {i > 0 && ', '}
          <span
            className={cn(i === at && 'rounded bg-primary/15 px-0.5 font-semibold text-foreground')}
          >
            {p}
          </span>
        </span>
      ))}
      )
    </code>
  )
}

type Status = { ok: true } | { ok: false; message: string; position?: number }

interface FormulaBarProps {
  scope: Scope
  onAdd: (name: string, formula: string) => void
  disabled?: boolean
  /** Text to prefill, e.g. from a column menu. */
  initialName?: string
  /** Function library for autocomplete and help; defaults to the built-in set. */
  docs?: readonly FnDoc[]
  /** Server-side check (parser, types, explanation); replaces the local check when set. */
  check?: (expression: string, signal: AbortSignal) => Promise<GridFormulaCheck>
}

export function FormulaBar({
  scope,
  onAdd,
  disabled,
  initialName = '',
  docs: docsProp = FUNCTION_DOCS,
  check,
}: FormulaBarProps) {
  const { t, i18n } = useTranslation()
  const docs = useMemo(() => localizeDocs(docsProp, i18n.language), [docsProp, i18n.language])
  const id = useId()
  const inputRef = useRef<HTMLInputElement>(null)
  const [text, setText] = useState('')
  const [name, setName] = useState(initialName)
  const [caret, setCaret] = useState(0)
  const [open, setOpen] = useState(false)
  const [sel, setSel] = useState(0)
  const [browse, setBrowse] = useState(false)

  const { items, start } = useMemo(
    () => suggestionsAt(text, caret, scope.columnNames, docs),
    [text, caret, scope.columnNames, docs],
  )
  const call = useMemo(() => callAt(text, caret), [text, caret])
  const doc = call ? docs.find((f) => f.name === call.name) : undefined

  const localStatus = useMemo(() => {
    if (!text.trim() || check) return null
    try {
      compile(text, scope)
      return { ok: true as const }
    } catch (e) {
      if (e instanceof FormulaError)
        return { ok: false as const, message: e.message, position: e.position }
      throw e
    }
  }, [text, scope, check])

  // With a server check, validate (debounced) as the user types.
  const [remote, setRemote] = useState<{
    text: string
    status: Status
    explanation?: string
  } | null>(null)
  useEffect(() => {
    if (!check || !text.trim()) return
    const ctrl = new AbortController()
    const timer = setTimeout(() => {
      check(text.replace(/^\s*=/, ''), ctrl.signal)
        .then((r) => {
          const first = r.diagnostics.find((d) => d.severity === 'error')
          setRemote({
            text,
            explanation: r.explanation,
            status: r.valid
              ? { ok: true }
              : { ok: false, message: first?.message ?? '', position: first?.start },
          })
        })
        .catch(() => {
          // Network or abort: keep the last answer.
        })
    }, 250)
    return () => {
      clearTimeout(timer)
      ctrl.abort()
    }
  }, [text, check])
  const status: Status | null =
    check && text.trim() ? (remote?.text === text ? remote.status : null) : localStatus

  const nameTaken = scope.columnNames.some((c) => c.toLowerCase() === name.trim().toLowerCase())
  const canAdd = !disabled && !!text.trim() && status?.ok === true && !!name.trim() && !nameTaken

  const insert = (s: Suggestion) => {
    const next = text.slice(0, start) + s.insert + text.slice(caret)
    const pos = start + s.insert.length
    setText(next)
    setCaret(pos)
    setOpen(false)
    requestAnimationFrame(() => {
      inputRef.current?.focus()
      inputRef.current?.setSelectionRange(pos, pos)
    })
  }

  const submit = () => {
    if (!canAdd) return
    onAdd(name.trim(), text.replace(/^\s*=/, '').trim())
    setText('')
    setName('')
  }

  const listId = `${id}-list`
  const showList = open && items.length > 0

  return (
    <div className="space-y-2" role="group" aria-label={t('grid.formula.label')}>
      <div className="flex flex-wrap items-end gap-2">
        <div className="w-40 space-y-1">
          <Label htmlFor={`${id}-name`} className="text-xs">
            {t('grid.formula.nameLabel')}
          </Label>
          <Input
            id={`${id}-name`}
            value={name}
            placeholder={t('grid.formula.namePlaceholder')}
            onChange={(e) => {
              setName(e.target.value)
            }}
            aria-invalid={nameTaken}
            onKeyDown={(e) => {
              if (e.key === 'Enter') submit()
            }}
          />
        </div>
        <div className="relative min-w-64 flex-1 space-y-1">
          <Label htmlFor={`${id}-formula`} className="text-xs">
            <span aria-hidden="true" className="mr-1 font-mono">
              fx
            </span>
            {t('grid.formula.label')}
          </Label>
          <Input
            id={`${id}-formula`}
            ref={inputRef}
            value={text}
            disabled={disabled}
            placeholder={t('grid.formula.placeholder')}
            className="font-mono"
            role="combobox"
            aria-expanded={showList}
            aria-controls={listId}
            aria-autocomplete="list"
            aria-activedescendant={showList ? `${id}-opt-${sel}` : undefined}
            aria-invalid={status?.ok === false}
            aria-describedby={`${id}-help`}
            autoComplete="off"
            spellCheck={false}
            onChange={(e) => {
              setText(e.target.value)
              setCaret(e.target.selectionStart ?? e.target.value.length)
              setOpen(true)
              setSel(0)
            }}
            onSelect={(e) => {
              setCaret(e.currentTarget.selectionStart ?? 0)
            }}
            onBlur={() => {
              setOpen(false)
            }}
            onKeyDown={(e) => {
              if (showList && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
                e.preventDefault()
                setSel((s) => (s + (e.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length)
              } else if (showList && (e.key === 'Tab' || e.key === 'Enter')) {
                e.preventDefault()
                insert(at(items, Math.min(sel, items.length - 1)))
              } else if (e.key === 'Escape') {
                setOpen(false)
              } else if (e.key === 'Enter') {
                e.preventDefault()
                submit()
              }
            }}
          />
          <div
            id={listId}
            role="listbox"
            aria-label={t('grid.formula.suggestions')}
            hidden={!showList}
            className="absolute z-30 mt-1 max-h-60 w-full overflow-auto rounded-md border bg-popover p-1 text-sm shadow-md"
          >
            {items.map((s, i) => (
              <div
                key={`${s.kind}:${s.label}`}
                id={`${id}-opt-${i}`}
                role="option"
                tabIndex={-1}
                aria-selected={i === sel}
                className={cn(
                  'flex cursor-pointer items-baseline gap-2 rounded px-2 py-1 pointer-coarse:py-3',
                  i === sel && 'bg-accent',
                )}
                onMouseDown={(e) => {
                  e.preventDefault()
                  insert(s)
                }}
              >
                <span className="font-mono">{s.label}</span>
                <span className="truncate text-xs text-muted-foreground">
                  {s.doc ? s.doc.description : t('grid.formula.column')}
                </span>
              </div>
            ))}
          </div>
        </div>
        <Button type="button" onClick={submit} disabled={!canAdd}>
          <Plus aria-hidden="true" />
          {t('grid.formula.add')}
        </Button>
        <Dialog open={browse} onOpenChange={setBrowse}>
          <DialogTrigger asChild>
            <Button type="button" variant="outline" aria-label={t('grid.formula.helpHint')}>
              <BookOpen aria-hidden="true" />
              {t('grid.formula.help')}
            </Button>
          </DialogTrigger>
          <FunctionBrowser
            docs={docs}
            onPick={(f) => {
              setText((x) => `${x}${f.name}(`)
              setBrowse(false)
              requestAnimationFrame(() => inputRef.current?.focus())
            }}
          />
        </Dialog>
      </div>
      <div id={`${id}-help`} className="min-h-10 space-y-0.5 text-xs" aria-live="polite">
        {status?.ok === false && (
          <p className="text-destructive">
            {status.message}
            {status.position !== undefined &&
              ` (${t('grid.formula.position', { position: status.position + 1 })})`}
          </p>
        )}
        {doc ? (
          <p className="text-muted-foreground">
            <Signature doc={doc} arg={call?.arg ?? 0} />
            <span className="block">
              {doc.description} {t('grid.formula.example')}:{' '}
              <code className="font-mono">{doc.example}</code>
            </span>
          </p>
        ) : (
          nameTaken && <p className="text-destructive">{t('grid.formula.nameTaken')}</p>
        )}
        {check && remote?.text === text && remote.explanation && (
          <p className="text-muted-foreground">{remote.explanation}</p>
        )}
        {status?.ok && !doc && <p className="text-muted-foreground">{t('grid.formula.valid')}</p>}
      </div>
    </div>
  )
}

function FunctionBrowser({ docs, onPick }: { docs: readonly FnDoc[]; onPick: (f: FnDoc) => void }) {
  const { t } = useTranslation()
  const [q, setQ] = useState('')
  const groups = useMemo(() => {
    const m = new Map<FnCategory, FnDoc[]>()
    for (const f of docs) {
      if (q && !`${f.name} ${f.description}`.toLowerCase().includes(q.toLowerCase())) continue
      m.set(f.category, [...(m.get(f.category) ?? []), f])
    }
    return [...m]
  }, [q, docs])
  return (
    <DialogContent className="max-h-[80dvh] overflow-auto sm:max-w-2xl">
      <DialogHeader>
        <DialogTitle>{t('grid.formula.help')}</DialogTitle>
        <DialogDescription>{t('grid.formula.helpHint')}</DialogDescription>
      </DialogHeader>
      <Input
        value={q}
        onChange={(e) => {
          setQ(e.target.value)
        }}
        aria-label={t('grid.formula.help')}
        type="search"
      />
      {groups.map(([cat, fns]) => (
        <section key={cat} aria-label={t(`grid.functionCategory.${cat}`)}>
          <h3 className="mb-1 text-sm font-semibold">{t(`grid.functionCategory.${cat}`)}</h3>
          <ul className="space-y-1">
            {fns.map((f) => (
              <li key={f.name}>
                <button
                  type="button"
                  className="w-full rounded px-2 py-1 text-left hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
                  onClick={() => {
                    onPick(f)
                  }}
                >
                  <code className="font-mono text-xs">{f.signature}</code>
                  <span className="block text-xs text-muted-foreground">
                    {f.description} <code className="font-mono">{f.example}</code>
                  </span>
                </button>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </DialogContent>
  )
}
