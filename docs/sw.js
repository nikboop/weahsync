// Сервис-воркер Weahsync: хранит страницу приложения в телефоне, чтобы оно
// открывалось без интернета и без читалки. При открытии с интернетом в фоне
// подтягивает свежую версию: она покажется при следующем открытии.
const CACHE = 'weahsync-shell-1';
const SHELL = ['./', 'manifest.webmanifest', 'icon-180.png', 'icon-192.png', 'icon-512.png'];

self.addEventListener('install', (event) => {
  event.waitUntil(caches.open(CACHE).then((c) => c.addAll(SHELL)).then(() => self.skipWaiting()));
});

self.addEventListener('activate', (event) => {
  event.waitUntil(
    caches.keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim())
  );
});

self.addEventListener('fetch', (event) => {
  const req = event.request;
  if (req.method !== 'GET' || new URL(req.url).origin !== self.location.origin) return;
  event.respondWith(
    caches.open(CACHE).then((cache) =>
      cache.match(req, { ignoreSearch: true }).then((hit) => {
        const fresh = fetch(req).then((res) => {
          if (res && res.ok) cache.put(req, res.clone());
          return res;
        });
        // Есть сохранённая копия — отдаём её сразу, сеть только обновляет запас.
        if (hit) {
          fresh.catch(() => {});
          return hit;
        }
        return fresh;
      })
    )
  );
});
