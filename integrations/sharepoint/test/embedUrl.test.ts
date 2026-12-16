// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import assert from 'node:assert/strict'
import { test } from 'node:test'

import {
  buildEmbedUrl,
  clampHeight,
  filtersError,
  isValidResource,
  parseBaseUrl,
  parseContentRef,
} from '../src/webparts/kpiviaEmbed/embedUrl.ts'

const id = '0190f2f0-0000-7000-8000-0000000000d1'

test('the Kpivia address must be a plain https origin', () => {
  assert.equal(parseBaseUrl('https://bi.example.com'), 'https://bi.example.com')
  assert.equal(parseBaseUrl(' https://bi.example.com/ '), 'https://bi.example.com')
  assert.equal(parseBaseUrl('https://bi.example.com:8443'), 'https://bi.example.com:8443')
  for (const bad of ['', undefined, 'http://bi.example.com', 'https://bi.example.com/app', 'https://u:p@bi.example.com', 'https://bi.example.com?x=1', 'bi.example.com', 'javascript:alert(1)']) {
    assert.equal(parseBaseUrl(bad), undefined, String(bad))
  }
})

test('the content is found in an address or taken as an ID', () => {
  assert.equal(parseContentRef(id), id)
  assert.equal(parseContentRef(id.toUpperCase()), id)
  assert.equal(parseContentRef(`https://bi.example.com/dashboards/${id}`), id)
  assert.equal(parseContentRef(`https://bi.example.com/questions/${id}?tab=1#x`), id)
  for (const bad of ['', undefined, 'sales', 'https://bi.example.com/dashboards', `http://bi.example.com/dashboards/${id}`, `javascript:${id}`, 'x'.repeat(5000)]) {
    assert.equal(parseContentRef(bad), undefined, String(bad))
  }
})

test('the API resource is an application ID URI or a client ID', () => {
  const client = '7c1f2b0e-5c43-4f36-8a2a-3b2f6d6e9c10'
  assert.ok(isValidResource(`api://bi.example.com/${client}`))
  assert.ok(isValidResource(client))
  for (const bad of ['', undefined, 'api://bi.example.com', `https://bi.example.com/${client}`, `api://bi.example.com/${client}/x`, 'api://bi example.com/' + client]) {
    assert.equal(isValidResource(bad), false, String(bad))
  }
})

test('filters must be a JSON object of text values', () => {
  assert.equal(filtersError(''), undefined)
  assert.equal(filtersError('{"region":"EU"}'), undefined)
  for (const bad of ['nope', '[]', '"x"', 'null', '{"year":2026}', '{"a":{"b":"c"}}', 'x'.repeat(2000)]) {
    assert.ok(filtersError(bad), bad)
  }
})

test('the embed address carries the host origin and no secrets', () => {
  const host = 'https://contoso.sharepoint.com'
  const url = buildEmbedUrl({ kpiviaUrl: 'https://bi.example.com', contentType: 'dashboard', content: id, showTitle: false, filters: '{"region":"EU"}' }, host)
  assert.ok(url)
  const u = new URL(url)
  assert.equal(u.origin, 'https://bi.example.com')
  assert.equal(u.pathname, `/embed/dashboards/${id}`)
  assert.equal(u.searchParams.get('hostOrigin'), host)
  assert.equal(u.searchParams.get('title'), 'false')
  assert.equal(u.searchParams.get('filters'), '{"region":"EU"}')
  assert.deepEqual([...u.searchParams.keys()].sort(), ['filters', 'hostOrigin', 'title'])

  const q = buildEmbedUrl({ kpiviaUrl: 'https://bi.example.com', contentType: 'question', content: `https://bi.example.com/questions/${id}` }, host)
  assert.equal(new URL(q ?? '').pathname, `/embed/questions/${id}`)
  // Bad filters are left out rather than sent.
  assert.equal(new URL(buildEmbedUrl({ kpiviaUrl: 'https://bi.example.com', content: id, filters: 'nope' }, host) ?? '').searchParams.has('filters'), false)
})

test('incomplete settings give no address', () => {
  assert.equal(buildEmbedUrl({}, 'https://x.sharepoint.com'), undefined)
  assert.equal(buildEmbedUrl({ kpiviaUrl: 'http://bi.example.com', content: id }, 'https://x.sharepoint.com'), undefined)
  assert.equal(buildEmbedUrl({ kpiviaUrl: 'https://bi.example.com', content: 'nope' }, 'https://x.sharepoint.com'), undefined)
})

test('heights stay within bounds', () => {
  assert.equal(clampHeight(10, 600), 120)
  assert.equal(clampHeight(99999, 600), 4000)
  assert.equal(clampHeight('x', 600), 600)
  assert.equal(clampHeight(Number.NaN, 600), 600)
  assert.equal(clampHeight(333.4, 600), 333)
})
