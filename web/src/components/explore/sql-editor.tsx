// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { autocompletion, closeBrackets, completionKeymap } from '@codemirror/autocomplete'
import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
import {
  MSSQL,
  MySQL,
  PostgreSQL,
  SQLite,
  StandardSQL,
  sql,
  type SQLDialect,
} from '@codemirror/lang-sql'
import {
  HighlightStyle,
  bracketMatching,
  defaultHighlightStyle,
  indentOnInput,
  syntaxHighlighting,
} from '@codemirror/language'
import { Compartment, EditorState, Prec } from '@codemirror/state'
import {
  EditorView,
  drawSelection,
  highlightActiveLine,
  highlightSpecialChars,
  keymap,
  lineNumbers,
  placeholder,
} from '@codemirror/view'
import { tags as t } from '@lezer/highlight'
import { useEffect, useRef } from 'react'

import type { CatalogTable } from '@/api/sql'

import { buildSchema } from './sql-schema'

export interface SqlEditorProps {
  value: string
  onChange: (value: string) => void
  /** Called with the selected text ("" when nothing is selected) whenever it changes. */
  onSelectionChange?: (selected: string) => void
  /** Cmd/Ctrl+Enter. */
  onRun?: () => void
  /** Connector kind, which picks the SQL dialect for highlighting and keywords. */
  kind?: string
  tables?: readonly CatalogTable[]
  ariaLabel: string
  placeholder?: string
}

function dialectFor(kind: string | undefined): SQLDialect {
  switch (kind) {
    case 'postgres':
    case 'duckdb':
      return PostgreSQL
    case 'mysql':
      return MySQL
    case 'mssql':
      return MSSQL
    case 'sqlite':
      return SQLite
    default:
      return StandardSQL
  }
}

const editorTheme = EditorView.theme({
  '&': {
    color: 'var(--foreground)',
    backgroundColor: 'var(--card)',
    // 16px on touch screens: Safari zooms the page into smaller fields.
    fontSize: 'var(--editor-font-size, 0.8125rem)',
    height: '100%',
  },
  '&.cm-focused': { outline: '2px solid var(--ring)', outlineOffset: '-1px' },
  '.cm-scroller': {
    fontFamily: 'ui-monospace, SFMono-Regular, Menlo, Consolas, monospace',
    lineHeight: '1.5',
    overflow: 'auto',
  },
  '.cm-content': { caretColor: 'var(--foreground)', padding: '8px 0' },
  '.cm-cursor': { borderLeftColor: 'var(--foreground)' },
  '.cm-gutters': {
    backgroundColor: 'var(--muted)',
    color: 'var(--muted-foreground)',
    border: 'none',
  },
  '.cm-activeLine': { backgroundColor: 'color-mix(in oklab, var(--accent) 60%, transparent)' },
  '.cm-activeLineGutter': { backgroundColor: 'var(--accent)' },
  '.cm-selectionBackground, &.cm-focused .cm-selectionBackground': {
    backgroundColor: 'color-mix(in oklab, var(--ring) 30%, transparent)',
  },
  '.cm-placeholder': { color: 'var(--muted-foreground)' },
  '.cm-tooltip': {
    backgroundColor: 'var(--card)',
    color: 'var(--foreground)',
    border: '1px solid var(--border)',
    borderRadius: '6px',
  },
  '.cm-tooltip-autocomplete ul li[aria-selected]': {
    backgroundColor: 'var(--accent)',
    color: 'var(--accent-foreground)',
  },
  '.cm-completionDetail': { color: 'var(--muted-foreground)', marginLeft: '0.75em' },
})

/** Token colours from the chart palette, which is validated for contrast in both themes. */
const highlight = HighlightStyle.define([
  { tag: [t.keyword, t.operatorKeyword], color: 'var(--chart-7)', fontWeight: '600' },
  { tag: [t.string, t.special(t.string)], color: 'var(--chart-3)' },
  { tag: [t.number, t.bool, t.null], color: 'var(--chart-2)' },
  { tag: [t.lineComment, t.blockComment], color: 'var(--muted-foreground)', fontStyle: 'italic' },
  { tag: [t.typeName, t.standard(t.name)], color: 'var(--chart-1)' },
  { tag: t.invalid, color: 'var(--destructive)' },
])

/**
 * CodeMirror 6 SQL editor. It lives inside a shadow root: CodeMirror injects
 * its styles at runtime, which the strict Content-Security-Policy
 * (`style-src 'self'`) blocks in a document, but allows as constructable
 * stylesheets adopted by a shadow root.
 */
export default function SqlEditor({
  value,
  onChange,
  onSelectionChange,
  onRun,
  kind,
  tables,
  ariaLabel,
  placeholder: placeholderText,
}: SqlEditorProps) {
  const hostRef = useRef<HTMLDivElement>(null)
  const viewRef = useRef<EditorView | null>(null)
  const language = useRef(new Compartment())
  const callbacks = useRef({ onChange, onSelectionChange, onRun })
  useEffect(() => {
    callbacks.current = { onChange, onSelectionChange, onRun }
  })

  useEffect(() => {
    const host = hostRef.current
    if (!host) return
    const shadow = host.shadowRoot ?? host.attachShadow({ mode: 'open' })
    const view = new EditorView({
      root: shadow,
      parent: shadow,
      state: EditorState.create({
        doc: value,
        extensions: [
          lineNumbers(),
          highlightSpecialChars(),
          history(),
          drawSelection(),
          indentOnInput(),
          bracketMatching(),
          closeBrackets(),
          highlightActiveLine(),
          EditorView.lineWrapping,
          syntaxHighlighting(highlight),
          syntaxHighlighting(defaultHighlightStyle, { fallback: true }),
          autocompletion(),
          placeholderText ? placeholder(placeholderText) : [],
          language.current.of(
            sql({ dialect: dialectFor(kind), schema: buildSchema(tables ?? []) }),
          ),
          Prec.highest(
            keymap.of([
              {
                key: 'Mod-Enter',
                run: () => {
                  callbacks.current.onRun?.()
                  return true
                },
              },
            ]),
          ),
          // Tab is left alone so that keyboard users can move focus on.
          keymap.of([...completionKeymap, ...historyKeymap, ...defaultKeymap]),
          EditorView.contentAttributes.of({
            'aria-label': ariaLabel,
            'aria-multiline': 'true',
            // iPadOS would otherwise capitalise, "correct" and underline SQL.
            autocapitalize: 'off',
            autocorrect: 'off',
            spellcheck: 'false',
            enterkeyhint: 'enter',
          }),
          editorTheme,
          EditorView.updateListener.of((update) => {
            if (update.docChanged) callbacks.current.onChange(update.state.doc.toString())
            if (update.selectionSet || update.docChanged) {
              const { from, to } = update.state.selection.main
              callbacks.current.onSelectionChange?.(update.state.sliceDoc(from, to))
            }
          }),
        ],
      }),
    })
    viewRef.current = view
    return () => {
      view.destroy()
      viewRef.current = null
    }
    // The editor is created once; later props are applied by the effects below.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [])

  // Dialect and schema changes reconfigure the language without losing the document.
  useEffect(() => {
    viewRef.current?.dispatch({
      effects: language.current.reconfigure(
        sql({ dialect: dialectFor(kind), schema: buildSchema(tables ?? []) }),
      ),
    })
  }, [kind, tables])

  // Programmatic changes (history, snippets, formatting) replace the document.
  useEffect(() => {
    const view = viewRef.current
    if (view && view.state.doc.toString() !== value) {
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: value } })
    }
  }, [value])

  return <div ref={hostRef} className="h-full min-h-48 overflow-hidden rounded-md border" />
}
