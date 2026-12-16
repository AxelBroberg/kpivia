// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

/** A table name suggested by a file name: "Sales 2026.csv" → "sales_2026". */
export function tableNameFor(fileName: string): string {
  const base = fileName.replace(/\.[^.]*$/, '').toLowerCase()
  let name = base.replace(/[^a-z0-9_]+/g, '_').replace(/^_+|_+$/g, '')
  if (!name || /^[0-9]/.test(name)) name = `t_${name}`
  return name.slice(0, 63)
}
