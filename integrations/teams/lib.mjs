// SPDX-FileCopyrightText: 2026 Erik Axel Broberg
// SPDX-License-Identifier: AGPL-3.0-only

// Builds and validates the Kpivia Teams app package. No dependencies: it runs
// in CI and on an administrator's machine with Node 22 only.
import { readFileSync } from 'node:fs'
import { crc32 } from 'node:zlib'

const GUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i
const SEMVER = /^\d+\.\d+\.\d+$/
const HOST = /^(?=.{1,253}$)([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}(:\d{1,5})?$/

/** Values the template needs, from the options of build.mjs. */
export function resolveOptions(opts) {
  const url = new URL(opts.url ?? '')
  if (url.protocol !== 'https:' || url.username || url.password || url.search || url.hash || (url.pathname !== '/' && url.pathname !== '')) {
    throw new Error('--url must be the https base address of Kpivia, such as https://bi.example.com (no path, query or credentials)')
  }
  const base = url.origin
  return {
    KPIVIA_URL: base,
    KPIVIA_HOST: url.host,
    TEAMS_APP_ID: opts.appId ?? '',
    ENTRA_CLIENT_ID: opts.clientId ?? '',
    VERSION: opts.version ?? '1.0.0',
    DEVELOPER_NAME: opts.developer ?? 'Kpivia',
    PRIVACY_URL: opts.privacyUrl ?? `${base}/privacy`,
    TERMS_URL: opts.termsUrl ?? `${base}/terms`,
  }
}

/** Fills the template. Values are inserted into JSON strings, so they are escaped. */
export function renderManifest(template, values) {
  const text = template.replace(/\{\{([A-Z_]+)\}\}/g, (_, key) => {
    if (!(key in values)) throw new Error(`template needs {{${key}}}`)
    return JSON.stringify(String(values[key])).slice(1, -1)
  })
  return JSON.parse(text)
}

function pngSize(buffer) {
  const sig = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a])
  if (buffer.length < 24 || !buffer.subarray(0, 8).equals(sig) || buffer.toString('ascii', 12, 16) !== 'IHDR') return undefined
  return { width: buffer.readUInt32BE(16), height: buffer.readUInt32BE(20) }
}

/**
 * Checks the rules of the Teams app manifest (v1.17) that Teams enforces when
 * an app is uploaded, plus Kpivia's own: every address is https on the
 * declared domain, and the single sign-on resource is
 * api://<domain>/<client id>. Returns a list of problems; empty means valid.
 * The schema itself is not fetched, so CI works offline.
 */
export function validateManifest(m, icons = {}) {
  const errors = []
  const err = (msg) => errors.push(msg)
  const str = (v, max) => typeof v === 'string' && v.length > 0 && v.length <= max
  const https = (v) => {
    try {
      const u = new URL(v)
      return u.protocol === 'https:' && !u.username && !u.password && u.hostname.length > 0
    } catch {
      return false
    }
  }

  if (m.manifestVersion !== '1.17') err('manifestVersion must be 1.17')
  if (m.$schema !== 'https://developer.microsoft.com/en-us/json-schemas/teams/v1.17/MicrosoftTeams.schema.json') err('$schema must be the v1.17 schema')
  if (typeof m.version !== 'string' || !SEMVER.test(m.version)) err('version must look like 1.0.0')
  if (typeof m.id !== 'string' || !GUID.test(m.id)) err('id (the Teams app ID) must be a GUID')
  const dev = m.developer ?? {}
  if (!str(dev.name, 32)) err('developer.name must be 1 to 32 characters')
  for (const k of ['websiteUrl', 'privacyUrl', 'termsOfUseUrl']) if (!https(dev[k])) err(`developer.${k} must be an https address`)
  if (!str(m.name?.short, 30)) err('name.short must be 1 to 30 characters')
  if (!str(m.name?.full, 100)) err('name.full must be 1 to 100 characters')
  if (!str(m.description?.short, 80)) err('description.short must be 1 to 80 characters')
  if (!str(m.description?.full, 4000)) err('description.full must be 1 to 4000 characters')
  if (!/^#[0-9a-f]{6}$/i.test(m.accentColor ?? '')) err('accentColor must be like #4F46E5')

  for (const [kind, want] of [['color', 192], ['outline', 32]]) {
    const file = m.icons?.[kind]
    if (!str(file, 2048) || !/^[\w.-]+\.png$/.test(file)) {
      err(`icons.${kind} must name a .png file in the package`)
      continue
    }
    const size = icons[file] && pngSize(icons[file])
    if (!size) err(`icons.${kind} (${file}) is missing or not a PNG`)
    else if (size.width !== want || size.height !== want) err(`icons.${kind} must be ${want}x${want}, is ${size.width}x${size.height}`)
  }

  const domains = m.validDomains
  if (!Array.isArray(domains) || domains.length === 0 || domains.length > 16) err('validDomains must list 1 to 16 domains')
  else for (const d of domains) if (typeof d !== 'string' || !HOST.test(d)) err(`validDomains entry ${JSON.stringify(d)} must be a host name without scheme or path`)
  const allowed = new Set(Array.isArray(domains) ? domains : [])
  const onDomain = (v, what) => {
    if (!https(v)) return err(`${what} must be an https address`)
    if (!allowed.has(new URL(v).host)) err(`${what} is not on a domain in validDomains`)
  }

  const statics = m.staticTabs ?? []
  if (statics.length > 16) err('at most 16 staticTabs')
  const ids = new Set()
  for (const [i, t] of statics.entries()) {
    if (!str(t.entityId, 64) || ids.has(t.entityId)) err(`staticTabs[${i}].entityId must be unique, 1 to 64 characters`)
    ids.add(t.entityId)
    if (!str(t.name, 128)) err(`staticTabs[${i}].name must be 1 to 128 characters`)
    onDomain(t.contentUrl, `staticTabs[${i}].contentUrl`)
    if (t.websiteUrl !== undefined) onDomain(t.websiteUrl, `staticTabs[${i}].websiteUrl`)
    if (!Array.isArray(t.scopes) || t.scopes.some((s) => !['personal', 'team', 'groupChat'].includes(s))) err(`staticTabs[${i}].scopes is invalid`)
  }
  const configurable = m.configurableTabs ?? []
  if (configurable.length > 1) err('at most 1 configurableTabs')
  for (const [i, t] of configurable.entries()) {
    onDomain(t.configurationUrl, `configurableTabs[${i}].configurationUrl`)
    if (typeof t.canUpdateConfiguration !== 'boolean') err(`configurableTabs[${i}].canUpdateConfiguration must be true or false`)
    if (!Array.isArray(t.scopes) || t.scopes.length === 0 || t.scopes.some((s) => !['team', 'groupChat'].includes(s))) err(`configurableTabs[${i}].scopes must be team and/or groupChat`)
  }
  if (statics.length + configurable.length === 0) err('the app needs at least one tab')

  const info = m.webApplicationInfo
  if (!info || typeof info.id !== 'string' || !GUID.test(info.id)) err('webApplicationInfo.id (the Entra client ID) must be a GUID')
  else {
    const hosts = [...allowed]
    if (typeof info.resource !== 'string' || !hosts.some((h) => info.resource === `api://${h}/${info.id}`)) {
      err('webApplicationInfo.resource must be api://<validDomain>/<client id>')
    }
  }
  if (m.permissions !== undefined && (!Array.isArray(m.permissions) || m.permissions.some((p) => !['identity', 'messageTeamMembers'].includes(p)))) err('permissions may only contain identity and messageTeamMembers')
  for (const k of ['bots', 'composeExtensions', 'connectors', 'devicePermissions']) if (m[k] !== undefined) err(`${k} is not used by Kpivia and must not be set`)
  return errors
}

/** A zip archive with stored (uncompressed) entries: all Teams needs. */
export function zip(files) {
  const parts = []
  const central = []
  let offset = 0
  const date = 0x5821 // 2024-01-01, so that packages are reproducible
  for (const [name, data] of Object.entries(files)) {
    const nameBuf = Buffer.from(name)
    const crc = crc32(data)
    const local = Buffer.alloc(30)
    local.writeUInt32LE(0x04034b50, 0)
    local.writeUInt16LE(20, 4)
    local.writeUInt16LE(0x0800, 6) // UTF-8 names
    local.writeUInt16LE(0, 8) // stored
    local.writeUInt16LE(0, 10)
    local.writeUInt16LE(date, 12)
    local.writeUInt32LE(crc, 14)
    local.writeUInt32LE(data.length, 18)
    local.writeUInt32LE(data.length, 22)
    local.writeUInt16LE(nameBuf.length, 26)
    parts.push(local, nameBuf, data)
    const c = Buffer.alloc(46)
    c.writeUInt32LE(0x02014b50, 0)
    c.writeUInt16LE(20, 4)
    c.writeUInt16LE(20, 6)
    c.writeUInt16LE(0x0800, 8)
    c.writeUInt16LE(0, 10)
    c.writeUInt16LE(0, 12)
    c.writeUInt16LE(date, 14)
    c.writeUInt32LE(crc, 16)
    c.writeUInt32LE(data.length, 20)
    c.writeUInt32LE(data.length, 24)
    c.writeUInt16LE(nameBuf.length, 28)
    c.writeUInt32LE(offset, 42)
    central.push(c, nameBuf)
    offset += local.length + nameBuf.length + data.length
  }
  const centralBuf = Buffer.concat(central)
  const end = Buffer.alloc(22)
  end.writeUInt32LE(0x06054b50, 0)
  end.writeUInt16LE(Object.keys(files).length, 8)
  end.writeUInt16LE(Object.keys(files).length, 10)
  end.writeUInt32LE(centralBuf.length, 12)
  end.writeUInt32LE(offset, 16)
  return Buffer.concat([...parts, centralBuf, end])
}

export function readIcons(dir, manifest) {
  const icons = {}
  for (const file of Object.values(manifest.icons ?? {})) {
    try {
      icons[file] = readFileSync(`${dir}/${file}`)
    } catch {
      // reported by validateManifest
    }
  }
  return icons
}
