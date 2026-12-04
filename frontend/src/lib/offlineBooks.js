// Helper partilhado para guardar/remover livros na CacheStorage PWA para leitura offline.
import { offlineBookIds, refreshOfflineBookIds } from './pwa.js';

const OFFLINE_CACHE_NAME = 'cwa-books-v1';

export function getBookStreamUrl(bookId, format) {
  const fmt = (format || 'epub').toLowerCase();
  return `/show/${bookId}/${fmt}/book.${fmt}`;
}

export async function isBookCachedOffline(bookId, format) {
  if (typeof caches === 'undefined') return false;
  try {
    const cache = await caches.open(OFFLINE_CACHE_NAME);
    const hit = await cache.match(getBookStreamUrl(bookId, format));
    return !!hit;
  } catch {
    return false;
  }
}

export async function toggleBookOfflineCache(bookId, format) {
  if (typeof caches === 'undefined') {
    throw new Error('CacheStorage não suportado neste navegador');
  }
  const cache = await caches.open(OFFLINE_CACHE_NAME);
  const streamUrl = getBookStreamUrl(bookId, format);
  const metaUrl = `/api/books/${bookId}`;

  const existing = await cache.match(streamUrl);
  if (existing) {
    await cache.delete(streamUrl);
    await cache.delete(metaUrl);
    refreshOfflineBookIds();
    return false;
  }

  const res = await fetch(streamUrl, { credentials: 'include' });
  if (!res.ok) {
    throw new Error(`Falha ao transferir ficheiro (${res.status})`);
  }
  await cache.put(streamUrl, res);

  try {
    const metaRes = await fetch(metaUrl, { credentials: 'include' });
    if (metaRes.ok) await cache.put(metaUrl, metaRes);
  } catch {}

  offlineBookIds.update(s => new Set(s).add(Number(bookId)));
  return true;
}

export async function listOfflineBooks() {
  if (typeof caches === 'undefined') return [];
  try {
    const cache = await caches.open(OFFLINE_CACHE_NAME);
    const keys = await cache.keys();
    const books = [];
    for (const req of keys) {
      const m = new URL(req.url).pathname.match(/^\/show\/(\d+)\/([a-zA-Z0-9]+)\//);
      if (!m) continue;
      const bookId = Number(m[1]);
      const format = m[2].toLowerCase();
      let sizeBytes = 0;
      let title = `Livro #${bookId}`;
      try {
        const res = await cache.match(req);
        const len = res?.headers?.get('Content-Length');
        if (len) sizeBytes = Number(len) || 0;
        else if (res) sizeBytes = (await res.clone().blob()).size;
      } catch {}
      try {
        const metaRes = await cache.match(`/api/books/${bookId}`);
        if (metaRes?.ok) {
          const meta = await metaRes.json();
          if (meta?.title) title = meta.title;
        }
      } catch {}
      books.push({ bookId, format, title, sizeBytes });
    }
    return books;
  } catch {
    return [];
  }
}

export async function clearAllOfflineBooks() {
  if (typeof caches === 'undefined') return;
  await caches.delete(OFFLINE_CACHE_NAME);
  offlineBookIds.set(new Set());
}
