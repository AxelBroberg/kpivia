// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/** Index access that fails loudly instead of yielding `undefined`. */
export function at<T>(a: ArrayLike<T> | Readonly<Record<string, T>>, i: number | string): T {
  const v = (a as Record<string | number, T | undefined>)[i]
  if (v === undefined) throw new Error('index out of range')
  return v
}

/** Unwraps a lookup result (Map.get, find, optional members) that is known to be present. */
export function must<T>(v: T | undefined | null): T {
  if (v === undefined || v === null) throw new Error('unexpected missing value')
  return v
}
