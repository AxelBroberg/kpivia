// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

import { describe, expect, it } from 'vitest'

import { parseConnectionString } from './connection-string'

describe('parseConnectionString', () => {
  it('reads every part of a database URL', () => {
    expect(
      parseConnectionString(' postgres://bi:p%40ss@db.internal:5433/shop?sslmode=disable '),
    ).toEqual({
      host: 'db.internal',
      port: '5433',
      database: 'shop',
      username: 'bi',
      password: 'p@ss',
      tlsMode: 'disable',
    })
  })

  it('reads a JDBC URL with the login in the query', () => {
    expect(parseConnectionString('jdbc:mysql://db/shop?user=bi&password=x')).toMatchObject({
      host: 'db',
      database: 'shop',
      username: 'bi',
      password: 'x',
    })
  })

  it('leaves host names alone', () => {
    expect(parseConnectionString('db.internal')).toBeUndefined()
    expect(parseConnectionString('localhost:5432')).toBeUndefined()
  })
})
