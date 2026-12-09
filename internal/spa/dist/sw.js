// Calibre-Web Automated NextGen - Progressive Web App Service Worker
const CACHE_STATIC = 'cwa-static-v2026-04';
const CACHE_COVERS = 'cwa-covers-v1';
const CACHE_BOOKS = 'cwa-books-v1';
const CACHE_API = 'cwa-api-v1';

const STATIC_SHELL = [
  '/manifest.webmanifest',
  '/manifest.json',
  '/favicon.svg',
  '/static/js/libs/epub.min.js',
  '/static/js/compress/jszip_epub.min.js',
  '/static/js/libs/jquery.min.js'
];

self.addEventListener('install', event => {
  self.skipWaiting();
  event.waitUntil(
    caches.open(CACHE_STATIC).then(cache => {
      return cache.addAll(STATIC_SHELL).catch(err => {
        console.warn('[SW] Falha parcial no pré-cache estático:', err);
      });
    })
  );
});

self.addEventListener('activate', event => {
  event.waitUntil(
    Promise.all([
      self.clients.claim(),
      caches.keys().then(keys => {
        return Promise.all(
          keys.filter(k => ![CACHE_STATIC, CACHE_COVERS, CACHE_BOOKS, CACHE_API].includes(k))
              .map(k => {
                console.log('[SW] Apagando cache legada:', k);
                return caches.delete(k);
              })
        );
      })
    ])
  );
});

self.addEventListener('fetch', event => {
  const req = event.request;
  const url = new URL(req.url);

  // Apenas gere requisições GET do mesmo host (ignora rotas de autenticação)
  if (
    req.method !== 'GET' ||
    url.origin !== self.location.origin ||
    url.pathname === '/login' ||
    url.pathname === '/register' ||
    url.pathname === '/logout' ||
    url.pathname.startsWith('/auth/') ||
    url.pathname.startsWith('/login/') ||
    url.pathname.startsWith('/oauth/')
  ) {
    return;
  }

  // 1. Capas (/cover/*) -> Stale-While-Revalidate com suporte a cache-busting (?t=)
  if (url.pathname.startsWith('/cover/')) {
    event.respondWith(
      caches.open(CACHE_COVERS).then(async cache => {
        const cached = await cache.match(req, { ignoreSearch: true });
        const fetchPromise = fetch(req).then(networkResp => {
          if (networkResp && networkResp.status === 200) {
            cache.put(req, networkResp.clone());
          }
          return networkResp;
        }).catch(() => null);

        if (cached) {
          // Devolve cache imediatamente mas atualiza em segundo plano
          return cached;
        }
        const networkResp = await fetchPromise;
        if (networkResp) return networkResp;
        return new Response('', { status: 404, statusText: 'Offline cover not found' });
      })
    );
    return;
  }

  // 2. Livro EPUB (/show/*) e Leitor (/read/*) -> Cache Storage para leitura 100% offline
  if (url.pathname.startsWith('/show/') || url.pathname.startsWith('/read/')) {
    event.respondWith(
      caches.open(CACHE_BOOKS).then(async cache => {
        const cached = await cache.match(req, { ignoreSearch: true });
        if (cached) {
          fetch(req).then(networkResp => {
            if (networkResp && networkResp.status === 200) {
              cache.put(req, networkResp);
            }
          }).catch(() => {});
          return cached;
        }
        try {
          const networkResp = await fetch(req);
          if (networkResp && networkResp.status === 200) {
            cache.put(req, networkResp.clone());
          }
          return networkResp;
        } catch (err) {
          if (cached) return cached;
          throw err;
        }
      })
    );
    return;
  }

  // 3. API de Livros (/api/books) -> Network-First com Fallback de Cache
  if (url.pathname === '/api/books') {
    event.respondWith(
      fetch(req).then(async networkResp => {
        if (networkResp && networkResp.status === 200) {
          const cache = await caches.open(CACHE_API);
          cache.put(req, networkResp.clone());
        }
        return networkResp;
      }).catch(async () => {
        const cache = await caches.open(CACHE_API);
        const cached = await cache.match(req, { ignoreSearch: true });
        if (cached) return cached;
        return new Response(JSON.stringify({ items: [], total: 0, offline: true }), {
          headers: { 'Content-Type': 'application/json' }
        });
      })
    );
    return;
  }

  // 4. Navegações gerais SPA ('/' e req.mode === 'navigate') -> Network-First (SEMPRE obtém a versão mais recente quando online)
  if (req.mode === 'navigate' || url.pathname === '/' || url.pathname === '/index.html') {
    event.respondWith(
      fetch(req).then(async networkResp => {
        if (networkResp && networkResp.status === 200) {
          const cache = await caches.open(CACHE_STATIC);
          cache.put(req, networkResp.clone());
        }
        return networkResp;
      }).catch(async () => {
        const cache = await caches.open(CACHE_STATIC);
        const cached = await cache.match(req) || await cache.match('/');
        if (cached) return cached;
        return new Response('<h1>Aplicação Offline</h1><p>Esta página não está em cache.</p>', {
          headers: { 'Content-Type': 'text/html; charset=utf-8' }
        });
      })
    );
    return;
  }

  // 5. Assets estáticos com hash (/assets/*) e bibliotecas -> Cache-First
  if (url.pathname.startsWith('/assets/') || STATIC_SHELL.includes(url.pathname)) {
    event.respondWith(
      caches.open(CACHE_STATIC).then(async cache => {
        const cached = await cache.match(req, { ignoreSearch: true });
        if (cached) return cached;
        try {
          const networkResp = await fetch(req);
          if (networkResp && networkResp.status === 200) {
            cache.put(req, networkResp.clone());
          }
          return networkResp;
        } catch (err) {
          return cached || new Response('Offline asset unavailable', { status: 503 });
        }
      })
    );
    return;
  }
});

// Mensagens vindas da interface (Salvar Livro Offline, Verificar, etc.)
self.addEventListener('message', async event => {
  const data = event.data;
  if (!data || !data.type) return;

  const reply = (msg) => {
    if (event.source && typeof event.source.postMessage === 'function') {
      event.source.postMessage(msg);
    }
  };

  if (data.type === 'SAVE_BOOK_OFFLINE' || data.type === 'CACHE_BOOK') {
    const { bookId } = data;
    try {
      const bookCache = await caches.open(CACHE_BOOKS);
      const coverCache = await caches.open(CACHE_COVERS);

      const readerUrl = `/read/${bookId}`;
      const epubUrl = `/show/${bookId}/epub/book.epub`;
      const coverUrl = `/cover/${bookId}`;

      const [readerRes, epubRes, coverRes] = await Promise.all([
        fetch(readerUrl),
        fetch(epubUrl).catch(() => null),
        fetch(coverUrl).catch(() => null)
      ]);

      if (readerRes && readerRes.ok) await bookCache.put(readerUrl, readerRes);
      if (epubRes && epubRes.ok) await bookCache.put(epubUrl, epubRes);
      if (coverRes && coverRes.ok) await coverCache.put(coverUrl, coverRes);

      const ok = Boolean((readerRes && readerRes.ok) || (epubRes && epubRes.ok));
      reply({
        type: 'BOOK_OFFLINE_SAVED',
        bookId,
        success: ok
      });
    } catch (err) {
      reply({
        type: 'BOOK_OFFLINE_SAVED',
        bookId,
        success: false,
        error: err.message
      });
    }
  }

  if (data.type === 'REMOVE_BOOK_OFFLINE' || data.type === 'REMOVE_CACHED_BOOK') {
    const { bookId } = data;
    const bookCache = await caches.open(CACHE_BOOKS);
    const coverCache = await caches.open(CACHE_COVERS);
    const keys = await bookCache.keys();
    const prefix = `/show/${bookId}/`;
    await Promise.all([
      bookCache.delete(`/read/${bookId}`),
      bookCache.delete(`/api/books/${bookId}`),
      coverCache.delete(`/cover/${bookId}`),
      ...keys
        .filter(k => new URL(k.url).pathname.startsWith(prefix))
        .map(k => bookCache.delete(k))
    ]);

    reply({
      type: 'BOOK_OFFLINE_REMOVED',
      bookId,
      success: true
    });
  }

  if (data.type === 'GET_ALL_OFFLINE_BOOKS') {
    const bookCache = await caches.open(CACHE_BOOKS);
    const keys = await bookCache.keys();
    const idSet = new Set();

    keys.forEach(k => {
      const u = new URL(k.url);
      const parts = u.pathname.split('/');
      if ((parts[1] === 'read' || parts[1] === 'show') && parts[2]) {
        const idNum = parseInt(parts[2], 10);
        if (!isNaN(idNum)) idSet.add(idNum);
      }
    });

    reply({
      type: 'ALL_OFFLINE_BOOKS',
      bookIds: Array.from(idSet)
    });
  }
});
