// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/**
 * Encrypted offline dashboard snapshots (ADR-0030).
 *
 * A snapshot is the data of one dashboard at one point in time. It is
 * encrypted with AES-GCM under a non-extractable key that is created for one
 * sign-in (the "binding") and kept next to the data, so script can use the key
 * but never read it out. A different binding, sign-out, or an expired or
 * tampered record leaves nothing readable: the record is deleted.
 *
 * The storage is injected (IndexedDB in the app, a Map in tests).
 */

/** The two object stores, as a minimal async key-value interface. */
export interface KeyValue {
  get(store: StoreName, key: string): Promise<unknown>
  put(store: StoreName, key: string, value: unknown): Promise<void>
  delete(store: StoreName, key: string): Promise<void>
  clear(store: StoreName): Promise<void>
  keys(store: StoreName): Promise<string[]>
}

export type StoreName = 'meta' | 'snapshots'

interface KeyRecord {
  binding: string
  key: CryptoKey
}

interface SnapshotRecord {
  iv: Uint8Array<ArrayBuffer>
  data: ArrayBuffer
  /** In the clear only so expired records can be purged without decrypting. */
  expiresAt: number
}

interface Sealed<T> {
  savedAt: number
  expiresAt: number
  payload: T
}

export interface Snapshot<T> {
  id: string
  savedAt: number
  payload: T
}

const KEY = 'key'
const encoder = new TextEncoder()
const decoder = new TextDecoder()

export class SnapshotStore {
  private readonly kv: KeyValue
  private readonly key: CryptoKey
  private readonly subtle: SubtleCrypto
  private readonly now: () => number

  private constructor(kv: KeyValue, key: CryptoKey, subtle: SubtleCrypto, now: () => number) {
    this.kv = kv
    this.key = key
    this.subtle = subtle
    this.now = now
  }

  /**
   * Opens the store for one sign-in. When the binding differs from the one the
   * key was made for (another user, another session) every snapshot and the
   * old key are discarded first.
   */
  static async open(
    kv: KeyValue,
    binding: string,
    subtle: SubtleCrypto = globalThis.crypto.subtle,
    now: () => number = Date.now,
  ): Promise<SnapshotStore> {
    const existing = (await kv.get('meta', KEY)) as KeyRecord | undefined
    if (existing?.binding === binding) {
      return new SnapshotStore(kv, existing.key, subtle, now)
    }
    await kv.clear('snapshots')
    const key = await subtle.generateKey({ name: 'AES-GCM', length: 256 }, false, [
      'encrypt',
      'decrypt',
    ])
    await kv.put('meta', KEY, { binding, key } satisfies KeyRecord)
    return new SnapshotStore(kv, key, subtle, now)
  }

  /**
   * Opens the store with the key that is already there, for reading while
   * offline when no session can be checked. Undefined when there is no key,
   * which is the case after sign-out.
   */
  static async openExisting(
    kv: KeyValue,
    subtle: SubtleCrypto = globalThis.crypto.subtle,
    now: () => number = Date.now,
  ): Promise<SnapshotStore | undefined> {
    const existing = (await kv.get('meta', KEY)) as KeyRecord | undefined
    return existing?.key ? new SnapshotStore(kv, existing.key, subtle, now) : undefined
  }

  /** Stores a snapshot that stays readable for `retentionMs`. */
  async save(id: string, payload: unknown, retentionMs: number): Promise<void> {
    const savedAt = this.now()
    const sealed: Sealed<unknown> = { savedAt, expiresAt: savedAt + retentionMs, payload }
    const iv = globalThis.crypto.getRandomValues(new Uint8Array(12))
    const data = await this.subtle.encrypt(
      // The id is authenticated, so a record cannot be moved to another id.
      { name: 'AES-GCM', iv, additionalData: encoder.encode(id) },
      this.key,
      encoder.encode(JSON.stringify(sealed)),
    )
    await this.kv.put('snapshots', id, {
      iv,
      data,
      expiresAt: sealed.expiresAt,
    } satisfies SnapshotRecord)
  }

  /** The snapshot, or undefined when there is none, it expired or it is damaged. */
  async load<T = unknown>(id: string): Promise<Snapshot<T> | undefined> {
    const rec = (await this.kv.get('snapshots', id)) as SnapshotRecord | undefined
    if (!rec) return undefined
    if (rec.expiresAt <= this.now()) {
      await this.kv.delete('snapshots', id)
      return undefined
    }
    try {
      const plain = await this.subtle.decrypt(
        { name: 'AES-GCM', iv: rec.iv, additionalData: encoder.encode(id) },
        this.key,
        rec.data,
      )
      const sealed = JSON.parse(decoder.decode(plain)) as Sealed<T>
      if (sealed.expiresAt <= this.now()) throw new Error('expired')
      return { id, savedAt: sealed.savedAt, payload: sealed.payload }
    } catch {
      await this.kv.delete('snapshots', id)
      return undefined
    }
  }

  /** Every readable snapshot, newest first. */
  async list<T>(): Promise<Snapshot<T>[]> {
    const out: Snapshot<T>[] = []
    for (const id of await this.kv.keys('snapshots')) {
      const s = await this.load<T>(id)
      if (s) out.push(s)
    }
    return out.sort((a, b) => b.savedAt - a.savedAt)
  }

  async remove(id: string): Promise<void> {
    await this.kv.delete('snapshots', id)
  }

  /** Deletes expired snapshots without decrypting them. */
  async purgeExpired(): Promise<void> {
    for (const id of await this.kv.keys('snapshots')) {
      const rec = (await this.kv.get('snapshots', id)) as SnapshotRecord | undefined
      if (rec && rec.expiresAt <= this.now()) await this.kv.delete('snapshots', id)
    }
  }
}
