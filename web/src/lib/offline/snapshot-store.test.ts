// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { type KeyValue, type StoreName, SnapshotStore } from './snapshot-store'

function memory(): KeyValue & { stores: Record<StoreName, Map<string, unknown>> } {
  const stores = { meta: new Map<string, unknown>(), snapshots: new Map<string, unknown>() }
  return {
    stores,
    get: (s, k) => Promise.resolve(stores[s].get(k)),
    put: (s, k, v) => {
      stores[s].set(k, v)
      return Promise.resolve()
    },
    delete: (s, k) => {
      stores[s].delete(k)
      return Promise.resolve()
    },
    clear: (s) => {
      stores[s].clear()
      return Promise.resolve()
    },
    keys: (s) => Promise.resolve([...stores[s].keys()]),
  }
}

const subtle = globalThis.crypto.subtle
const HOUR = 3_600_000

describe('SnapshotStore', () => {
  it('round-trips a snapshot with its timestamp', async () => {
    const kv = memory()
    const store = await SnapshotStore.open(kv, 'u1:s1', subtle, () => 1000)
    await store.save('d1', { name: 'Sales', n: 42 }, HOUR)
    expect(await store.load('d1')).toEqual({
      id: 'd1',
      savedAt: 1000,
      payload: { name: 'Sales', n: 42 },
    })
  })

  it('never stores the data or the key in the clear', async () => {
    const kv = memory()
    const store = await SnapshotStore.open(kv, 'u1:s1', subtle)
    await store.save('d1', { secret: 'Quarterly revenue 9999' }, HOUR)
    const rec = kv.stores.snapshots.get('d1') as { data: ArrayBuffer }
    expect(new TextDecoder().decode(rec.data)).not.toContain('Quarterly')
    const key = (kv.stores.meta.get('key') as { key: CryptoKey }).key
    expect(key.extractable).toBe(false)
    await expect(subtle.exportKey('raw', key)).rejects.toThrow()
  })

  it('discards everything when the sign-in changes', async () => {
    const kv = memory()
    const first = await SnapshotStore.open(kv, 'u1:s1', subtle)
    await first.save('d1', { a: 1 }, HOUR)
    const second = await SnapshotStore.open(kv, 'u1:s2', subtle)
    expect(await second.load('d1')).toBeUndefined()
    expect(kv.stores.snapshots.size).toBe(0)
  })

  it('keeps snapshots for the same sign-in across opens', async () => {
    const kv = memory()
    await (await SnapshotStore.open(kv, 'u1:s1', subtle)).save('d1', { a: 1 }, HOUR)
    const again = await SnapshotStore.open(kv, 'u1:s1', subtle)
    expect((await again.load<{ a: number }>('d1'))?.payload.a).toBe(1)
  })

  it('deletes a snapshot after the retention period', async () => {
    const kv = memory()
    let now = 0
    const store = await SnapshotStore.open(kv, 'u1:s1', subtle, () => now)
    await store.save('d1', { a: 1 }, HOUR)
    now = HOUR - 1
    expect(await store.load('d1')).toBeDefined()
    now = HOUR
    expect(await store.load('d1')).toBeUndefined()
    expect(kv.stores.snapshots.has('d1')).toBe(false)
  })

  it('purges expired snapshots without decrypting', async () => {
    const kv = memory()
    let now = 0
    const store = await SnapshotStore.open(kv, 'u1:s1', subtle, () => now)
    await store.save('old', { a: 1 }, HOUR)
    now = 2 * HOUR
    await store.save('new', { a: 2 }, HOUR)
    await store.purgeExpired()
    expect(await kv.keys('snapshots')).toEqual(['new'])
  })

  it('rejects a record moved to another id, or altered, and deletes it', async () => {
    const kv = memory()
    const store = await SnapshotStore.open(kv, 'u1:s1', subtle)
    await store.save('d1', { a: 1 }, HOUR)
    kv.stores.snapshots.set('d2', kv.stores.snapshots.get('d1'))
    expect(await store.load('d2')).toBeUndefined()
    expect(kv.stores.snapshots.has('d2')).toBe(false)

    const rec = kv.stores.snapshots.get('d1') as { data: ArrayBuffer }
    const bytes = new Uint8Array(rec.data)
    bytes.set([(bytes[0] ?? 0) ^ 0xff])
    expect(await store.load('d1')).toBeUndefined()
  })

  it('lists readable snapshots newest first', async () => {
    const kv = memory()
    let now = 1
    const store = await SnapshotStore.open(kv, 'u1:s1', subtle, () => now)
    await store.save('a', 1, HOUR)
    now = 5
    await store.save('b', 2, HOUR)
    expect((await store.list<number>()).map((s) => s.id)).toEqual(['b', 'a'])
  })
})
