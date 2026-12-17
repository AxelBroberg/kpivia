// Kpivia service worker: caches the application shell only.
//
// It never caches API responses, credentials or any data: everything under
// /api/ goes straight to the network. Offline dashboard snapshots are a
// separate, opt-in, encrypted store in IndexedDB (see docs/adr/0036).
//
// Served from the site root with Cache-Control: no-cache so updates ship
// with the binary. Same-origin file because the CSP allows only 'self'.
const SHELL = 'kpivia-shell-v1'
const PRECACHE_STATIC = ['/favicon.svg', '/manifest.webmanifest', '/theme-init.js']
const PRECACHE = ['/', ...PRECACHE_STATIC]

// /precache.json (emitted by the build) lists the hashed files the shell and
// the saved-dashboards page need, so they open from a cold start offline. A
// file that fails to load does not stop the install; it is cached when used.
async function precache() {
  const cache = await caches.open(SHELL)
  await cache.addAll(PRECACHE)
  try {
    const list = await (await fetch('/precache.json', { cache: 'no-cache' })).json()
    await Promise.allSettled(list.filter((u) => u.startsWith('/assets/')).map((u) => cache.add(u)))
  } catch {
    // No list (development): runtime caching still works.
  }
}

self.addEventListener('install', (event) => {
  event.waitUntil(precache().then(() => self.skipWaiting()))
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== SHELL).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  )
})

self.addEventListener('fetch', (event) => {
  const req = event.request
  if (req.method !== 'GET') return
  const url = new URL(req.url)
  if (url.origin !== self.location.origin) return
  // Data and health endpoints are never cached.
  if (url.pathname.startsWith('/api/') || url.pathname === '/healthz' || url.pathname === '/readyz')
    return
  if (req.headers.has('authorization')) return

  if (req.mode === 'navigate') {
    // Network first so a deploy is seen at once; the cached shell opens the app offline.
    event.respondWith(
      fetch(req)
        .then((res) => {
          const type = res.headers.get('content-type') ?? ''
          if (res.ok && type.includes('text/html')) {
            const copy = res.clone()
            void caches.open(SHELL).then((c) => c.put('/', copy))
          }
          return res
        })
        .catch(() => caches.match('/').then((r) => r ?? Response.error())),
    )
    return
  }

  if (url.pathname.startsWith('/assets/')) {
    // Content-hashed and immutable: cache first.
    event.respondWith(
      // ignoreVary: module scripts send Origin, the precache request did not.
      caches.match(req, { ignoreVary: true }).then(
        (hit) =>
          hit ??
          fetch(req).then((res) => {
            if (res.ok) {
              const copy = res.clone()
              void caches.open(SHELL).then((c) => c.put(req, copy))
            }
            return res
          }),
      ),
    )
    return
  }

  // Other shell files (theme script, icons, manifest): network first, cached copy offline.
  if (PRECACHE_STATIC.includes(url.pathname)) {
    event.respondWith(
      fetch(req)
        .then((res) => {
          if (res.ok) {
            const copy = res.clone()
            void caches.open(SHELL).then((c) => c.put(req, copy))
          }
          return res
        })
        .catch(() => caches.match(req, { ignoreVary: true }).then((r) => r ?? Response.error())),
    )
  }
})
