// MarkGo Web PWA Service Worker
// 策略：静态资源缓存优先 + 页面导航网络优先回退缓存；所有 /api/ 与 SSE 请求严格直连不缓存。
const CACHE_NAME = 'markgo-pwa-v1'
const SHELL_URLS = ['/', '/manifest.webmanifest', '/icons/icon-192.png', '/icons/icon-512.png']

self.addEventListener('install', (event) => {
  event.waitUntil(
    caches
      .open(CACHE_NAME)
      .then((cache) => cache.addAll(SHELL_URLS))
      .then(() => self.skipWaiting())
  )
})

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE_NAME).map((k) => caches.delete(k))))
      .then(() => self.clients.claim())
  )
})

self.addEventListener('fetch', (event) => {
  const req = event.request
  if (req.method !== 'GET') return

  const url = new URL(req.url)
  if (url.origin !== self.location.origin) return

  // API、SSE、用户附件与主题资源直连网络，不经过缓存
  if (url.pathname.startsWith('/api/') || url.pathname.startsWith('/__markgo_')) return

  // 页面导航：网络优先，离线时回退到缓存的应用壳
  if (req.mode === 'navigate') {
    event.respondWith(
      fetch(req)
        .then((res) => {
          if (res.ok) {
            const copy = res.clone()
            void caches.open(CACHE_NAME).then((c) => c.put('/', copy))
          }
          return res
        })
        .catch(() => caches.match('/'))
    )
    return
  }

  // 构建产物（带内容哈希的 /assets/*）与图标：缓存优先
  if (url.pathname.startsWith('/assets/') || url.pathname.startsWith('/icons/')) {
    event.respondWith(
      caches.match(req).then((hit) => {
        if (hit) return hit
        return fetch(req).then((res) => {
          if (res.ok) {
            const copy = res.clone()
            void caches.open(CACHE_NAME).then((c) => c.put(req, copy))
          }
          return res
        })
      })
    )
  }
})
