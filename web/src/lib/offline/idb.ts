// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import type { KeyValue, StoreName } from './snapshot-store'

const DB_NAME = 'kpivia-offline'
const STORES: StoreName[] = ['meta', 'snapshots']

/** True where IndexedDB and Web Crypto exist; otherwise nothing is stored. */
export function offlineSupported(): boolean {
  return (
    typeof indexedDB !== 'undefined' &&
    typeof (globalThis.crypto as Crypto | undefined)?.subtle !== 'undefined'
  )
}

function request<T>(req: IDBRequest<T>): Promise<T> {
  return new Promise((resolve, reject) => {
    req.onsuccess = () => {
      resolve(req.result)
    }
    req.onerror = () => {
      reject(req.error ?? new Error('IndexedDB request failed'))
    }
  })
}

function openDb(factory: IDBFactory, onClosed: () => void): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const req = factory.open(DB_NAME, 1)
    req.onupgradeneeded = () => {
      for (const name of STORES) req.result.createObjectStore(name)
    }
    req.onsuccess = () => {
      const opened = req.result
      // Let deleteDatabase (sign-out) go ahead instead of waiting for this handle.
      opened.onversionchange = () => {
        opened.close()
        onClosed()
      }
      resolve(opened)
    }
    req.onerror = () => {
      reject(req.error ?? new Error('IndexedDB open failed'))
    }
  })
}

/** The IndexedDB database as a KeyValue. */
export function indexedDbKeyValue(factory: IDBFactory = indexedDB): KeyValue {
  let db: Promise<IDBDatabase> | undefined
  const store = async (name: StoreName, mode: IDBTransactionMode) =>
    (await (db ??= openDb(factory, () => (db = undefined))))
      .transaction(name, mode)
      .objectStore(name)
  return {
    get: async (s, key) => (await request((await store(s, 'readonly')).get(key))) as unknown,
    put: async (s, key, value) => {
      await request((await store(s, 'readwrite')).put(value, key))
    },
    delete: async (s, key) => {
      await request((await store(s, 'readwrite')).delete(key))
    },
    clear: async (s) => {
      await request((await store(s, 'readwrite')).clear())
    },
    keys: async (s) => (await request((await store(s, 'readonly')).getAllKeys())).map(String),
  }
}

/**
 * Deletes the whole database: every snapshot and the key. Called on sign-out
 * and when a session ends, so nothing stays readable afterwards.
 */
export function clearOfflineData(factory?: IDBFactory): Promise<void> {
  const f = factory ?? (typeof indexedDB === 'undefined' ? undefined : indexedDB)
  if (!f) return Promise.resolve()
  return new Promise((resolve) => {
    const req = f.deleteDatabase(DB_NAME)
    // Resolve either way: a blocked delete finishes once other tabs close their handle.
    req.onsuccess = () => {
      resolve()
    }
    req.onerror = () => {
      resolve()
    }
    req.onblocked = () => {
      resolve()
    }
  })
}
