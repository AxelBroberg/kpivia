// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { ReactNode } from 'react'

import { safeUrl } from './safe-url'

/**
 * A small Markdown renderer for text cards. It builds React elements and
 * never sets HTML from the source, so raw HTML in the text is shown as plain
 * text. Links are limited to http(s), mailto and relative URLs.
 * Supported: headings, paragraphs, bullet and numbered lists, block quotes,
 * fenced code, bold, italic, inline code and links.
 */

const INLINE = /(`[^`]+`)|(\*\*[^*]+\*\*)|(\*[^*\s][^*]*\*)|(\[[^\]]+\]\([^)\s]+\))/

function inline(text: string, keyBase: string): ReactNode[] {
  const out: ReactNode[] = []
  let rest = text
  let n = 0
  while (rest.length > 0) {
    const m = INLINE.exec(rest)
    if (!m) {
      out.push(rest)
      break
    }
    if (m.index > 0) out.push(rest.slice(0, m.index))
    const token = m[0]
    const key = `${keyBase}-${String(n++)}`
    if (m[1]) {
      out.push(
        <code key={key} className="rounded bg-muted px-1 py-0.5 font-mono text-[0.9em]">
          {token.slice(1, -1)}
        </code>,
      )
    } else if (m[2]) {
      out.push(<strong key={key}>{inline(token.slice(2, -2), key)}</strong>)
    } else if (m[3]) {
      out.push(<em key={key}>{inline(token.slice(1, -1), key)}</em>)
    } else {
      const close = token.indexOf('](')
      const label = token.slice(1, close)
      const href = safeUrl(token.slice(close + 2, -1))
      out.push(
        href ? (
          <a
            key={key}
            href={href}
            target="_blank"
            rel="noopener noreferrer"
            className="text-brand underline underline-offset-2"
          >
            {label}
          </a>
        ) : (
          label
        ),
      )
    }
    rest = rest.slice(m.index + token.length)
  }
  return out
}

/** Renders Markdown source as safe React elements. */
export function Markdown({ source }: { source: string }) {
  const lines = source.replaceAll('\r\n', '\n').split('\n')
  const at = (n: number) => lines[n] ?? ''
  const blocks: ReactNode[] = []
  let i = 0
  const key = () => `b${String(blocks.length)}`

  while (i < lines.length) {
    const line = at(i)
    if (line.trim() === '') {
      i++
    } else if (line.startsWith('```')) {
      const code: string[] = []
      i++
      while (i < lines.length && !at(i).startsWith('```')) code.push(at(i++))
      i++
      blocks.push(
        <pre key={key()} className="overflow-x-auto rounded-md bg-muted p-3 font-mono text-xs">
          <code>{code.join('\n')}</code>
        </pre>,
      )
    } else if (/^#{1,3}\s/.test(line)) {
      const level = line.indexOf(' ')
      const content = inline(line.slice(level + 1), key())
      const cls = ['text-xl font-semibold', 'text-lg font-semibold', 'text-base font-semibold'][
        level - 1
      ]
      blocks.push(
        level === 1 ? (
          <h3 key={key()} className={cls}>
            {content}
          </h3>
        ) : level === 2 ? (
          <h4 key={key()} className={cls}>
            {content}
          </h4>
        ) : (
          <h5 key={key()} className={cls}>
            {content}
          </h5>
        ),
      )
      i++
    } else if (/^[-*]\s/.test(line) || /^\d+\.\s/.test(line)) {
      const ordered = /^\d+\./.test(line)
      const pattern = ordered ? /^\d+\.\s/ : /^[-*]\s/
      const items: ReactNode[] = []
      while (i < lines.length && pattern.test(at(i))) {
        items.push(
          <li key={`i${String(i)}`}>{inline(at(i).replace(pattern, ''), `l${String(i)}`)}</li>,
        )
        i++
      }
      blocks.push(
        ordered ? (
          <ol key={key()} className="list-decimal space-y-1 pl-5">
            {items}
          </ol>
        ) : (
          <ul key={key()} className="list-disc space-y-1 pl-5">
            {items}
          </ul>
        ),
      )
    } else if (line.startsWith('>')) {
      const quote: string[] = []
      while (i < lines.length && at(i).startsWith('>')) quote.push(at(i++).replace(/^>\s?/, ''))
      blocks.push(
        <blockquote key={key()} className="border-l-2 pl-3 text-muted-foreground">
          {inline(quote.join(' '), key())}
        </blockquote>,
      )
    } else {
      const para: string[] = []
      while (
        i < lines.length &&
        at(i).trim() !== '' &&
        !/^(#{1,3}\s|[-*]\s|\d+\.\s|>|```)/.test(at(i))
      ) {
        para.push(at(i++))
      }
      blocks.push(<p key={key()}>{inline(para.join(' '), key())}</p>)
    }
  }
  return <div className="space-y-3 text-sm">{blocks}</div>
}
